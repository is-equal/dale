package docstest

import (
	"bytes"
	"context"
	"io"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"
)

// deadline is longer than any example that does not wait on purpose.
const deadline = 20 * time.Second

type session struct {
	program string
	args    []string
	dir     string
	env     []string
	// terminal gives dale a keyboard, which a question needs.
	terminal bool
	piped    bool
	answer   string                   // typed at the first question
	enough   func(output string) bool // stops a program that does not end by itself
}

type result struct {
	output   string
	exit     int
	stopped  bool // by enough
	timedOut bool
}

// screen keeps what the program writes and reacts to it.
type screen struct {
	mu      sync.Mutex
	text    bytes.Buffer
	onWrite func(output string)
}

func (s *screen) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.text.Write(p)
	s.onWrite(s.text.String())
	return len(p), nil
}

func (s *screen) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.text.String()
}

func runSession(one session) (result, error) {
	ctx, cancel := context.WithTimeout(context.Background(), deadline)
	defer cancel()
	cmd := exec.CommandContext(ctx, one.program, one.args...)
	cmd.Dir, cmd.Env = one.dir, one.env
	cmd.WaitDelay = 2 * time.Second

	var done result
	var keyboard io.Writer
	out := &screen{}
	out.onWrite = func(output string) {
		if keyboard != nil && one.answer != "" && strings.HasSuffix(output, "[y/N] ") {
			io.WriteString(keyboard, one.answer+"\n")
		}
		if one.enough != nil && one.enough(output) {
			done.stopped = true
			cancel()
		}
	}

	finish := func() {}
	if one.terminal {
		var err error
		// The reader of the terminal starts here, and onWrite uses keyboard under this lock.
		out.mu.Lock()
		keyboard, finish, err = attachTerminal(cmd, out)
		out.mu.Unlock()
		if err != nil {
			return result{}, err
		}
	} else {
		ownGroup(cmd)
		if one.piped {
			cmd.Stdin = strings.NewReader("some text\n")
		}
		cmd.Stdout, cmd.Stderr = out, out
	}
	if err := cmd.Start(); err != nil {
		finish()
		return result{}, err
	}
	// The exit status is read from ProcessState.
	_ = cmd.Wait()
	finish()
	done.output, done.exit = out.String(), cmd.ProcessState.ExitCode()
	done.timedOut = ctx.Err() == context.DeadlineExceeded
	return done, nil
}

func TestAQuestionInATerminalGetsItsAnswer(t *testing.T) {
	if !hasTerminal {
		t.Skip("the runner has no terminal on this system")
	}
	ask := `printf 'Continue? [y/N] '; read answer; echo "got $answer"; exit 3`
	done, err := runSession(session{program: "/bin/sh", args: []string{"-c", ask}, terminal: true, answer: "y"})
	if err != nil || done.exit != 3 || done.output != "Continue? [y/N] y\r\ngot y\r\n" {
		t.Fatalf("got %+v, %v", done, err)
	}
}
