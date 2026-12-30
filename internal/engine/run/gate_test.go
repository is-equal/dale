package run_test

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/is-equal/dale/internal/engine/process"
	"github.com/is-equal/dale/internal/engine/run"
	"github.com/is-equal/dale/internal/engine/schedule"
)

// container has 512 MB, so a task of 450 MB does not fit.
type container struct{}

func (container) Read() (schedule.Snapshot, error) {
	return schedule.Snapshot{Now: time.Unix(1000, 0), Total: 512 << 20, Free: 400 << 20, Cores: 2}, nil
}

// openGate gives the gate of one dale of the user that dir belongs to.
func openGate(t *testing.T, dir string) *run.Gate {
	t.Helper()
	store, err := schedule.OpenStore(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	ledger := store.Ledger()
	gate := &run.Gate{Machine: container{}, Ledger: ledger, Now: time.Now}
	t.Cleanup(func() {
		gate.Close()
		ledger.Close()
	})
	return gate
}

func request(id schedule.RequestID, memory int64) schedule.Request {
	return schedule.Request{ID: id, Memory: memory, CPU: 1, Known: true}
}

func noUsage() process.Usage { return process.Usage{} }

func TestABlockedScreenOfOneDaleDoesNotStopAnother(t *testing.T) {
	dir := t.TempDir()
	blocked, other := openGate(t, dir), openGate(t, dir)
	other.Alone = func(err error) { t.Errorf("the other dale gave up its wait: %v", err) }
	blocked.Enter(request(1, 450<<20), noUsage, func(schedule.Reason) {}, func() {}, nil)

	writes, free, stop, ended := make(chan struct{}), make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(ended)
		var once sync.Once
		write := func(schedule.Reason) {
			once.Do(func() { close(writes) })
			<-free
		}
		blocked.Enter(request(2, 450<<20), noUsage, write, func() {}, stop)
	}()
	<-writes

	started := make(chan struct{})
	go func() {
		other.Enter(request(1, 1<<20), noUsage, func(schedule.Reason) {}, func() {}, nil)
		close(started)
	}()
	select {
	case <-started:
	case <-time.After(20 * time.Second):
		t.Error("the other dale waits for the screen of the first one")
	}
	close(stop)
	close(free)
	<-ended
	<-started
}

// slow is a container where 1 s passes between two reads.
type slow struct{ now time.Time }

func (s *slow) Read() (schedule.Snapshot, error) {
	s.now = s.now.Add(time.Second)
	m, err := container{}.Read()
	m.Now = s.now
	return m, err
}

func TestAnotherDaleSeesOnlyTheChangesThatMatter(t *testing.T) {
	dir := t.TempDir()
	gate := openGate(t, dir)
	gate.Machine = &slow{now: time.Unix(1000, 0)}
	store, err := schedule.OpenStore(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	other := store.Ledger()
	defer other.Close()

	var memory atomic.Uint64
	usage := func() process.Usage { return process.Usage{Memory: memory.Load()} }
	gate.Enter(request(1, 200<<20), usage, func(schedule.Reason) {}, func() {}, nil)
	for _, step := range []struct {
		name       string
		used, seen int64 // in MB
	}{
		{"the first measure", 1, 1},
		{"a small change", 3, 1},
		{"a large change", 100, 100},
		{"a small change after it", 95, 100},
	} {
		memory.Store(uint64(step.used) << 20)
		gate.Hold(1)
		gate.Release() // decides now
		if got := claimsOf(t, other); len(got) != 1 || got[0].MemoryNow != step.seen<<20 {
			t.Errorf("%s: got %+v, want %d MB", step.name, got, step.seen)
		}
	}
	gate.Leave(1)
	if got := claimsOf(t, other); len(got) != 0 {
		t.Errorf("the task ended: got %+v", got)
	}
}

func claimsOf(t *testing.T, l *schedule.Ledger) (seen []schedule.Claim) {
	t.Helper()
	err := l.Update(func(claims []schedule.Claim) []schedule.Claim {
		seen = claims
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return seen
}

// broken is a ledger that does not work.
type broken struct{ error }

func (b broken) Update(func([]schedule.Claim) []schedule.Claim) error { return b.error }

func TestWithoutTheLedgerDaleSaysItOnceAndGoesOn(t *testing.T) {
	var said int
	gate := &run.Gate{Machine: container{}, Ledger: broken{schedule.ErrBusy}, Now: time.Now, Alone: func(error) { said++ }}
	defer gate.Close()
	for id := schedule.RequestID(1); id <= 3; id++ {
		gate.Enter(request(id, 1<<20), noUsage, func(schedule.Reason) {}, func() {}, nil)
	}
	if said != 1 {
		t.Fatalf("dale says it %d times", said)
	}
}

func TestNoTaskStartsWhenACtrlCEndsTheWaitForAnotherDale(t *testing.T) {
	gate := &run.Gate{Machine: container{}, Ledger: broken{schedule.ErrStopped}, Now: time.Now, Alone: func(error) { t.Error("dale warns") }}
	defer gate.Close()
	stop := make(chan struct{})
	close(stop)
	if _, started := gate.Enter(request(1, 1<<20), noUsage, func(schedule.Reason) {}, func() {}, stop); started {
		t.Error("the task started")
	}
}

func TestACallWarnsOfLowMemoryOnce(t *testing.T) {
	gate := &run.Gate{Machine: container{}, Now: time.Now}
	defer gate.Close()
	var warnings int
	for id := schedule.RequestID(1); id <= 3; id++ {
		low, _ := gate.Enter(request(id, 450<<20), noUsage, func(schedule.Reason) {}, func() {}, nil)
		if low.Kind == schedule.LowMemory {
			warnings++
		}
		gate.Leave(id)
	}
	if warnings != 1 {
		t.Fatalf("%d warnings", warnings)
	}
}
