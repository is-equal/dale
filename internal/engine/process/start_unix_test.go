//go:build unix

package process

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func init() {
	children["leaver that stays"] = func(folder string, _ []string) int {
		children["leaver"](folder, nil)
		time.Sleep(time.Minute)
		return 0
	}
}

// programVariable has the file of the programs, because the file of dale goes away in these tests.
const programVariable = "DALE_TEST_PROGRAM"

var upgrades = map[string]func(dale string) error{
	"deleted": os.Remove,
	"replaced": func(dale string) error {
		other := dale + ".new"
		if err := os.WriteFile(other, []byte("#!/bin/sh\n"), 0o700); err != nil {
			return err
		}
		return os.Rename(other, dale)
	},
}

func init() {
	for name, upgrade := range upgrades {
		terminalDales[name] = func(folder string) int { return upgradedDale(folder, upgrade) }
	}
}

func upgradedDale(folder string, upgrade func(string) error) int {
	p := New(Options{})
	c := child(folder, "tree", "sleep")
	c.Path = os.Getenv(programVariable)
	_, first := p.Start(c, 0)
	changed := upgrade(os.Args[0])
	_, second := p.Start(c, 1)
	if err := errors.Join(first, changed, second); err != nil {
		_ = os.WriteFile(filepath.Join(folder, "failed"), []byte(err.Error()), 0o600)
		return 1
	}
	_ = os.WriteFile(filepath.Join(folder, "started"), nil, 0o600)
	time.Sleep(time.Minute)
	return 0
}

func TestUpgradeOfDaleDoesNotStopTheNextProgram(t *testing.T) {
	self, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for name := range upgrades {
		t.Run(name, func(t *testing.T) {
			folder, dale := t.TempDir(), filepath.Join(t.TempDir(), "dale")
			if err := os.WriteFile(dale, self, 0o700); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(dale, daleArg, name, folder)
			cmd.Env = append(os.Environ(), programVariable+"="+program)
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			waitFor(t, "the start of both programs", func() bool {
				if reason, err := os.ReadFile(filepath.Join(folder, "failed")); err == nil {
					t.Fatalf("dale said: %s", reason)
				}
				_, err := os.Stat(filepath.Join(folder, "started"))
				return err == nil
			})
			waitChildren(t, folder, 4)
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			waitFor(t, "the end of every program", func() bool { return len(livingIn(folder)) == 0 })
		})
	}
}

func TestProgramThatLeftItsGroupDoesNotHideTheEndOfDaleFromTheGuardian(t *testing.T) {
	folder := t.TempDir()
	cmd := exec.Command(os.Args[0], daleArg, "leaver that stays", folder)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waitChildren(t, folder, 4)
	t.Cleanup(func() {
		for _, pid := range alive(pidsIn(folder)) {
			_ = unix.Kill(pid, unix.SIGKILL)
		}
	})
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	waitFor(t, "the end of the programs in their groups", func() bool { return len(livingIn(folder)) <= 2 })
	for _, name := range livingIn(folder) {
		if !strings.HasPrefix(name, "sleep ") {
			t.Errorf("still alive: %s", name)
		}
	}
}

func TestProgramThatCannotStartGivesTheReasonOfTheSystem(t *testing.T) {
	folder := t.TempDir()
	plain := filepath.Join(folder, "plain")
	if err := os.WriteFile(plain, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	p := programs(t, Options{})
	for name, step := range map[string]struct {
		command Command
		want    error
	}{
		"no program":    {Command{Path: filepath.Join(folder, "none")}, fs.ErrNotExist},
		"no permission": {Command{Path: plain}, fs.ErrPermission},
		"no folder":     {Command{Path: "/bin/sh", Dir: filepath.Join(folder, "none")}, fs.ErrNotExist},
	} {
		if _, err := p.Start(step.command, 1); !errors.Is(err, step.want) {
			t.Errorf("%s: got %v, want %v", name, err, step.want)
		}
	}
}

func init() {
	terminalDales["with a low limit"] = func(folder string) int {
		limited := `ulimit -Sn 200 && exec "$0" "$@"`
		_ = unix.Exec("/bin/sh", []string{"sh", "-c", limited, os.Args[0], daleArg, "quiet and then with the keyboard", folder}, os.Environ())
		return 1
	}
	terminalDales["quiet and then with the keyboard"] = func(folder string) int {
		p := New(Options{})
		r, err := p.Start(tool(folder, "sh", "-c", "ulimit -n > quiet"), 0)
		if err != nil {
			return 1
		}
		r.Wait()
		return runIn(p, tool(folder, "sh", "-c", "ulimit -n > keyboard"))
	}
	terminalDales["limited"] = func(folder string) int {
		p := New(Options{})
		r, err := p.Start(tool(folder, "sh", "-c", "ulimit -n > limit"), 0)
		if err != nil {
			return 1
		}
		r.Wait()
		return 0
	}
	terminalDales["too many"] = func(folder string) int {
		p := New(Options{})
		defer p.Close()
		for unit := range 100 {
			c := tool(folder, "sleep", "60")
			c.Stdout = Collect(func([]byte) {})
			if _, err := p.Start(c, UnitID(unit)); err != nil {
				fmt.Print(Cause(err))
				return 0
			}
		}
		return 1
	}
	terminalDales["many"] = func(folder string) int {
		p := New(Options{})
		for unit := range 100 {
			c := tool(folder, "sleep", "60")
			c.Stdout = Collect(func([]byte) {})
			if _, err := p.Start(c, UnitID(unit)); err != nil {
				fmt.Println(err)
				return 1
			}
		}
		if err := p.Close(); err != nil {
			fmt.Println(err)
			return 1
		}
		return 0
	}
	terminalDales["swapped"] = func(folder string) int {
		p := New(Options{})
		c := tool(folder, "sh", "-c", "echo out; echo err >&2")
		c.Stdout, c.Stderr = Direct(os.Stderr), Direct(os.Stdout)
		r, err := p.Start(c, 0)
		if err != nil {
			return 1
		}
		r.Wait()
		return 0
	}
}

func TestLowLimitOfOpenFilesDoesNotStopManyProgramsAtOnce(t *testing.T) {
	dale := exec.Command("sh", "-c", `ulimit -Sn 64 && exec "$0" "$@"`, os.Args[0], daleArg, "many", t.TempDir())
	if out, err := dale.CombinedOutput(); err != nil {
		t.Errorf("%v: %s", err, out)
	}
}

func TestStartThatFailsGivesTheCauseOfTheSystem(t *testing.T) {
	dale := exec.Command("sh", "-c", `ulimit -n 64 && exec "$0" "$@"`, os.Args[0], daleArg, "too many", t.TempDir())
	if out, err := dale.CombinedOutput(); err != nil || string(out) != "too many open files" {
		t.Errorf("got %q and %v", out, err)
	}
}

// The two files of dale have the numbers 1 and 2, and the program gets them the other way around.
func TestProgramGetsTheOutputsOfDaleInTheOtherOrder(t *testing.T) {
	for _, input := range []string{"", "<&-"} {
		var out, errors strings.Builder
		dale := exec.Command("sh", "-c", `exec "$0" "$@" `+input, os.Args[0], daleArg, "swapped", t.TempDir())
		dale.Stdout, dale.Stderr = &out, &errors
		if err := dale.Run(); err != nil {
			t.Fatal(err)
		}
		if out.String() != "err\n" || errors.String() != "out\n" {
			t.Errorf("input %q: got %q in the output and %q in the errors", input, out.String(), errors.String())
		}
	}
}

// Go raises the limit for dale. A program that closes each possible file takes minutes with a high one.
func TestProgramGetsTheLimitOfOpenFilesThatDaleGot(t *testing.T) {
	folder := t.TempDir()
	dale := exec.Command("sh", "-c", `ulimit -Sn 200 && exec "$0" "$@"`, os.Args[0], daleArg, "limited", folder)
	if err := dale.Run(); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(folder, "limit"))
	if string(got) != "200\n" {
		t.Errorf("got %q, want 200", got)
	}
}

// The two starts are different, and the one with the keyboard comes after the other changed the limit of dale.
func TestProgramWithTheKeyboardGetsTheLimitOfOpenFilesAfterAQuietOne(t *testing.T) {
	s := inTerminal(t, "with a low limit")
	s.sees("end 0")
	for _, name := range []string{"quiet", "keyboard"} {
		if got, _ := os.ReadFile(filepath.Join(s.folder, name)); string(got) != "200\n" {
			t.Errorf("%s: got the limit %q, want 200", name, got)
		}
	}
}

// Go obeys GODEBUG at the start of a program, and inittrace writes to the errors.
func TestProgramGetsItsExactEnvironmentAndNothingOfDale(t *testing.T) {
	path, err := exec.LookPath("env")
	if err != nil {
		t.Skip("not installed")
	}
	env := []string{"EMPTY=", "GODEBUG=inittrace=1", "TEXT=a:b=c\nd", "TWICE=1", "TWICE=2"}
	_, out := run(t, Command{Path: path, Env: env})
	if want := strings.Join(env, "\n") + "\n"; out != want {
		t.Errorf("got %q, want %q", out, want)
	}
}

func init() {
	// Go can open files of its own, and those close on exec. Not with /dev/fd, because macOS sometimes does
	// not find an open file there.
	terminalDales["list files"] = func(string) int {
		for number := 3; number < 1000; number++ {
			if flags, err := unix.FcntlInt(uintptr(number), unix.F_GETFD, 0); err == nil && flags&unix.FD_CLOEXEC == 0 {
				fmt.Print(number, " ")
			}
		}
		return 0
	}
	terminalDales["with files"] = func(folder string) int {
		p := New(Options{})
		var all sync.WaitGroup
		for i := range 60 {
			all.Go(func() {
				out := &text{}
				c := Command{Path: os.Args[0], Args: []string{daleArg, "list files", folder}, Env: os.Environ()}
				c.Stdin, c.Stdout, c.Stderr = strings.NewReader("text"), out.sink(), out.sink()
				result := ""
				if r, err := p.Start(c, UnitID(i)); err != nil {
					result = err.Error()
				} else if exit, _ := r.Wait(); exit != (Exit{}) {
					result = fmt.Sprintf("%+v", exit)
				}
				_ = os.WriteFile(filepath.Join(folder, strconv.Itoa(i)), []byte(out.String()+result), 0o600)
			})
		}
		all.Wait()
		return 0
	}
}

// The programs start at the same time, so dale has many pipes open. The shell opens 3, 4, 5
// and 7.
func TestProgramGetsTheFilesOfTheShellAndNoneOfDale(t *testing.T) {
	// The program that runs the tests can leave its own files open, as make -j does.
	for number := 3; number < 1000; number++ {
		unix.CloseOnExec(number)
	}
	for name, closed := range map[string]string{
		"all open": "", "no input": "<&-", "no output": ">&-", "no errors": "2>&-", "none of the three": "<&- >&- 2>&-",
	} {
		t.Run(name, func(t *testing.T) {
			folder := t.TempDir()
			dale := exec.Command("sh", "-c", `exec "$0" "$@" 3>"$3/log" 4>&3 5>&3 7>&3 `+closed, os.Args[0], daleArg, "with files", folder)
			if err := dale.Run(); err != nil {
				t.Fatal(err)
			}
			for i := range 60 {
				if got, _ := os.ReadFile(filepath.Join(folder, strconv.Itoa(i))); string(got) != "3 4 5 7 " {
					t.Errorf("program %d has the files %q, want only 3, 4, 5 and 7", i, got)
				}
			}
		})
	}
}
