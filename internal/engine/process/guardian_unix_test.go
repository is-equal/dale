//go:build unix

package process

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func init() {
	terminalDales["with a guardian that stops for a moment"] = func(folder string) int {
		p := New(Options{})
		g, err := p.guardian()
		if err != nil || g.process.Signal(unix.SIGSTOP) != nil {
			return 1
		}
		if _, err := p.Start(child(folder, "tree", "sleep"), 0); err != nil {
			return 1
		}
		if g.process.Signal(unix.SIGCONT) != nil {
			return 1
		}
		_ = os.WriteFile(filepath.Join(folder, "started"), nil, 0o600)
		time.Sleep(time.Minute)
		return 0
	}
}

// fill writes lines that change nothing until the pipe has no room for one more.
func fill(t *testing.T, g *guardian) {
	t.Helper()
	conn, err := g.pipe.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.Control(func(pipe uintptr) {
		var flags int
		if flags, err = unix.FcntlInt(pipe, unix.F_GETFL, 0); err != nil {
			return
		}
		_, _ = unix.FcntlInt(pipe, unix.F_SETFL, flags|unix.O_NONBLOCK)
		for err == nil {
			_, err = unix.Write(int(pipe), []byte("ended 0\n"))
		}
		_, _ = unix.FcntlInt(pipe, unix.F_SETFL, flags)
	})
	if err != unix.EAGAIN {
		t.Fatal(err)
	}
}

func inTime(t *testing.T, what string, work func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); work() }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatalf("%s hangs", what)
	}
}

func TestStoppedGuardianWithAFullPipeBlocksNothing(t *testing.T) {
	for name, startsBefore := range map[string]bool{"next start": false, "interrupt": true} {
		t.Run(name, func(t *testing.T) {
			folder := t.TempDir()
			p := programs(t, Options{Grace: 200 * time.Millisecond})
			g, err := p.guardian()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = g.process.Signal(unix.SIGCONT) })
			stopAndFill := func() {
				if err := g.process.Signal(unix.SIGSTOP); err != nil {
					t.Fatal(err)
				}
				fill(t, g)
			}
			if !startsBefore {
				stopAndFill()
			}
			var r Running
			inTime(t, "the start", func() { r, err = p.Start(child(folder, "sleep"), 1) })
			if err != nil {
				t.Fatal(err)
			}
			waitChildren(t, folder, 1)
			if startsBefore {
				stopAndFill()
			}
			p.Interrupt(os.Interrupt)
			inTime(t, "Ctrl-C", func() { r.Wait() })
			cleanup := child(t.TempDir(), "exit", "0")
			cleanup.Cleanup = true
			inTime(t, "on exit", func() {
				if r, err = p.Start(cleanup, 2); err == nil {
					r.Wait()
				}
			})
			if err != nil {
				t.Error(err)
			}
			inTime(t, "Close", func() { err = p.Close() })
			if err != nil {
				t.Error(err)
			}
			checkNoneLives(t, folder)
		})
	}
}

// The guardian here is a program that runs, and the test reads the pipe in its place, but late.
func TestSlowGuardianLosesNoLine(t *testing.T) {
	slow := exec.Command(os.Args[0], childArg, "sleep", t.TempDir())
	if err := slow.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = slow.Process.Kill(); _ = slow.Wait() })
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	g := &guardian{pipe: write, process: slow.Process}
	if _, err := write.WriteString("began 7 4242\nbegan 8 4343\n"); err != nil {
		t.Fatal(err)
	}
	fill(t, g)
	go func() { g.ended(7); g.close() }()
	time.Sleep(5 * stoppedCheck)
	if len(alive([]int{slow.Process.Pid})) != 1 {
		t.Fatal("dale killed a guardian that runs")
	}
	groups, closed := readGroups(read)
	if len(groups) != 1 || groups["8"] == nil || !closed {
		t.Errorf("got the groups %v and closed %t, want only the group 8 and true", groups, closed)
	}
}

// The missing part can name a program that dale did not start.
func TestGuardianDoesNotUseALineThatDaleDidNotFinish(t *testing.T) {
	groups, _ := readGroups(strings.NewReader("began 1 4242\nbegan 2 4343 10:1 11:"))
	if len(groups) != 1 || groups["1"] == nil {
		t.Errorf("got the groups %v, want only the group 1", groups)
	}
}

func TestGuardianThatStoppedForAMomentStillEndsThePrograms(t *testing.T) {
	folder := t.TempDir()
	dale := exec.Command(os.Args[0], daleArg, "with a guardian that stops for a moment", folder)
	if err := dale.Start(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the start", func() bool {
		_, err := os.Stat(filepath.Join(folder, "started"))
		return err == nil
	})
	waitChildren(t, folder, 2)
	_ = dale.Process.Kill()
	_ = dale.Wait()
	waitFor(t, "the end of every program", func() bool { return len(livingIn(folder)) == 0 })
}
