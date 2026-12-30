package process

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

type text struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (o *text) sink() *Sink {
	return Collect(func(b []byte) {
		o.mu.Lock()
		defer o.mu.Unlock()
		o.b.Write(b)
	})
}

func (o *text) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.b.String()
}

func (o *text) waitFor(t *testing.T, word string) {
	t.Helper()
	waitFor(t, strconv.Quote(word), func() bool { return strings.Contains(o.String(), word) })
}

func programs(t *testing.T, o Options) *Programs {
	t.Helper()
	p := New(o)
	t.Cleanup(func() {
		if err := p.Close(); err != nil {
			t.Error(err)
		}
	})
	return p
}

func mustStart(t *testing.T, p *Programs, c Command) Running {
	t.Helper()
	r, err := p.Start(c, 1)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func run(t *testing.T, c Command) (Exit, string) {
	t.Helper()
	out := &text{}
	if c.Stdout == nil {
		c.Stdout = out.sink()
		c.Stderr = c.Stdout
	}
	exit, _ := mustStart(t, programs(t, Options{}), c).Wait()
	return exit, out.String()
}

func TestExitCodeOfTheProgramIsKept(t *testing.T) {
	if exit, _ := run(t, child(t.TempDir(), "exit", "7")); exit.Code != 7 || exit.Signal != 0 {
		t.Errorf("got %+v, want code 7", exit)
	}
}

func TestLinesOfBothOutputsKeepTheirOrder(t *testing.T) {
	_, out := run(t, child(t.TempDir(), "mixed"))
	lines := strings.Fields(out)
	if len(lines) != 200 {
		t.Fatalf("got %d lines, want 200", len(lines))
	}
	for i, line := range lines {
		if line != strconv.Itoa(i) {
			t.Fatalf("line %d is %s", i, line)
		}
	}
}

func TestBigTextGoesThroughTheProgram(t *testing.T) {
	text := strings.Repeat("0123456789abcdef", 1<<16)
	c := child(t.TempDir(), "cat")
	c.Stdin = strings.NewReader(text)
	if _, out := run(t, c); out != text {
		t.Errorf("got %d bytes, want %d", len(out), len(text))
	}
}

func TestProgramThatClosesItsInputIsNotAnError(t *testing.T) {
	c := child(t.TempDir(), "close")
	c.Stdin = strings.NewReader(strings.Repeat("x", 1<<20))
	if exit, out := run(t, c); exit.Code != 0 || out != "ok" {
		t.Errorf("got %+v %q", exit, out)
	}
}

func TestInputIsEmptyWithoutATerminal(t *testing.T) {
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer read.Close()
	defer write.Close()
	c := child(t.TempDir(), "cat")
	c.Keyboard = true
	c.Timeout = deadline
	if exit, _ := mustStart(t, programs(t, Options{Keyboard: read}), c).Wait(); exit.Code != 0 {
		t.Errorf("got %+v", exit)
	}
}

func TestSlowReaderLosesNoOutput(t *testing.T) {
	count := 0
	c := child(t.TempDir(), "flood")
	c.Stdout = Collect(func(b []byte) {
		if count == 0 {
			time.Sleep(drainTime + 200*time.Millisecond)
		}
		count += bytes.Count(b, []byte("\n"))
	})
	run(t, c)
	if count != 20000 {
		t.Errorf("got %d lines, want 20000", count)
	}
}

func TestForgottenChildDoesNotHoldTheOutputAndStopsWithTheTask(t *testing.T) {
	folder := t.TempDir()
	p := programs(t, Options{})
	out := &text{}
	c := child(folder, "forgotten")
	c.Stdout = out.sink()
	begin := time.Now() // the forgotten child lives for one minute
	exit, _ := mustStart(t, p, c).Wait()
	if took := time.Since(begin); took > 30*time.Second || exit.Code != 0 || out.String() != "done" {
		t.Errorf("took %s, got %+v %q", took, exit, out)
	}
	waitChildren(t, folder, 2)
	if len(livingIn(folder)) != 1 {
		t.Error("the child must live until the end of the task")
	}
	if err := p.End(1, time.Second); err != nil {
		t.Error(err)
	}
	checkNoneLives(t, folder)
}

func TestEndOfOneTaskLeavesTheOthers(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	p := programs(t, Options{})
	for unit, folder := range []string{first, second} {
		if _, err := p.Start(child(folder, "tree", "sleep"), UnitID(unit)); err != nil {
			t.Fatal(err)
		}
		waitChildren(t, folder, 2)
	}
	if err := p.End(0, 0); err != nil {
		t.Error(err)
	}
	checkNoneLives(t, first)
	if len(livingIn(second)) != 2 {
		t.Error("the other task lost a program")
	}
}

func TestTimeoutStopsTheWholeTree(t *testing.T) {
	folder := t.TempDir()
	c := child(folder, "family")
	c.Timeout = 700 * time.Millisecond
	exit, _ := mustStart(t, programs(t, Options{Grace: 200 * time.Millisecond}), c).Wait()
	if !exit.TimedOut || exit.Code != 124 {
		t.Errorf("got %+v", exit)
	}
	checkNoneLives(t, folder)
}

func TestAfterAnInterruptOnlyTheCleanupStarts(t *testing.T) {
	p := programs(t, Options{})
	p.Interrupt(os.Interrupt)
	if _, err := p.Start(child(t.TempDir(), "exit", "0"), 1); !errors.Is(err, ErrInterrupted) {
		t.Errorf("got %v", err)
	}
	cleanup := child(t.TempDir(), "exit", "0")
	cleanup.Cleanup = true
	if exit, _ := mustStart(t, p, cleanup).Wait(); exit.Code != 0 {
		t.Errorf("the cleanup got %+v", exit)
	}
}

func TestOnlyThreeQuickInterruptsStopTheCleanup(t *testing.T) {
	folder := t.TempDir()
	now := time.Unix(0, 0)
	p := programs(t, Options{Now: func() time.Time { return now }})
	c := child(folder, "tree", "stubborn")
	c.Cleanup = true
	r := mustStart(t, p, c)
	waitChildren(t, folder, 2)
	for range 4 {
		now = now.Add(3 * time.Second)
		p.Interrupt(os.Interrupt)
	}
	if len(livingIn(folder)) != 2 {
		t.Fatal("slow presses stopped the cleanup")
	}
	p.Interrupt(os.Interrupt)
	p.Interrupt(os.Interrupt)
	r.Wait()
	checkNoneLives(t, folder)
	<-p.Forced()
	if _, err := p.Start(c, 1); !errors.Is(err, ErrInterrupted) {
		t.Errorf("a cleanup after the third press got %v", err)
	}
}

// A supervisor can send SIGTERM more than once.
func TestOtherSignalsDoNotCountForTheThreeCtrlC(t *testing.T) {
	folder := t.TempDir()
	p := programs(t, Options{Now: func() time.Time { return time.Unix(0, 0) }})
	c := child(folder, "stubborn")
	c.Cleanup = true
	mustStart(t, p, c)
	waitChildren(t, folder, 1)
	for _, sig := range []os.Signal{syscall.SIGTERM, syscall.SIGTERM, os.Interrupt, syscall.SIGHUP, os.Interrupt} {
		p.Interrupt(sig)
	}
	select {
	case <-p.Forced():
		t.Fatal("two Ctrl-C cut the cleanup")
	default:
	}
	p.Interrupt(os.Interrupt)
	select {
	case <-p.Forced():
	default:
		t.Error("the third Ctrl-C did not end everything")
	}
}

func TestFiftyInterruptsAtDifferentMomentsLeaveNothing(t *testing.T) {
	var folders []string
	for i := range 50 {
		folder := t.TempDir()
		folders = append(folders, folder)
		p := New(Options{Grace: 100 * time.Millisecond})
		r := mustStart(t, p, child(folder, "family"))
		time.Sleep(time.Duration(i) * 3 * time.Millisecond)
		p.Interrupt(os.Interrupt)
		r.Wait()
		if err := p.Close(); err != nil {
			t.Fatal(err)
		}
		checkNoneLives(t, folder)
	}
	time.Sleep(lateTime)
	for _, folder := range folders {
		checkNoneLives(t, folder)
	}
}

// lateTime is for a program that was just born and did not write its pid yet.
const lateTime = 300 * time.Millisecond

func TestDaleKilledByForceLeavesNothing(t *testing.T) {
	var folders []string
	var longest time.Duration
	for i := range 20 {
		folder := t.TempDir() // Windows gives a pid again soon
		folders = append(folders, folder)
		cmd := exec.Command(os.Args[0], daleArg, "family", folder)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		waitChildren(t, folder, 1+i%14)
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		begin := time.Now()
		waitFor(t, "the end of every program", func() bool { return len(livingIn(folder)) == 0 })
		longest = max(longest, time.Since(begin))
	}
	time.Sleep(lateTime)
	for _, folder := range folders {
		checkNoneLives(t, folder)
	}
	t.Logf("the last program ended %s after dale", longest)
}

func TestNewFileAppearsOnlyAfterASuccess(t *testing.T) {
	folder, pids := t.TempDir(), t.TempDir()
	path := filepath.Join(folder, "backup.sql")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct{ code, want string }{{"3", "old"}, {"0", "half"}} {
		c := child(pids, "exit", step.code)
		c.Stdout = ReplaceFile(path)
		if exit, _ := run(t, c); exit.Err != nil {
			t.Fatal(exit.Err)
		}
		got, _ := os.ReadFile(path)
		if string(got) != step.want {
			t.Errorf("code %s: the file has %q, want %q", step.code, got, step.want)
		}
		if entries, _ := os.ReadDir(folder); len(entries) != 1 {
			t.Errorf("code %s: %d files, want 1", step.code, len(entries))
		}
	}
}

func TestStopThrowsTheNewFileAway(t *testing.T) {
	folder, pids := t.TempDir(), t.TempDir()
	c := child(pids, "polite")
	c.Stdout = ReplaceFile(filepath.Join(folder, "new"))
	r := mustStart(t, programs(t, Options{}), c)
	waitChildren(t, pids, 1)
	r.Stop(100 * time.Millisecond)
	r.Wait()
	if entries, _ := os.ReadDir(folder); len(entries) != 0 {
		t.Errorf("%d files are left", len(entries))
	}
}

func TestMemoryCountsTheGrandchildren(t *testing.T) {
	out := &text{}
	c := child(t.TempDir(), "tree", "memory", "100")
	c.Stdout = out.sink()
	r := mustStart(t, programs(t, Options{}), c)
	out.waitFor(t, "ready")
	var u Usage
	waitFor(t, "100 MB", func() bool { u = r.Sample(); return u.Memory >= 100<<20 })
	if u.Peak < u.Memory {
		t.Errorf("the peak %d is below the memory %d", u.Peak, u.Memory)
	}
}

func TestTimeOfTheProcessorIsCounted(t *testing.T) {
	_, usage := mustStart(t, programs(t, Options{}), child(t.TempDir(), "burn")).Wait()
	if usage.CPU < 50*time.Millisecond || usage.CPU > 10*time.Second {
		t.Errorf("got %s for a billion steps", usage.CPU)
	}
}
