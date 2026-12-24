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
