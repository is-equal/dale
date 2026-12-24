package process

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func init() {
	terminalDales["in the gap"] = func(folder string) int {
		if _, err := startGuardian(); err != nil {
			return 1
		}
		empty, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
		if err != nil {
			return 1
		}
		pid, err := spawnPaused(child(folder, "sleep"), [3]*os.File{empty, empty, empty})
		if err != nil {
			return 1
		}
		_ = os.WriteFile(filepath.Join(folder, "paused"), []byte(strconv.Itoa(pid)), 0o600)
		time.Sleep(time.Minute)
		return 0
	}
}

func init() {
	// Not with /dev/fd, because macOS sometimes does not find an open file there.
	terminalDales["list files"] = func(string) int {
		for number := 3; number < 1000; number++ {
			if _, err := unix.FcntlInt(uintptr(number), unix.F_GETFD, 0); err == nil {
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

// The programs start at the same time, so dale has many pipes open. The number 3 is of the shell.
func TestProgramGetsTheFilesOfTheShellAndNoneOfDale(t *testing.T) {
	for name, closed := range map[string]string{
		"all open": "", "no input": "<&-", "no output": ">&-", "no errors": "2>&-", "none of the three": "<&- >&- 2>&-",
	} {
		t.Run(name, func(t *testing.T) {
			folder := t.TempDir()
			dale := exec.Command("sh", "-c", `exec "$0" "$@" 3>"$3/log" `+closed, os.Args[0], daleArg, "with files", folder)
			if err := dale.Run(); err != nil {
				t.Fatal(err)
			}
			for i := range 60 {
				if got, _ := os.ReadFile(filepath.Join(folder, strconv.Itoa(i))); string(got) != "3 " {
					t.Errorf("program %d has the files %q, want only 3", i, got)
				}
			}
		})
	}
}

// The program exists and waits, and the guardian did not get its group yet. The other program looks the same,
// but dale did not start it.
func TestProgramThatWaitsEndsWhenDaleIsKilledBeforeItTellsTheGuardian(t *testing.T) {
	folder := t.TempDir()
	other := exec.Command(os.Args[0], childArg, "sleep", t.TempDir())
	other.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := other.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = other.Process.Kill(); _ = other.Wait() })
	_ = other.Process.Signal(unix.SIGSTOP)

	dale := exec.Command(os.Args[0], daleArg, "in the gap", folder)
	if err := dale.Start(); err != nil {
		t.Fatal(err)
	}
	pid := 0
	waitFor(t, "the program that waits", func() bool {
		text, _ := os.ReadFile(filepath.Join(folder, "paused"))
		pid, _ = strconv.Atoi(string(text))
		return pid > 0
	})
	if len(alive([]int{pid})) != 1 {
		t.Fatal("the program is not alive before the end of dale")
	}
	_ = dale.Process.Kill()
	_ = dale.Wait()
	waitFor(t, "the end of the program that waits", func() bool { return len(alive([]int{pid})) == 0 })
	if ran := pidsIn(folder); len(ran) != 0 {
		t.Errorf("the program ran")
	}
	if len(alive([]int{other.Process.Pid})) != 1 {
		t.Error("the guardian killed a program that is not of dale")
	}
}
