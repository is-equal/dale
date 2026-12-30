package run_test

import (
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/is-equal/dale/internal/engine/process"
	"github.com/is-equal/dale/internal/engine/run"
	"github.com/is-equal/dale/internal/engine/schedule"
)

// shared is a computer of 4 cores with memory to spare. The tasks of the test and other programs use its CPU.
type shared struct {
	demand float64 // what the system tells before a second read

	mu     sync.Mutex
	reads  time.Duration
	at     time.Time
	others float64 // the cores that the other programs use now
	tasks  map[schedule.RequestID]float64
	used   map[schedule.RequestID]time.Duration
	all    time.Duration
}

func newShared(others, demand float64) *shared {
	return &shared{demand: demand, at: time.Now(), others: others, tasks: map[schedule.RequestID]float64{}, used: map[schedule.RequestID]time.Duration{}}
}

// change counts the CPU until now, and then lets the programs use more or less of it.
func (s *shared) change(do func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	passed := float64(time.Since(s.at))
	s.at, s.all = time.Now(), s.all+time.Duration(s.others*passed)
	for id, cores := range s.tasks {
		s.used[id] += time.Duration(cores * passed)
		s.all += time.Duration(cores * passed)
	}
	do()
}

// Read is some microseconds after the one before, and a count of the CPU has no step in that time.
func (s *shared) Read() (m schedule.Snapshot, err error) {
	s.change(func() {
		s.reads++
		m = schedule.Snapshot{Now: time.Now().Add(s.reads * 10 * time.Microsecond), Total: 64 << 30, Free: 60 << 30, Cores: 4, CPUTime: s.all, Demand: s.demand}
	})
	return m, nil
}

// enter starts a task without history, which uses this many cores, and gives the time that it waited.
func (s *shared) enter(gate *run.Gate, id schedule.RequestID, cores float64, arrived func()) time.Duration {
	began := time.Now()
	usage := func() (u process.Usage) {
		s.change(func() { u = process.Usage{Memory: 1 << 20, CPU: s.used[id]} })
		return u
	}
	gate.Enter(schedule.Request{ID: id, Order: int(id)}, usage, func(schedule.Reason) {}, arrived, nil)
	s.change(func() { s.tasks[id] = cores })
	return time.Since(began)
}

func (s *shared) leave(gate *run.Gate, id schedule.RequestID) {
	s.change(func() { delete(s.tasks, id) })
	gate.Leave(id)
}

// group starts the tasks as a needs parallel does, and gives the time that each one waited.
func (s *shared) group(gate *run.Gate, ids ...schedule.RequestID) func() []time.Duration {
	gate.Hold(len(ids))
	waited := make([]time.Duration, len(ids))
	var all sync.WaitGroup
	for i, id := range ids {
		all.Go(func() { waited[i] = s.enter(gate, id, 1, gate.Release) })
	}
	return func() []time.Duration {
		all.Wait()
		return waited
	}
}

func expectWaits(t *testing.T, got []time.Duration, want ...time.Duration) {
	t.Helper()
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("the tasks waited %v, want %v", got, want)
		}
	}
}

func TestTheFirstGroupWaitsForNothingOnAQuietComputer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newShared(0, 0)
		gate := &run.Gate{Machine: s, Now: time.Now}
		defer gate.Close()
		expectWaits(t, s.group(gate, 1, 2, 3, 4)(), 0, 0, 0, 0)
	})
}

func TestTheFirstGroupLeavesTheCoresOfOtherProgramsAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newShared(3.5, 3.5)
		gate := &run.Gate{Machine: s, Now: time.Now}
		defer gate.Close()
		waited := s.group(gate, 1, 2, 3)
		time.Sleep(5*time.Second - time.Millisecond)
		s.change(func() { s.others = 0 })
		got := waited()
		if got[0] != 0 || got[1] < 5*time.Second || got[2] < 5*time.Second || got[2] > 6*time.Second {
			t.Fatalf("the tasks waited %v, want only the first one before the other programs end", got)
		}
	})
}

func TestOtherProgramsNeverTakeMoreThanTheCoresThatDaleHas(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newShared(20, 20) // a count of more cores than dale can use
		gate := &run.Gate{Machine: s, Now: time.Now}
		defer gate.Close()
		s.enter(gate, 1, 0, func() {})
		stop, busy := make(chan struct{}), 0.0
		time.AfterFunc(2*time.Second, func() { close(stop) })
		tell := func(why schedule.Reason) { busy = max(busy, why.Busy) }
		gate.Enter(schedule.Request{ID: 2}, func() process.Usage { return process.Usage{} }, tell, func() {}, stop)
		if busy != 5 {
			t.Errorf("%v cores are taken, want the 4 of the computer and the forecast of the task", busy)
		}
	})
}

func TestAWrongGuessOfTheCPUCostsOneInterval(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newShared(0, 14)
		gate := &run.Gate{Machine: s, Now: time.Now}
		defer gate.Close()
		expectWaits(t, s.group(gate, 1, 2, 3)(), 0, 100*time.Millisecond, 100*time.Millisecond)
	})
}

func TestALaterGroupSeesTheCPUOfOtherProgramsAndNotTheOneOfATaskThatEnded(t *testing.T) {
	// The gate takes a sample each 500 ms. So the end after 2030 ms takes none, and the one after 2300 ms does.
	for name, c := range map[string]struct {
		others float64
		end    time.Duration
		waits  bool
	}{
		"other programs":                        {3.5, 2030 * time.Millisecond, true},
		"other programs, a sample at the end":   {3.5, 2300 * time.Millisecond, true},
		"a quiet computer":                      {0, 2030 * time.Millisecond, false},
		"a quiet computer, a sample at the end": {0, 2300 * time.Millisecond, false},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := newShared(c.others, 0)
				gate := &run.Gate{Machine: s, Now: time.Now}
				defer gate.Close()
				s.enter(gate, 1, 4-c.others, func() {})
				time.Sleep(c.end)
				s.leave(gate, 1)
				waited := s.group(gate, 2, 3)
				time.Sleep(3 * time.Second)
				s.change(func() { s.others = 0 })
				if got := waited(); got[0] != 0 || (got[1] >= 3*time.Second) != c.waits || !c.waits && got[1] != 0 {
					t.Errorf("the tasks waited %v", got)
				}
			})
		})
	}
}
