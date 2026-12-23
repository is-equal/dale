package state_test

import (
	"bufio"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"github.com/is-equal/dale/internal/sched"
	"github.com/is-equal/dale/internal/state"
)

// TestMain also runs the test binary as another dale, which answers one line and then holds
// what it took until its input closes.
func TestMain(m *testing.M) {
	job, dir := os.Getenv("STATE_TEST_JOB"), os.Getenv("STATE_TEST_DIR")
	if job == "" {
		os.Exit(m.Run())
	}
	if err := dale(job, dir); err != nil {
		os.Stdout.WriteString(err.Error() + "\n")
		os.Exit(1)
	}
}

func dale(job, dir string) error {
	s, err := state.Open(dir)
	if err != nil {
		return err
	}
	answer := "took"
	switch job {
	case "claim":
		l, err := s.Ledger()
		if err != nil {
			return err
		}
		defer l.Close()
		err = l.Update(func(claims []sched.Claim) []sched.Claim {
			var sum int64
			for _, c := range claims {
				sum += c.Memory
			}
			if sum+400 > 1000 {
				answer = "full"
				return claims
			}
			return append(claims, sched.Claim{Task: "t", Memory: 400})
		})
		if err != nil {
			return err
		}
	case "lock":
		l, err := s.Lock("database", state.Holder{Task: "migrate", PID: os.Getpid()})
		var busy *state.BusyError
		switch {
		case errors.As(err, &busy):
			answer = "busy"
		case err != nil:
			return err
		default:
			defer l.Release()
		}
	case "record":
		if err := s.History(size, clock).Record(build, state.Run{Memory: mb}); err != nil {
			return err
		}
	}
	os.Stdout.WriteString(answer + "\n")
	_, err = io.Copy(io.Discard, os.Stdin)
	return err
}

type process struct {
	cmd    *exec.Cmd
	answer string
}

// startAll runs the processes at the same time and waits for the answer of each.
func startAll(t *testing.T, n int, job, dir string) []process {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	all := make([]process, n)
	var wg sync.WaitGroup
	for i := range all {
		cmd := exec.Command(self)
		// The race detector sleeps 1 s at each exit by default.
		cmd.Env = append(os.Environ(), "STATE_TEST_JOB="+job, "STATE_TEST_DIR="+dir, "GORACE=atexit_sleep_ms=0")
		in, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		out, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			in.Close()
			cmd.Wait()
		})
		wg.Go(func() {
			line, _ := bufio.NewReader(out).ReadString('\n')
			all[i] = process{cmd, strings.TrimSpace(line)}
		})
	}
	wg.Wait()
	return all
}

func withAnswer(t *testing.T, all []process, answer string) []process {
	t.Helper()
	var some []process
	for _, p := range all {
		if p.answer == answer {
			some = append(some, p)
		} else if p.answer != "took" && p.answer != "full" && p.answer != "busy" {
			t.Fatalf("process failed: %q", p.answer)
		}
	}
	return some
}

func kill(t *testing.T, p process) {
	t.Helper()
	if err := p.cmd.Process.Kill(); err != nil { // SIGKILL on unix
		t.Fatal(err)
	}
	p.cmd.Wait()
}

func claims(t *testing.T, l *state.Ledger) []sched.Claim {
	t.Helper()
	var seen []sched.Claim
	err := l.Update(func(c []sched.Claim) []sched.Claim {
		seen = c
		return c
	})
	if err != nil {
		t.Fatal(err)
	}
	return seen
}

func TestClaimsOfSeveralDalesNeverPassTheLimitAndDieWithTheirDale(t *testing.T) {
	dir := t.TempDir()
	took := withAnswer(t, startAll(t, 8, "claim", dir), "took")
	if len(took) != 2 {
		t.Fatalf("%d dales took a claim, want 2", len(took))
	}
	l, err := open(t, dir).Ledger()
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if got := claims(t, l); len(got) != 2 || !got[0].Elsewhere {
		t.Fatalf("got %+v", got)
	}
	kill(t, took[0])
	if got := claims(t, l); len(got) != 1 {
		t.Fatalf("after the kill: %+v", got)
	}
}

func TestABrokenClaimFileIsIgnored(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	mine, err := s.Ledger()
	if err != nil {
		t.Fatal(err)
	}
	defer mine.Close()
	if err := os.WriteFile(dir+"/claims/broken", []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := mine.Update(func(c []sched.Claim) []sched.Claim { return append(c, sched.Claim{Task: "a"}) }); err != nil {
		t.Fatal(err)
	}
	if got := claims(t, mine); len(got) != 1 || got[0].Elsewhere {
		t.Fatalf("got %+v", got)
	}
}

func TestANamedLockHasOneHolderAndIsFreeWhenTheHolderDies(t *testing.T) {
	dir := t.TempDir()
	took := withAnswer(t, startAll(t, 8, "lock", dir), "took")
	if len(took) != 1 {
		t.Fatalf("%d holders, want 1", len(took))
	}
	s := open(t, dir)
	_, err := s.Lock("database", state.Holder{Task: "seed"})
	var busy *state.BusyError
	if !errors.As(err, &busy) || busy.Holder.Task != "migrate" || busy.Holder.PID != took[0].cmd.Process.Pid {
		t.Fatalf("got %v %+v", err, busy)
	}
	other, err := s.Lock("Database", state.Holder{Task: "seed"})
	if err != nil {
		t.Fatalf("another name: %v", err)
	}
	other.Release()
	kill(t, took[0])
	l, err := s.Lock("database", state.Holder{Task: "seed"})
	if err != nil {
		t.Fatalf("after the kill: %v", err)
	}
	if err := l.Release(); err != nil {
		t.Fatal(err)
	}
}

func TestRunsRecordedAtTheSameTimeAreAllKept(t *testing.T) {
	dir := t.TempDir()
	withAnswer(t, startAll(t, 3, "record", dir), "took")
	if f := open(t, dir).History(size, clock).Forecast(build); !f.Known {
		t.Fatalf("a run was lost: %+v", f)
	}
}
