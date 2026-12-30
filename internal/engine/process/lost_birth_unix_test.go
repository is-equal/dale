//go:build unix

package process

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

const births = 200

// pressPause is far longer than a press of a person can be, but a birth through the fork of Go is in the group of dale for
// about 0.3 ms on macOS, so about 80 starts in a run of 200 births get a Ctrl-C. A shorter pause makes each birth start
// again about 40 times.
const pressPause = time.Millisecond

// endsFirst is a program whose first copy is another binary that runs a script and ends before it says that it becomes the
// program. The script writes born, and the next copy is a real one. That copy writes again before dale can stop it.
const endsFirst = "ends before its birth"

func init() {
	copies[endsFirst] = func(folder string, args []string) (int, bool) {
		if _, err := os.Stat(filepath.Join(folder, "born")); err == nil {
			_ = os.WriteFile(filepath.Join(folder, "again"), nil, 0o600)
			return 0, false
		}
		err := syscall.Exec("/bin/sh", []string{"/bin/sh", "-c", args[0], folder}, show(os.Environ()))
		fmt.Fprintln(os.Stderr, err)
		return 97, true
	}
	children[endsFirst] = func(string, []string) int { return 0 }
	children["presses"] = func(_ string, args []string) int {
		group, _ := strconv.Atoi(args[0])
		for unix.Kill(-group, unix.SIGINT) == nil {
			time.Sleep(pressPause)
		}
		return 0
	}
	// A dale in its cleanup, whose group gets a Ctrl-C all the time.
	terminalDales["cleaning under Ctrl-C"] = func(folder string) int {
		signal.Notify(make(chan os.Signal, 1), os.Interrupt)
		presses := exec.Command(os.Args[0], childArg, "presses", folder, strconv.Itoa(os.Getpid()))
		presses.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if err := presses.Start(); err != nil {
			return 1
		}
		defer func() { _ = presses.Process.Kill(); _ = presses.Wait() }()
		p := New(Options{})
		cut := 0
		for i := range births {
			c := Command{Path: "/bin/sh", Args: []string{"-c", `echo a >> "$0"`, folder + "/ran"}, Env: os.Environ(), Cleanup: true}
			r, err := p.Start(c, UnitID(i))
			if err != nil {
				fmt.Println(err)
				return 1
			}
			if exit, _ := r.Wait(); exit.Code != 0 {
				cut++
			}
		}
		fmt.Printf("cut %d", cut)
		return 0
	}
	// A dale that starts guardians while its group gets a Ctrl-C all the time. A guardian that lives reads closed and ends
	// with 0.
	terminalDales["guardians under Ctrl-C"] = func(folder string) int {
		signal.Notify(make(chan os.Signal, 1), os.Interrupt)
		presses := exec.Command(os.Args[0], childArg, "presses", folder, strconv.Itoa(os.Getpid()))
		presses.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if err := presses.Start(); err != nil {
			return 1
		}
		defer func() { _ = presses.Process.Kill(); _ = presses.Wait() }()
		lost := 0
		for range births {
			g, err := startGuardian(nil)
			if err != nil {
				fmt.Println(err)
				return 1
			}
			g.close()
			if state, err := g.process.Wait(); err != nil || !state.Success() {
				lost++
			}
		}
		fmt.Printf("lost %d", lost)
		return 0
	}
}

// runTerminalDale runs a dale in its own group, and ends the whole group at the deadline.
func runTerminalDale(t *testing.T, kind, folder string) (output string, err error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), deadline)
	defer cancel()
	dale := exec.CommandContext(ctx, os.Args[0], daleArg, kind, folder)
	dale.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	dale.Cancel = func() error { return unix.Kill(-dale.Process.Pid, unix.SIGKILL) }
	all, err := dale.CombinedOutput()
	return string(all), err
}

// The system gives a new program its own session only after its birth, so a Ctrl-C for the group of dale can end it before
// its first instruction.
func TestACtrlCAtTheBirthOfAProgramOfTheCleanupDoesNotCutIt(t *testing.T) {
	folder := t.TempDir()
	output, err := runTerminalDale(t, "cleaning under Ctrl-C", folder)
	if err != nil || output != "cut 0" {
		t.Fatalf("%v: %s, want cut 0", err, output)
	}
	ran, err := os.ReadFile(folder + "/ran")
	if err != nil {
		t.Fatal(err)
	}
	if got := len(ran) / len("a\n"); got != births {
		t.Errorf("%d programs ran, want each of the %d once", got, births)
	}
}

// The guardian is born in the group of dale too. Without it, a kill -9 of dale leaves each program of the run alive.
func TestACtrlCAtTheBirthOfTheGuardianDoesNotLoseIt(t *testing.T) {
	output, err := runTerminalDale(t, "guardians under Ctrl-C", t.TempDir())
	if err != nil || output != "lost 0" {
		t.Fatalf("%v: %s, want lost 0", err, output)
	}
}

// Only a program that did nothing yet starts again. A cleanup that ran twice can do its work twice, such as a deletion or a
// message.
func TestAProgramOfTheCleanupThatRanAndEndedByASignalDoesNotStartAgain(t *testing.T) {
	file := t.TempDir() + "/ran"
	p := New(Options{})
	started := make(chan Running, 1)
	go func() {
		r, err := p.Start(Command{
			Path: "/bin/sh", Args: []string{"-c", `echo a >> "$0"; kill -TERM $$`, file}, Env: os.Environ(), Cleanup: true,
		}, 1)
		if err != nil {
			t.Error(err)
		}
		started <- r
	}()
	var r Running
	select {
	case r = <-started:
	case <-time.After(10 * time.Second): // a start takes about 1 ms, and the runner of the mistakes stops at 2 min
		// Close would wait for that start too.
		t.Fatal("the program still starts again")
	}
	if r == nil {
		return
	}
	defer func() { _ = p.Close() }()
	exit, _ := r.Wait()
	if exit.Signal != int(syscall.SIGTERM) {
		t.Errorf("got the signal %d, want SIGTERM", exit.Signal)
	}
	ran, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(ran) / len("a\n"); got != 1 {
		t.Errorf("the program ran %d times, want once", got)
	}
}

func startEndingFirst(p *Programs, folder, script string) (Running, error) {
	c := child(folder, endsFirst, script)
	c.Cleanup = true
	return p.Start(c, 1)
}

func startedAgain(folder string) bool {
	_, err := os.Stat(filepath.Join(folder, "again"))
	return err == nil
}

// A copy that ended before it became the program says nothing about the program. Its code 0 would say that a cleanup worked
// that never ran. Only the four signals that stop dale are a lost birth, because another one can end each new copy too.
func TestACopyThatEndsBeforeTheProgramIsAStartErrorAndNeverItsResult(t *testing.T) {
	for name, script := range map[string]string{
		"exit 0":  `: > "$0/born"; exit 0`,
		"exit 2":  `: > "$0/born"; exit 2`,
		"SIGKILL": `: > "$0/born"; kill -KILL $$`,
		"SIGUSR1": `: > "$0/born"; kill -USR1 $$`,
	} {
		t.Run(name, func(t *testing.T) {
			folder := t.TempDir()
			p := New(Options{})
			defer func() { _ = p.Close() }()
			r, err := startEndingFirst(p, folder, script)
			if err == nil {
				exit, _ := r.Wait()
				t.Errorf("the start worked, and the program gave the code %d and the signal %d", exit.Code, exit.Signal)
			}
			if startedAgain(folder) {
				t.Error("the program started again")
			}
		})
	}
}

func TestEachSignalThatStopsDaleAtTheBirthOfAProgramOfTheCleanupStartsItAgain(t *testing.T) {
	for _, sig := range []string{"INT", "TERM", "HUP", "QUIT"} {
		t.Run(sig, func(t *testing.T) {
			folder := t.TempDir()
			p := New(Options{})
			defer func() { _ = p.Close() }()
			r, err := startEndingFirst(p, folder, `: > "$0/born"; kill -`+sig+` $$`)
			if err != nil {
				t.Fatal(err)
			}
			if exit, _ := r.Wait(); exit.Code != 0 {
				t.Errorf("got the code %d and the signal %d, want 0", exit.Code, exit.Signal)
			}
			if ran := pidsIn(folder); len(ran) != 1 {
				t.Errorf("the program ran %d times, want once", len(ran))
			}
		})
	}
}

// After the end by force nothing starts, also not a program of the cleanup whose birth a Ctrl-C ended.
func TestALostBirthDoesNotStartAgainAfterTheEndByForce(t *testing.T) {
	folder := t.TempDir()
	p := New(Options{})
	defer func() { _ = p.Close() }()
	forced := make(chan struct{})
	go func() {
		defer close(forced)
		for begin := time.Now(); time.Since(begin) < deadline; time.Sleep(2 * time.Millisecond) {
			if _, err := os.Stat(filepath.Join(folder, "born")); err == nil {
				break
			}
		}
		for range forcePresses {
			p.Interrupt(os.Interrupt)
		}
		_ = os.WriteFile(filepath.Join(folder, "forced"), nil, 0o600)
	}()
	r, err := startEndingFirst(p, folder, `: > "$0/born"; until [ -e "$0/forced" ]; do sleep 0.01; done; kill -INT $$`)
	<-forced
	if err == nil {
		if exit, _ := r.Wait(); exit.Code == 0 {
			t.Error("the program gave the code 0")
		}
	}
	if startedAgain(folder) {
		t.Error("the program started again")
	}
}
