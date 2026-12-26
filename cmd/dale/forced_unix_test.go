//go:build unix

package main

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/termios"
	"golang.org/x/sys/unix"
)

// hangingDale starts a dale with a program and then hangs its own work. guardian is its second process.
func (s *stage) hangingDale(start func() *startedDale) (c *startedDale, program *running, guardian int) {
	s.t.Helper()
	c = start()
	program = s.next()
	guardian = guardianOf(s.t, c.cmd.Process.Pid)
	if err := os.WriteFile(filepath.Join(s.folder, hangFile), nil, 0o600); err != nil {
		s.t.Fatal(err)
	}
	return c, program, guardian
}

func guardianOf(t *testing.T, dale int) int {
	t.Helper()
	list, err := exec.Command("ps", "-A", "-o", "pid=,ppid=,args=").Output()
	if err != nil {
		t.Skip("this computer has no ps")
	}
	for line := range strings.Lines(string(list)) {
		fields := strings.Fields(line)
		if fields[1] == strconv.Itoa(dale) && strings.HasSuffix(strings.TrimSpace(line), "__dale-guardian") {
			pid, _ := strconv.Atoi(fields[0])
			return pid
		}
	}
	t.Fatal("dale has no guardian")
	return 0
}

func expectNobody(t *testing.T, program *running, guardian int) {
	t.Helper()
	_ = program.conn.SetReadDeadline(time.Now().Add(20 * time.Second))
	if _, err := program.conn.Read(make([]byte, 1)); err != io.EOF && !strings.Contains(err.Error(), "reset") {
		t.Errorf("the program is still alive: %v", err)
	}
	for begin := time.Now(); unix.Kill(guardian, 0) == nil; time.Sleep(10 * time.Millisecond) {
		if time.Since(begin) > 20*time.Second {
			t.Fatal("the guardian is still alive")
		}
	}
}

func TestSIGQUITRunsOnExitAsTheOtherSignals(t *testing.T) {
	s := newStage(t, "task t {\n  on exit {\n    run act cleanup\n  }\n  run act\n}\n")
	c := s.start("t")
	s.next()
	if err := c.cmd.Process.Signal(unix.SIGQUIT); err != nil {
		t.Fatal(err)
	}
	select {
	case cleanup := <-s.began:
		cleanup.end(0, "")
	case <-c.ended:
	}
	output := s.expect(c, 131)
	expectText(t, output, "by SIGQUIT")
	expectText(t, output, "On exit: done")
}

func TestThreeQuickCtrlCEndADaleWhoseOwnWorkHangs(t *testing.T) {
	s := newStage(t, "task t {\n  run act stubborn\n}\n")
	c, program, guardian := s.hangingDale(func() *startedDale { return s.start("t") })
	for range 3 {
		if err := c.cmd.Process.Signal(os.Interrupt); err != nil {
			t.Fatal(err)
		}
		// Two equal signals that wait at the same time become one.
		time.Sleep(100 * time.Millisecond)
	}
	output := s.expect(c, interruptedCode)
	if count := strings.Count(output, forcedText); count != 1 {
		t.Errorf("the line of the end by force came %d times:\n%s", count, output)
	}
	expectNobody(t, program, guardian)
}

func TestAnEndByForceWritesNoCodesInAPlainOutput(t *testing.T) {
	s := newStage(t, "task t {\n  quiet run act stubborn\n}\n")
	var keyboard *os.File
	c, program, guardian := s.hangingDale(func() (c *startedDale) {
		c, keyboard = s.startInTerminal("t", "--plain")
		return c
	})
	for range 3 {
		press(t, keyboard)
		time.Sleep(100 * time.Millisecond)
	}
	output := s.expect(c, interruptedCode)
	expectText(t, output, forcedText)
	if strings.Contains(output, "\x1b") {
		t.Errorf("the plain output has codes:\n%q", output)
	}
	expectNobody(t, program, guardian)
}

func TestTheTerminalWorksAfterAnEndByForce(t *testing.T) {
	s := newStage(t, "task t {\n  quiet run act stubborn\n}\n")
	var keyboard *os.File
	c, program, guardian := s.hangingDale(func() (c *startedDale) {
		c, keyboard = s.startInTerminal("t")
		return c
	})
	// The stage closes its own file when dale ends.
	copied, err := unix.Dup(int(keyboard.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(copied)
	hasEcho := func() bool {
		modes, err := termios.GetTermios(copied)
		if err != nil {
			t.Fatal(err)
		}
		return modes.Lflag&unix.ECHO != 0
	}
	if hasEcho() {
		t.Fatal("dale did not hide the keys, so this test proves nothing")
	}
	for range 3 {
		press(t, keyboard)
		time.Sleep(100 * time.Millisecond)
	}
	expectText(t, s.expect(c, interruptedCode), ansi.ShowCursor+forcedText)
	if !hasEcho() {
		t.Error("the terminal does not show what the person types")
	}
	expectNobody(t, program, guardian)
}
