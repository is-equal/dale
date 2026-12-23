package sched_test

import (
	"slices"
	"testing"
	"time"

	"github.com/is-equal/dale/internal/sched"
)

const (
	mb = int64(1 << 20)
	gb = int64(1 << 30)
)

var now = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

// machine has a margin of 512 MB.
func machine(free int64) sched.Snapshot {
	return sched.Snapshot{Now: now, Total: 4 * gb, Free: free, Cores: 8}
}

func known(id int, memory int64) sched.Request {
	return sched.Request{ID: sched.RequestID(id), Task: "t", Memory: memory, CPU: 1, Known: true, Order: id}
}

func unknown(id int) sched.Request {
	return sched.Request{ID: sched.RequestID(id), Task: "t", Order: id}
}

func queueOf(n int, request func(int) sched.Request) []sched.Request {
	var q []sched.Request
	for i := 1; i <= n; i++ {
		q = append(q, request(i))
	}
	return q
}

func running(memory, used int64) sched.Claim {
	return sched.Claim{Task: "build", Memory: memory, MemoryNow: used, CPU: 1, Known: true, Started: now.Add(-time.Minute)}
}

func started(d []sched.Decision) []sched.RequestID {
	var ids []sched.RequestID
	for _, one := range d {
		if one.Start {
			ids = append(ids, one.Request)
		}
	}
	return ids
}

func TestTasksStartOnlyWhileTheForecastsFit(t *testing.T) {
	// The experiment of the research: eight tasks of 350 MB under a ceiling of 1500 MB.
	big := func(id int) sched.Request { return known(id, 385*mb) }
	tests := []struct {
		name string
		free int64
		want int
	}{
		{"an idle machine takes what fits", 2012 * mb, 3},
		{"a program of 450 MB outside dale takes its place", (2012 - 450) * mb, 2},
		{"one task runs even when nothing fits", 100 * mb, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := started(sched.Decide(machine(tt.free), nil, queueOf(8, big), sched.Policy{}))
			if len(got) != tt.want {
				t.Fatalf("started %v, want %d tasks", got, tt.want)
			}
		})
	}
}

func TestMemoryThatATaskAlreadyUsesIsNotCountedTwice(t *testing.T) {
	tests := []struct {
		name  string
		used  int64
		start bool
	}{
		{"nothing used yet, so all of it is still reserved", 0, false},
		{"all of it used, so the free memory already shows it", gb, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := sched.Decide(machine(2*gb), []sched.Claim{running(gb, tt.used)}, []sched.Request{known(1, gb)}, sched.Policy{})
			if d[0].Start != tt.start {
				t.Fatalf("start = %v, reason %+v", d[0].Start, d[0].Reason)
			}
		})
	}
}

func TestEachWaitSaysItsReason(t *testing.T) {
	cpuFull := running(mb, mb)
	cpuFull.CPUNow = 7
	young := sched.Claim{Task: "a", Memory: mb, Started: now.Add(-time.Second)}
	growing := sched.Claim{Task: "b", Memory: mb, Started: now.Add(-time.Minute), Growth: 0.2}
	settled := sched.Claim{Task: "c", Memory: mb, Started: now.Add(-time.Minute)}
	pressed := machine(3 * gb)
	pressed.Pressure = true
	busyOutside := machine(3 * gb)
	busyOutside.BusyCPU = 7.5
	heavy := known(1, gb)
	heavy.CPU = 4

	tests := []struct {
		name    string
		machine sched.Snapshot
		claims  []sched.Claim
		request sched.Request
		want    sched.Kind
	}{
		{"the system reports memory pressure", pressed, []sched.Claim{running(mb, mb)}, known(1, mb), sched.WaitPressure},
		{"the free memory is too small", machine(gb), []sched.Claim{running(mb, mb)}, known(1, gb), sched.WaitMemory},
		{"the cores are taken", machine(3 * gb), []sched.Claim{cpuFull}, heavy, sched.WaitCPU},
		{"a program outside dale takes the cores", busyOutside, []sched.Claim{running(mb, mb)}, heavy, sched.WaitCPU},
		{"a small task does not wait for CPU", machine(3 * gb), []sched.Claim{cpuFull, cpuFull}, known(1, mb), sched.NoReason},
		{"two unknown tasks, one of them young", machine(3 * gb), []sched.Claim{young, settled}, unknown(1), sched.WaitFirstRun},
		{"two unknown tasks, one of them grows", machine(3 * gb), []sched.Claim{growing, settled}, unknown(1), sched.WaitFirstRun},
		{"two unknown tasks that stopped growing", machine(3 * gb), []sched.Claim{settled, settled}, unknown(1), sched.NoReason},
		{"a known task does not wait for unknown ones", machine(3 * gb), []sched.Claim{young, young}, known(1, mb), sched.NoReason},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := sched.Decide(tt.machine, tt.claims, []sched.Request{tt.request}, sched.Policy{})
			if d[0].Reason.Kind != tt.want || d[0].Start != (tt.want == sched.NoReason) {
				t.Fatalf("start = %v, reason %+v", d[0].Start, d[0].Reason)
			}
		})
	}
}

func TestTasksWithoutHistoryStartStepByStep(t *testing.T) {
	d := sched.Decide(machine(3*gb), nil, queueOf(5, unknown), sched.Policy{})
	if got := started(d); len(got) != 2 {
		t.Fatalf("started %v, want 2", got)
	}
	if d[0].Claim.Memory != 3*gb/5 || d[0].Claim.CPU != 1 {
		t.Fatalf("first forecast %+v, want a fifth of the free memory and 1 core", d[0].Claim)
	}
}

func TestOneTaskStartsWithoutRoomAndSaysSo(t *testing.T) {
	d := sched.Decide(machine(4*gb), nil, []sched.Request{known(1, 9*gb)}, sched.Policy{})
	if !d[0].Start || d[0].Reason.Kind != sched.LowMemory {
		t.Fatalf("got %+v", d[0])
	}
}

func TestSpawnIsNotATaskThatEnds(t *testing.T) {
	server := running(3*gb, 3*gb)
	server.Spawn = true
	d := sched.Decide(machine(100*mb), []sched.Claim{server}, []sched.Request{known(1, gb)}, sched.Policy{})
	if !d[0].Start {
		t.Fatalf("the task waits for a program that does not end: %+v", d[0].Reason)
	}
}

func TestANestedDaleStartsItsFirstTaskInTheRoomThatTheOuterTaskHolds(t *testing.T) {
	outer := running(gb, 0)
	outer.Elsewhere = true
	for _, nested := range []bool{true, false} {
		d := sched.Decide(machine(gb), []sched.Claim{outer}, []sched.Request{known(1, gb)}, sched.Policy{Nested: nested})
		if d[0].Start != nested || d[0].Reason.Kind == sched.LowMemory {
			t.Fatalf("nested = %v: got %+v", nested, d[0])
		}
	}
}

func TestTheLongestPathGoesFirstAndThenTheOrderOfTheFile(t *testing.T) {
	long := known(3, mb)
	long.Rest = time.Minute
	q := []sched.Request{known(2, mb), known(1, mb), long}
	got := started(sched.Decide(machine(3*gb), nil, q, sched.Policy{}))
	if want := []sched.RequestID{3, 1, 2}; !slices.Equal(got, want) {
		t.Fatalf("order %v, want %v", got, want)
	}
}

func TestATaskThatWaitsOneMinuteIsPassedOnlyBySmallTasks(t *testing.T) {
	old := known(1, 2*gb)
	old.Since = now.Add(-time.Minute)
	long := known(2, gb)
	long.Rest = time.Hour
	d := sched.Decide(machine(2*gb), []sched.Claim{running(mb, mb)}, []sched.Request{long, old, known(3, mb)}, sched.Policy{})
	if got := started(d); !slices.Equal(got, []sched.RequestID{3}) {
		t.Fatalf("started %v, want only the small task", got)
	}
	if d[1].Reason.Kind != sched.WaitTurn {
		t.Fatalf("got %+v, want a wait for its turn", d[1].Reason)
	}
}

func TestWithResourcesOffOneTaskRunsForEachCore(t *testing.T) {
	m := machine(0)
	m.Cores, m.Pressure = 3, true
	got := started(sched.Decide(m, nil, queueOf(5, func(id int) sched.Request { return known(id, 9*gb) }), sched.Policy{Off: true}))
	if len(got) != 3 {
		t.Fatalf("started %v, want 3", got)
	}
}
