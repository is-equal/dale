package process

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func init() {
	terminalDales["in the gap"] = func(folder string) int {
		if _, err := startGuardian(nil); err != nil {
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
	// As a script that starts a program and ends with "exec dale".
	terminalDales["in the gap, after another program"] = func(folder string) int {
		other, err := startStopped(folder)
		if err != nil {
			return 1
		}
		_ = os.WriteFile(filepath.Join(folder, "other"), []byte(strconv.Itoa(other.Pid)), 0o600)
		_ = syscall.Exec(os.Args[0], []string{os.Args[0], daleArg, "in the gap", folder}, os.Environ())
		return 1
	}
}

// startStopped starts a program that looks like one of dale that still waits.
func startStopped(folder string) (*os.Process, error) {
	c := exec.Command(os.Args[0], childArg, "sleep", folder)
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := c.Start(); err != nil {
		return nil, err
	}
	return c.Process, c.Process.Signal(unix.SIGSTOP)
}

func pidIn(file string) int {
	text, _ := os.ReadFile(file)
	pid, _ := strconv.Atoi(string(text))
	return pid
}

// A test cannot stop the system in the middle of a birth, so the list of who got the signal is made by hand.
func TestOnlyAProgramThatWasBeingBornGetsTheSignalOfTheGroupLater(t *testing.T) {
	for name, step := range map[string]struct {
		asked        time.Duration // from the start of the program
		listed, gets bool
	}{
		"missed":               {time.Millisecond, false, true},
		"got it already":       {time.Millisecond, true, false},
		"started for cleaning": {-time.Millisecond, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			program := exec.Command(os.Args[0], childArg, "sleep", t.TempDir())
			program.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			if err := program.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = program.Process.Kill(); _ = program.Wait() })
			late := &tree{list: processesOf, group: program.Process.Pid}
			members, err := late.members()
			if err != nil {
				t.Fatal(err)
			}
			self := members[0]
			late.asked = request{unix.SIGSTOP, self.started.Add(step.asked), map[identity]bool{self.id: step.listed}}
			late.askMissed()
			if !step.gets {
				time.Sleep(50 * time.Millisecond)
				if isStopped(self.pid) {
					t.Error("the program got the signal")
				}
				return
			}
			waitFor(t, "the signal", func() bool { return isStopped(self.pid) })
		})
	}
}

// The program exists and waits, and the guardian did not get its group yet.
func TestProgramThatWaitsEndsWhenDaleIsKilledBeforeItTellsTheGuardian(t *testing.T) {
	folder := t.TempDir()
	dale := exec.Command(os.Args[0], daleArg, "in the gap", folder)
	if err := dale.Start(); err != nil {
		t.Fatal(err)
	}
	pid := 0
	waitFor(t, "the program that waits", func() bool {
		pid = pidIn(filepath.Join(folder, "paused"))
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
}

func TestGuardianDoesNotKillAStoppedProgramThatDaleDidNotStart(t *testing.T) {
	folder := t.TempDir()
	stranger, err := startStopped(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stranger.Kill(); _, _ = stranger.Wait() })

	dale := exec.Command(os.Args[0], daleArg, "in the gap, after another program", folder)
	if err := dale.Start(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the program that waits", func() bool { return pidIn(filepath.Join(folder, "paused")) > 0 })
	older := pidIn(filepath.Join(folder, "other"))
	t.Cleanup(func() { _ = unix.Kill(older, unix.SIGKILL) })
	_ = dale.Process.Kill()
	_ = dale.Wait()
	// The guardian kills this one, so after that its search is at the end or near it.
	waitFor(t, "the end of the program that waits", func() bool {
		return len(alive([]int{pidIn(filepath.Join(folder, "paused"))})) == 0
	})
	if got := len(alive([]int{stranger.Pid, older})); got != 2 {
		t.Errorf("%d of the 2 programs that dale did not start are alive", got)
	}
}
