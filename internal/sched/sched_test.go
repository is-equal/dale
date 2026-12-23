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

func TestAStartWarnsOnlyWhenTheTaskMayNotFit(t *testing.T) {
	pressed := sched.Snapshot{Now: now, Total: 16 * gb, Free: 2400 * mb, Cores: 8, Pressure: true}
	container := sched.Snapshot{Now: now, Total: 512 * mb, Free: 400 * mb, Cores: 2}
	ranOnce := func(memory int64) sched.Request {
		r := known(1, memory)
		r.Known = false
		return r
	}

	tests := []struct {
		name    string
		machine sched.Snapshot
		request sched.Request
		waited  time.Duration
		warns   bool
	}{
		{"a tiny task that ran once, under pressure", pressed, ranOnce(3 * mb), 0, false},
		{"a tiny task that ran once and waited", pressed, ranOnce(3 * mb), time.Minute, false},
		{"a tiny known task, under pressure", pressed, known(1, 3*mb), 0, false},
		{"a task without history, under pressure", pressed, unknown(1), 0, false},
		{"a medium task, under pressure", pressed, known(1, gb), 0, false},
		{"a medium task that waited", pressed, known(1, gb), time.Minute, true},
		{"a task that takes most of the free memory", pressed, known(1, 2*gb), 0, true},
		{"a task larger than the free memory", machine(4 * gb), known(1, 9*gb), 0, true},
		{"a small task in a container", container, ranOnce(30 * mb), 0, false},
		{"a task without history in a container", container, unknown(1), 0, false},
		{"a large task in a container", container, known(1, 300*mb), 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.request.Since = now.Add(-tt.waited)
			d := sched.Decide(tt.machine, nil, []sched.Request{tt.request}, sched.Policy{})
			if warned := d[0].Reason.Kind == sched.LowMemory; !d[0].Start || warned != tt.warns {
				t.Fatalf("start = %v, reason %+v", d[0].Start, d[0].Reason)
			}
		})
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
		if warned := d[0].Reason.Kind == sched.LowMemory; !d[0].Start || warned == nested {
			t.Fatalf("nested = %v: got %+v", nested, d[0])
		}
	}
}

func TestTheFirstTaskOfADaleBesideAnotherDale(t *testing.T) {
	// 16 GB, so the margin is 1.6 GB, and 1.9 GB free, as on a Mac with a browser.
	machine := sched.Snapshot{Now: now, Total: 16 * gb, Free: 1900 * mb, Cores: 8}
	short := machine
	short.Free = gb
	other := func(memory int64, usual, age time.Duration) sched.Claim {
		return sched.Claim{Task: "other", Memory: memory, MemoryNow: memory, CPU: 8, CPUNow: 8, Known: true,
			Usual: usual, Started: now.Add(-age), Elsewhere: true}
	}
	build := other(6*gb, 5*time.Minute, 2*time.Minute)
	spawn := build
	spawn.Spawn = true
	young := build
	young.MemoryNow = 0

	tests := []struct {
		name    string
		machine sched.Snapshot
		other   sched.Claim
		request sched.Request
		waited  time.Duration
		want    sched.Kind
	}{
		{"a light task does not wait for a heavy one", short, build, known(1, 10*mb), 0, sched.NoReason},
		{"an unknown task does not wait while the machine has memory", machine, build, unknown(1), 0, sched.NoReason},
		{"an unknown task waits when memory is really short", short, build, unknown(1), 0, sched.WaitMemory},
		{"a heavy task waits for a heavy one", machine, build, known(1, 4*gb), 0, sched.WaitMemory},
		{"it waits also before the other took its memory", sched.Snapshot{Now: now, Total: 16 * gb, Free: 8 * gb, Cores: 8}, young, known(1, 4*gb), 0, sched.WaitMemory},
		{"the end of a light one gives no room", machine, other(10*mb, time.Hour, time.Minute), known(1, 4*gb), 0, sched.LowMemory},
		{"a spawn does not end", machine, spawn, known(1, 4*gb), 0, sched.LowMemory},
		{"a server without history does not end", machine, other(6*gb, 0, 2*time.Minute), known(1, 4*gb), 0, sched.LowMemory},
		{"a task that runs much longer than usual does not end", machine, other(6*gb, time.Minute, 4*time.Minute), known(1, 4*gb), 0, sched.LowMemory},
		{"the wait ends after 60 s", machine, build, known(1, 4*gb), time.Minute, sched.LowMemory},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.request.Since = now.Add(-tt.waited)
			d := sched.Decide(tt.machine, []sched.Claim{tt.other}, []sched.Request{tt.request}, sched.Policy{})
			if d[0].Reason.Kind != tt.want || d[0].Start == (tt.want == sched.WaitMemory) {
				t.Fatalf("start = %v, reason %+v", d[0].Start, d[0].Reason)
			}
		})
	}
}

func TestTheSecondOfTwoHeavyTasksInTwoDalesRunsWhenTheFirstEnds(t *testing.T) {
	heavy := known(1, 2*gb)
	heavy.Since = now
	decide := func(claims []sched.Claim) sched.Decision {
		return sched.Decide(machine(3*gb), claims, []sched.Request{heavy}, sched.Policy{})[0]
	}
	first := decide(nil)
	first.Claim.Elsewhere = true
	if second := decide([]sched.Claim{first.Claim}); !first.Start || second.Start {
		t.Fatalf("first %+v, second %+v", first, second)
	}
	if second := decide(nil); !second.Start || second.Reason.Kind != sched.NoReason {
		t.Fatalf("after the end of the first: %+v", second)
	}
}

func TestALightTaskWaitsForItsOwnDaleAndNotForAnother(t *testing.T) {
	pressed := machine(3 * gb)
	pressed.Pressure = true
	own, other := running(100*mb, 100*mb), running(gb, gb)
	for _, elsewhere := range []bool{true, false} {
		other.Elsewhere = elsewhere
		d := sched.Decide(pressed, []sched.Claim{own, other}, []sched.Request{known(1, mb)}, sched.Policy{})
		if d[0].Start != elsewhere {
			t.Fatalf("the heavy task is elsewhere = %v: got %+v", elsewhere, d[0])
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
