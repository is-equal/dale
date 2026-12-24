package schedule_test

import (
	"bufio"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/is-equal/dale/internal/engine/schedule"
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
	if job == "wait" {
		// OpenStore here can make the folder again after the test deleted it.
		_, err := io.Copy(io.Discard, os.Stdin)
		return err
	}
	s, err := schedule.OpenStore(dir, nil)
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
		err = l.Update(func(claims []schedule.Claim) []schedule.Claim {
			var sum int64
			for _, c := range claims {
				sum += c.Memory
			}
			if sum+400 > 1000 {
				answer = "full"
				return claims
			}
			return append(claims, schedule.Claim{Task: "t", Memory: 400})
		})
		if err == nil && answer == "took" {
			err = startChild()
		}
		if err != nil {
			return err
		}
	case "guarded lock":
		l, err := s.Lock("database", schedule.LockHolder{Task: "migrate"})
		if err != nil {
			return err
		}
		if err := startChild(l.File()); err != nil {
			return err
		}
	case "lock":
		l, err := s.Lock("database", schedule.LockHolder{Task: "migrate", PID: os.Getpid()})
		var busy *schedule.BusyError
		switch {
		case errors.As(err, &busy):
			answer = "busy"
		case err != nil:
			return err
		default:
			defer l.Release()
		}
	case "record":
		h := s.History(app, size, clock)
		if err := errors.Join(h.Record(build, schedule.PastRun{Memory: mb}), h.Write()); err != nil {
			return err
		}
	}
	os.Stdout.WriteString(answer + "\n")
	_, err = io.Copy(io.Discard, os.Stdin)
	return err
}

// startChild starts a program that lives until the test ends, also when this dale dies.
func startChild(files ...*os.File) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(self)
	cmd.Env = append(os.Environ(), "STATE_TEST_JOB=wait")
	cmd.Stdin, cmd.ExtraFiles = os.Stdin, files
	return cmd.Start()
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
	// Wait of cmd also closes the input, and that ends the programs that must live on.
	p.cmd.Process.Wait()
}

func claims(t *testing.T, l *schedule.Ledger) []schedule.Claim {
	t.Helper()
	var seen []schedule.Claim
	err := l.Update(func(c []schedule.Claim) []schedule.Claim {
		seen = c
		return c
	})
	if err != nil {
		t.Fatal(err)
	}
	return seen
}

func TestClaimsOfSeveralDalesNeverPassTheLimitAndDieWithTheirDaleButNotWithItsPrograms(t *testing.T) {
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

func TestABrokenClaimFileOfALiveDaleIsIgnoredUntilItWritesAgain(t *testing.T) {
	dir := t.TempDir()
	s := open(t, dir)
	other, err := s.Ledger()
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	paths, _ := filepath.Glob(filepath.Join(dir, "claims", "*"))
	if err := os.WriteFile(paths[0], []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	mine, err := s.Ledger()
	if err != nil {
		t.Fatal(err)
	}
	defer mine.Close()
	if got := claims(t, mine); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
	err = other.Update(func([]schedule.Claim) []schedule.Claim { return []schedule.Claim{{Task: "a"}} })
	if err != nil {
		t.Fatal(err)
	}
	if got := claims(t, mine); len(got) != 1 || !got[0].Elsewhere {
		t.Fatalf("got %+v", got)
	}
}

// hold takes the short lock of the user, as a dale that cannot go on, until the function that it gives runs.
func hold(t *testing.T, dir string) (release func()) {
	t.Helper()
	l, err := open(t, dir).Ledger()
	if err != nil {
		t.Fatal(err)
	}
	held, free, ended := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(ended)
		l.Update(func(c []schedule.Claim) []schedule.Claim {
			close(held)
			<-free
			return c
		})
		l.Close()
	}()
	<-held
	release = sync.OnceFunc(func() {
		close(free)
		<-ended
	})
	t.Cleanup(release)
	return release
}

func keep(c []schedule.Claim) []schedule.Claim { return c }

func TestTheWaitForADaleThatCannotGoOnHasALimit(t *testing.T) {
	dir := t.TempDir()
	l, err := open(t, dir).Ledger()
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	release := hold(t, dir)
	began := time.Now()
	for range 10 {
		if err := l.Update(keep); !errors.Is(err, schedule.ErrBusy) {
			t.Fatalf("got %v", err)
		}
	}
	if waited := time.Since(began); waited > 10*time.Second {
		t.Errorf("10 tasks waited %v, so each one waits again", waited)
	}
	release()
	if err := l.Update(keep); err != nil {
		t.Errorf("the lock is free: %v", err)
	}
}

func TestACtrlCEndsTheWaitForADaleThatCannotGoOn(t *testing.T) {
	dir, stop := t.TempDir(), make(chan struct{})
	s, err := schedule.OpenStore(dir, stop)
	if err != nil {
		t.Fatal(err)
	}
	release := hold(t, dir)
	close(stop)
	if _, err := s.Ledger(); !errors.Is(err, schedule.ErrStopped) {
		t.Fatalf("got %v", err)
	}
	release()
	if l, err := s.Ledger(); err != nil {
		t.Errorf("the last writes do not work after a Ctrl-C: %v", err)
	} else {
		l.Close()
	}
}

func TestTheGuardianKeepsANamedLockAfterItsDaleDies(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the Job Object ends the programs together with dale")
	}
	dir := t.TempDir()
	kill(t, withAnswer(t, startAll(t, 1, "guarded lock", dir), "took")[0])
	_, err := open(t, dir).Lock("database", schedule.LockHolder{})
	if _, ok := errors.AsType[*schedule.BusyError](err); !ok {
		t.Fatalf("the lock is open: %v", err)
	}
}

func TestANamedLockHasOneHolderAndIsFreeWhenTheHolderDies(t *testing.T) {
	dir := t.TempDir()
	took := withAnswer(t, startAll(t, 8, "lock", dir), "took")
	if len(took) != 1 {
		t.Fatalf("%d holders, want 1", len(took))
	}
	s := open(t, dir)
	_, err := s.Lock("database", schedule.LockHolder{Task: "seed"})
	var busy *schedule.BusyError
	if !errors.As(err, &busy) || busy.Holder.Task != "migrate" || busy.Holder.PID != took[0].cmd.Process.Pid {
		t.Fatalf("got %v %+v", err, busy)
	}
	other, err := s.Lock("Database", schedule.LockHolder{Task: "seed"})
	if err != nil {
		t.Fatalf("another name: %v", err)
	}
	other.Release()
	kill(t, took[0])
	l, err := s.Lock("database", schedule.LockHolder{Task: "seed"})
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
	if f := forecast(open(t, dir).History(app, size, clock), build); !f.Known {
		t.Fatalf("a run was lost: %+v", f)
	}
}
