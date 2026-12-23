package proc

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"
)

var terminalDales map[string]func(string) int

var stubbornSignals = []os.Signal{os.Interrupt, windows.SIGTERM}

func leaveSession(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.DETACHED_PROCESS}
}

func alive(pids []int) []int {
	var living []int
	for _, pid := range pids {
		if lives(pid) {
			living = append(living, pid)
		}
	}
	return living
}

func lives(pid int) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	event, err := windows.WaitForSingleObject(h, 0)
	return err == nil && event == uint32(windows.WAIT_TIMEOUT)
}

func TestProgramCannotLeaveTheJob(t *testing.T) {
	if os.Getenv("DALE_TEST_INSIDE") == "" {
		c := Command{Path: os.Args[0], Args: []string{"-test.run=^TestProgramCannotLeaveTheJob$"}, Env: append(os.Environ(), "DALE_TEST_INSIDE=1")}
		if exit, out := run(t, c); exit.Code != 0 {
			t.Errorf("got %+v %s", exit, out)
		}
		return
	}
	cmd := exec.Command(os.Args[0], childArg, "sleep", t.TempDir())
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_BREAKAWAY_FROM_JOB}
	if err := cmd.Start(); err == nil {
		_ = cmd.Process.Kill()
		t.Error("the program left the job")
	}
}

func TestCommandFileGetsEachArgumentAsItIs(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "100% a & b")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(folder, "show me.cmd")
	line := fmt.Sprintf("@\"%s\" %s args \"%s\" %%*\r\n", os.Args[0], childArg, t.TempDir())
	if err := os.WriteFile(script, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"plain"}, {"two words", ""}, {`say "hi"`}, {"%PATH%", "100%"}, {`"&echo bad`}, {"a&b|c<d>e^f"}, {`C:\a b\`},
		{`\\"x`}, {"!PATH!"}, {"(x)", ";", ",", "="}, {"ação 東京"},
	} {
		c := Command{Path: script, Args: args, Env: os.Environ()}
		if exit, out := run(t, c); exit.Code != 0 || out != fmt.Sprintf("%q", args) {
			t.Errorf("got %+v %s, want %q", exit, out, args)
		}
	}
}

// The test makes a console of its own, because a service has none.
func TestProgramCanCleanUpAfterAnInterrupt(t *testing.T) {
	_, _, _ = windows.NewLazySystemDLL("kernel32.dll").NewProc("AllocConsole").Call()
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
