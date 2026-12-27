//go:build unix

package process

import (
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

var stubbornSignals = []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP}

func detach(*exec.Cmd) {}

// alive does not count a zombie, because in a container nobody clears the orphans.
func alive(pids []int) []int {
	var living []int
	for _, pid := range pids {
		group, err := unix.Getpgid(pid)
		if err != nil {
			continue
		}
		table, _ := processesOf(group)
		if slices.ContainsFunc(table, func(p process) bool { return p.pid == pid && !p.zombie }) {
			living = append(living, pid)
		}
	}
	return living
}

func init() {
	// counts ends when the file go is there, so that the test chooses how long it cleans.
	children["counts"] = func(folder string, _ []string) int {
		asked := make(chan os.Signal, 8)
		signal.Notify(asked, syscall.SIGTERM)
		fmt.Println("ready")
		for began := time.Now(); time.Since(began) < time.Minute; {
			select {
			case <-asked:
				fmt.Println("asked")
			case <-time.After(10 * time.Millisecond):
				if _, err := os.Stat(filepath.Join(folder, "go")); err == nil {
					return 0
				}
			}
		}
		return 1
	}
	children["leaver"] = func(folder string, _ []string) int {
		cmd := exec.Command(os.Args[0], childArg, "sleep", folder)
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		if cmd.Start() != nil {
			return 98
		}
		return 0
	}
}

func TestProgramThatLeftItsGroupIsNotOfDale(t *testing.T) {
	folder := t.TempDir()
	p := programs(t, Options{})
	mustStart(t, p, child(folder, "leaver")).Wait()
	waitChildren(t, folder, 2)
	if err := p.End(1, 0); err != nil {
		t.Error(err)
	}
	living := alive(pidsIn(folder))
	if len(living) != 1 {
		t.Fatalf("%d programs are alive, want 1", len(living))
	}
	_ = unix.Kill(living[0], unix.SIGKILL)
}

func TestSignalGivesTheCodeOfTheShell(t *testing.T) {
	folder := t.TempDir()
	r := mustStart(t, programs(t, Options{}), child(folder, "sleep"))
	waitChildren(t, folder, 1)
	r.Stop(0)
	if exit, _ := r.Wait(); exit.Code != 137 || exit.Signal != 9 {
		t.Errorf("got %+v", exit)
	}
}

func TestProgramCanCleanUpAfterAnInterrupt(t *testing.T) {
	out := &text{}
	c := child(t.TempDir(), "polite")
	c.Stdout = out.sink()
	p := programs(t, Options{})
	r := mustStart(t, p, c)
	out.waitFor(t, "ready")
	p.Interrupt(os.Interrupt)
	if exit, _ := r.Wait(); exit.Code != 0 || out.String() != "ready\ncleaned\n" {
		t.Errorf("got %+v %q", exit, out)
	}
}

// A program that got one signal cleans, and a second one often ends it at once.
func TestAProgramThatAlreadyStopsGetsNoSecondSignal(t *testing.T) {
	// stopped starts the program and gives it its first signal. isLate tells that the timeout came first.
	stopped := func(t *testing.T, timeout time.Duration) (p *Programs, r Running, out *text, end func() Exit, isLate bool) {
		folder := t.TempDir()
		out = &text{}
		c := child(folder, "counts")
		c.Stdout, c.Timeout = out.sink(), timeout
		p = programs(t, Options{Grace: time.Minute})
		began := time.Now()
		r = mustStart(t, p, c)
		out.waitFor(t, "ready")
		go r.Stop(time.Minute)
		out.waitFor(t, "asked")
		isLate = timeout > 0 && time.Since(began) > timeout
		return p, r, out, func() Exit {
			time.Sleep(300 * time.Millisecond) // a second signal needs a moment to appear
			if err := os.WriteFile(filepath.Join(folder, "go"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			exit, _ := r.Wait()
			return exit
		}, isLate
	}
	expectOne := func(t *testing.T, exit Exit, out *text) {
		t.Helper()
		if out.String() != "ready\nasked\n" || exit.Code != 0 || exit.TimedOut {
			t.Errorf("got %+v %q", exit, out)
		}
	}
	for name, again := range map[string]func(*Programs, Running){
		"a stop":   func(_ *Programs, r Running) { r.Stop(time.Minute) },
		"a signal": func(p *Programs, _ Running) { p.Interrupt(syscall.SIGTERM) },
	} {
		t.Run(name, func(t *testing.T) {
			p, r, out, end, _ := stopped(t, 0)
			go again(p, r)
			expectOne(t, end(), out)
		})
	}
	t.Run("a timeout", func(t *testing.T) {
		for _, timeout := range []time.Duration{time.Second, 5 * time.Second, 25 * time.Second} {
			_, _, out, end, isLate := stopped(t, timeout)
			if isLate { // on a busy computer, the time ended before the stop
				end()
				continue
			}
			time.Sleep(timeout) // so the time ends while the program cleans
			expectOne(t, end(), out)
			return
		}
		t.Fatal("the program never began in time")
	})
}

func TestNewFileKeepsTheModeAndTheLink(t *testing.T) {
	folder := t.TempDir()
	path, link := filepath.Join(folder, "real"), filepath.Join(folder, "link")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real", link); err != nil {
		t.Fatal(err)
	}
	c := child(t.TempDir(), "exit", "0")
	c.Stdout = ReplaceFile(link)
	run(t, c)
	info, err := os.Lstat(path)
	if err != nil || info.Mode() != 0o600 || info.Size() != 4 {
		t.Errorf("got %v %v", info, err)
	}
	if info, _ := os.Lstat(link); info.Mode()&os.ModeSymlink == 0 {
		t.Error("the link became a file")
	}
}
