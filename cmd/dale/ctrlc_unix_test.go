//go:build unix

package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

// startInTerminal runs dale in a session with a terminal of its own, as a shell does.
func (s *stage) startInTerminal(args ...string) (c *startedDale, keyboard *os.File) {
	s.t.Helper()
	return s.startInTerminalWith(nil, args...)
}

// startInTerminalWith gives dale an input that is not the keyboard. A nil input is the keyboard.
func (s *stage) startInTerminalWith(input io.Reader, args ...string) (c *startedDale, keyboard *os.File) {
	s.t.Helper()
	ours, theirs := openTerminal(s.t)
	c = &startedDale{cmd: exec.CommandContext(s.t.Context(), s.program, args...), ended: make(chan struct{}), heard: make(chan string, 1000)}
	c.cmd.Dir, c.cmd.Env = s.folder, append(s.env, "TERM=xterm")
	c.cmd.Stdin, c.cmd.Stdout, c.cmd.Stderr = theirs, theirs, theirs
	if input != nil {
		c.cmd.Stdin = input
	}
	if s.redirected != nil {
		c.cmd.Stdout = s.redirected
	}
	c.cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true, Ctty: 2}
	if err := c.cmd.Start(); err != nil {
		s.t.Fatal(err)
	}
	read := make(chan struct{})
	go func() {
		defer close(read)
		_, _ = io.Copy(io.MultiWriter(&c.out, listener(c.heard)), ours) // Linux gives an error at the end
	}()
	go func() {
		c.result = c.cmd.Wait()
		// macOS can lose the last lines if dale is the last one to close the terminal.
		theirs.Close()
		<-read
		ours.Close()
		c.out = *bytes.NewBufferString(strings.ReplaceAll(c.out.String(), "\r\n", "\n"))
		close(c.ended)
	}()
	return c, ours
}

type listener chan string

func (l listener) Write(b []byte) (int, error) {
	select {
	case l <- string(b):
	default: // nobody waits for the output
	}
	return len(b), nil
}

func press(t *testing.T, keyboard *os.File) {
	t.Helper()
	if _, err := keyboard.WriteString("\x03"); err != nil {
		t.Fatal(err)
	}
}

func TestACallWithoutATaskInATerminalShowsTheListAndWorks(t *testing.T) {
	s := newStage(t, "task test {\n  run act\n}\n")
	c, _ := s.startInTerminal()
	output := s.expect(c, 0)
	expectText(t, output, "Tasks\n  test\n")
	if strings.Contains(output, "error") {
		t.Errorf("the list ends with an error:\n%s", output)
	}
}

func TestCtrlCStartsNothingNewWhateverTheProgramAnswers(t *testing.T) {
	const file = `
task t {
  param how: text
  run act ${how} {
    on error {
      run act rollback
    }
  }
  run act next
}
`
	s := newStage(t, file)
	for i := range 40 {
		c, keyboard := s.startInTerminal("t", "--how="+[]string{"usual", "clumsy"}[i%2])
		s.next()
		press(t, keyboard)
		select {
		case r := <-s.began:
			t.Fatalf("%s began after Ctrl-C", r.words)
		case <-c.ended:
		}
		expectText(t, s.expect(c, interruptedCode), "by Ctrl-C")
		if t.Failed() {
			return
		}
	}
}

func TestTheResultNamesTheSignalThatStoppedDale(t *testing.T) {
	s := newStage(t, "task t {\n  run act\n}\n")
	for sent, want := range map[syscall.Signal]struct {
		result string
		code   int
	}{
		syscall.SIGINT: {"by Ctrl-C", 130}, syscall.SIGTERM: {"by SIGTERM", 143}, syscall.SIGHUP: {"by SIGHUP", 129},
	} {
		c := s.start("t")
		s.next()
		if err := c.cmd.Process.Signal(sent); err != nil {
			t.Fatal(err)
		}
		expectText(t, s.expect(c, want.code), want.result)
	}
}

func TestASignalEndsDaleWhenNobodyReadsItsOutput(t *testing.T) {
	s := newStage(t, "task t {\n  on exit {\n    run act cleanup\n  }\n  run act\n}\n")
	for sent, code := range map[syscall.Signal]int{syscall.SIGINT: 130, syscall.SIGTERM: 143} {
		ours, theirs, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { ours.Close() })
		c := &startedDale{cmd: exec.CommandContext(t.Context(), s.program, "t"), ended: make(chan struct{})}
		c.cmd.Dir, c.cmd.Env, c.cmd.Stdout, c.cmd.Stderr = s.folder, s.env, theirs, theirs
		if err := c.cmd.Start(); err != nil {
			t.Fatal(err)
		}
		theirs.Close()
		go func() {
			c.result = c.cmd.Wait()
			close(c.ended)
		}()
		s.next().end(0, strings.Repeat("a line that fills the pipe\n", 40_000))
		// The pipe is full only a moment later. A signal before it gives the same result.
		time.Sleep(200 * time.Millisecond)
		if err := c.cmd.Process.Signal(sent); err != nil {
			t.Fatal(err)
		}
		cleanup := s.next()
		expectOrder(t, []string{cleanup.words}, "cleanup")
		cleanup.end(0, "")
		s.expect(c, code)
	}
}

func TestACtrlCDuringOnExitDoesNotCutTheCleaning(t *testing.T) {
	s := newStage(t, `
task t {
  on exit {
    run act first
    run act second
  }
  run act
}
`)
	c, keyboard := s.startInTerminal("t")
	s.next().end(0, "")
	first := s.next()
	press(t, keyboard)
	// The program answers only after dale read the key.
	time.Sleep(100 * time.Millisecond)
	first.end(0, "")
	second := s.next()
	expectOrder(t, []string{first.words, second.words}, "first", "second")
	second.end(0, "")
	expectText(t, s.expect(c, interruptedCode), "On exit: running, press Ctrl-C three times quickly to stop it")
}

func TestThreeQuickCtrlCEndEverythingAndSayWhatOnExitDid(t *testing.T) {
	for _, one := range []struct{ name, program, want string }{
		{"before on exit", "act stubborn", "On exit: not run"},
		{"during on exit", "act", "On exit: stopped"},
	} {
		t.Run(one.name, func(t *testing.T) {
			s := newStage(t, "task t {\n  on exit {\n    run act stubborn cleanup\n    run act never\n  }\n  quiet run "+one.program+"\n}\n")
			c := s.start("t")
			s.next()
			for range 3 {
				if err := c.cmd.Process.Signal(os.Interrupt); err != nil {
					t.Fatal(err)
				}
				// Two equal signals that wait at the same time become one.
				time.Sleep(100 * time.Millisecond)
			}
			output := s.expect(c, interruptedCode)
			expectText(t, output, one.want)
			if strings.Contains(output, "On exit: done") {
				t.Errorf("on exit did not end:\n%s", output)
			}
		})
	}
}
