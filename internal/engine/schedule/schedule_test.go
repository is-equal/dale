package schedule_test

import (
	"slices"
	"testing"
	"time"

	"github.com/is-equal/dale/internal/engine/schedule"
)

const (
	mb = int64(1 << 20)
	gb = int64(1 << 30)
)

var now = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

// machine has a margin of 512 MB.
func machine(free int64) schedule.Snapshot {
	return schedule.Snapshot{Now: now, Total: 4 * gb, Free: free, Cores: 8}
}

func known(id int, memory int64) schedule.Request {
	return schedule.Request{ID: schedule.RequestID(id), Task: "t", Memory: memory, CPU: 1, Known: true, Order: id}
}

func unknown(id int) schedule.Request {
	return schedule.Request{ID: schedule.RequestID(id), Task: "t", Order: id}
}

func queueOf(n int, request func(int) schedule.Request) []schedule.Request {
	var q []schedule.Request
	for i := 1; i <= n; i++ {
		q = append(q, request(i))
	}
	return q
}

func running(memory, used int64) schedule.Claim {
	return schedule.Claim{Task: "build", Memory: memory, MemoryNow: used, CPU: 1, Known: true, Started: now.Add(-time.Minute)}
}

func started(d []schedule.Decision) []schedule.RequestID {
	var ids []schedule.RequestID
	for _, one := range d {
		if one.Start {
			ids = append(ids, one.Request)
		}
	}
	return ids
}

func TestTasksStartOnlyWhileTheForecastsFit(t *testing.T) {
	// The experiment of the research: eight tasks of 350 MB under a ceiling of 1500 MB.
	big := func(id int) schedule.Request { return known(id, 385*mb) }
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
			got := started(schedule.Decide(machine(tt.free), nil, queueOf(8, big), schedule.Policy{}))
			if len(got) != tt.want {
				t.Fatalf("started %v, want %d tasks", got, tt.want)
			}
		})
	}
}

func TestASmallContainerAlsoRunsTasksTogether(t *testing.T) {
	container := schedule.Snapshot{Now: now, Total: 256 * mb, Free: 230 * mb, Cores: 8}
	got := started(schedule.Decide(container, nil, queueOf(8, func(id int) schedule.Request { return known(id, 30*mb) }), schedule.Policy{}))
	if len(got) != 5 {
		t.Fatalf("started %v, want the 5 tasks that leave 64 MB free", got)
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
			d := schedule.Decide(machine(2*gb), []schedule.Claim{running(gb, tt.used)}, []schedule.Request{known(1, gb)}, schedule.Policy{})
			if d[0].Start != tt.start {
				t.Fatalf("start = %v, reason %+v", d[0].Start, d[0].Reason)
			}
		})
	}
}

func TestEachWaitSaysItsReason(t *testing.T) {
	cpuFull := running(mb, mb)
	cpuFull.CPUNow = 7
	young := schedule.Claim{Task: "a", Memory: gb, Started: now.Add(-time.Second)}
	growing := schedule.Claim{Task: "b", Memory: gb, MemoryNow: 2 * gb, Started: now.Add(-time.Minute), Growth: 0.2}
	settled := schedule.Claim{Task: "c", Memory: mb, Started: now.Add(-time.Minute)}
	pressed := machine(3 * gb)
	pressed.Pressure = true
	busyOutside := machine(3 * gb)
	busyOutside.BusyCPU = 7.5
	heavy := known(1, gb)
	heavy.CPU = 4
	plenty := schedule.Snapshot{Now: now, Total: 16 * gb, Free: 8 * gb, Cores: 8}

	tests := []struct {
		name    string
		machine schedule.Snapshot
		claims  []schedule.Claim
		request schedule.Request
		want    schedule.Kind
	}{
		{"the system reports memory pressure", pressed, []schedule.Claim{running(gb, gb)}, known(1, gb), schedule.WaitPressure},
		{"the free memory is too small", machine(gb), []schedule.Claim{running(gb, gb)}, known(1, gb), schedule.WaitMemory},
		{"the cores are taken", machine(3 * gb), []schedule.Claim{cpuFull}, heavy, schedule.WaitCPU},
		{"a program outside dale takes the cores", busyOutside, []schedule.Claim{running(mb, mb)}, heavy, schedule.WaitCPU},
		{"a small task does not wait for CPU", machine(3 * gb), []schedule.Claim{cpuFull, cpuFull}, known(1, mb), schedule.NoReason},
		{"two unknown tasks, one of them young", machine(3 * gb), []schedule.Claim{young, settled}, unknown(1), schedule.WaitFirstRun},
		{"two unknown tasks, one of them grows", machine(3 * gb), []schedule.Claim{growing, settled}, unknown(1), schedule.WaitFirstRun},
		{"two unknown tasks, one of them young, with plenty of memory", plenty, []schedule.Claim{young, settled}, unknown(1), schedule.NoReason},
		{"two unknown tasks that stopped growing", machine(3 * gb), []schedule.Claim{settled, settled}, unknown(1), schedule.NoReason},
		{"a known task does not wait for unknown ones", machine(3 * gb), []schedule.Claim{young, young}, known(1, mb), schedule.NoReason},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := schedule.Decide(tt.machine, tt.claims, []schedule.Request{tt.request}, schedule.Policy{})
			why := d[0].Reason
			if why.Kind != tt.want || d[0].Start != (tt.want == schedule.NoReason) {
				t.Fatalf("start = %v, reason %+v", d[0].Start, why)
			}
			if why.Kind == schedule.WaitCPU && why.CPU+why.Busy <= why.Cores {
				t.Fatalf("the numbers say that it fits: %+v", why)
			}
		})
	}
}

func TestTasksWithoutHistoryStartTogetherOnlyWithPlentyOfMemory(t *testing.T) {
	young := func(id int) schedule.Claim {
		return schedule.Claim{ID: schedule.RequestID(id), Task: "t", Memory: gb, CPU: 1, Started: now, Elsewhere: true}
	}
	otherDale := []schedule.Claim{young(1), young(2), young(3), young(4)}
	tests := []struct {
		name    string
		machine schedule.Snapshot
		claims  []schedule.Claim
		want    int
	}{
		{"plenty of memory", schedule.Snapshot{Now: now, Total: 32 * gb, Free: 20 * gb, Cores: 16}, nil, 8},
		{"plenty of memory, but only 4 cores", schedule.Snapshot{Now: now, Total: 32 * gb, Free: 20 * gb, Cores: 4}, nil, 4},
		{"half of the memory is free", schedule.Snapshot{Now: now, Total: 16 * gb, Free: 8 * gb, Cores: 16}, nil, 5},
		{"another dale just started tasks that do not use memory yet", schedule.Snapshot{Now: now, Total: 16 * gb, Free: 8 * gb, Cores: 16}, otherDale, 1},
		{"little memory", schedule.Snapshot{Now: now, Total: 16 * gb, Free: 4 * gb, Cores: 16}, nil, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := started(schedule.Decide(tt.machine, tt.claims, queueOf(8, unknown), schedule.Policy{}))
			if len(got) != tt.want {
				t.Fatalf("started %v, want %d tasks", got, tt.want)
			}
		})
	}
}

func TestATaskWithoutHistoryCountsAFifthOfTheFreeMemoryAndOneCore(t *testing.T) {
	d := schedule.Decide(machine(3*gb), nil, []schedule.Request{unknown(1)}, schedule.Policy{})
	if d[0].Claim.Memory != 3*gb/5 || d[0].Claim.CPU != 1 {
		t.Fatalf("first forecast %+v, want a fifth of the free memory and 1 core", d[0].Claim)
	}
}

func TestAStartWarnsOnlyWhenTheTaskNeedsMoreThanWhatIsFree(t *testing.T) {
	pressed := schedule.Snapshot{Now: now, Total: 16 * gb, Free: 2400 * mb, Cores: 8, Pressure: true}
	container := schedule.Snapshot{Now: now, Total: 512 * mb, Free: 400 * mb, Cores: 2}
	ranOnce := func(memory int64) schedule.Request {
		r := known(1, memory)
		r.Known = false
		return r
	}

	tests := []struct {
		name    string
		machine schedule.Snapshot
		request schedule.Request
		waited  time.Duration
		warns   bool
	}{
		{"a tiny task that ran once, under pressure", pressed, ranOnce(3 * mb), 0, false},
		{"a tiny task that ran once and waited", pressed, ranOnce(3 * mb), time.Minute, false},
		{"a tiny known task, under pressure", pressed, known(1, 3*mb), 0, false},
		{"a task without history, under pressure", pressed, unknown(1), 0, false},
		{"a medium task, under pressure", pressed, known(1, gb), 0, false},
		{"a medium task that waited", pressed, known(1, gb), time.Minute, false},
		{"a task that takes most of the free memory", pressed, known(1, 2*gb), 0, false},
		{"a task larger than the free memory", machine(4 * gb), known(1, 9*gb), 0, true},
		{"a small task in a container", container, ranOnce(30 * mb), 0, false},
		{"a task without history in a container", container, unknown(1), 0, false},
		{"a large task in a container", container, known(1, 450*mb), 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.request.Since = now.Add(-tt.waited)
			d := schedule.Decide(tt.machine, nil, []schedule.Request{tt.request}, schedule.Policy{})
			if warned := d[0].Reason.Kind == schedule.LowMemory; !d[0].Start || warned != tt.warns {
				t.Fatalf("start = %v, reason %+v", d[0].Start, d[0].Reason)
			}
		})
	}
}

func TestSpawnIsNotATaskThatEnds(t *testing.T) {
	server := running(3*gb, 3*gb)
	server.Spawn = true
	d := schedule.Decide(machine(100*mb), []schedule.Claim{server}, []schedule.Request{known(1, gb)}, schedule.Policy{})
	if !d[0].Start {
		t.Fatalf("the task waits for a program that does not end: %+v", d[0].Reason)
	}
}

func TestANestedDaleStartsItsFirstTaskInTheRoomThatTheOuterTaskHolds(t *testing.T) {
	outer := running(gb, 0)
	outer.Elsewhere = true
	for _, nested := range []bool{true, false} {
		d := schedule.Decide(machine(gb), []schedule.Claim{outer}, []schedule.Request{known(1, 2*gb)}, schedule.Policy{Nested: nested})
		if warned := d[0].Reason.Kind == schedule.LowMemory; !d[0].Start || warned == nested {
			t.Fatalf("nested = %v: got %+v", nested, d[0])
		}
	}
}

func TestTheFirstTaskOfADaleBesideAnotherDale(t *testing.T) {
	// 16 GB, so the margin is 1.6 GB, and 1.9 GB free, as on a Mac with a browser.
	machine := schedule.Snapshot{Now: now, Total: 16 * gb, Free: 1900 * mb, Cores: 8}
	short := machine
	short.Free = gb
	pressed := machine
	pressed.Free, pressed.Pressure = 8*gb, true
	other := func(memory int64, usual, age time.Duration) schedule.Claim {
		return schedule.Claim{Task: "other", Memory: memory, MemoryNow: memory, CPU: 8, CPUNow: 8, Known: true,
			Usual: usual, Started: now.Add(-age), Elsewhere: true}
	}
	build := other(6*gb, 5*time.Minute, 2*time.Minute)
	spawn := build
	spawn.Spawn = true
	young := build
	young.MemoryNow = 0

	tests := []struct {
		name    string
		machine schedule.Snapshot
		other   schedule.Claim
		request schedule.Request
		waited  time.Duration
		want    schedule.Kind
	}{
		{"a light task does not wait for a heavy one", short, build, known(1, 10*mb), 0, schedule.NoReason},
		{"an unknown task does not wait while the machine has memory", machine, build, unknown(1), 0, schedule.NoReason},
		{"an unknown task waits when memory is really short", short, build, unknown(1), 0, schedule.WaitMemory},
		{"a heavy task waits for a heavy one", machine, build, known(1, 4*gb), 0, schedule.WaitMemory},
		{"it waits for the end of the pressure, although the numbers fit", pressed, build, known(1, 4*gb), 0, schedule.WaitPressure},
		{"it waits also before the other took its memory", schedule.Snapshot{Now: now, Total: 16 * gb, Free: 8 * gb, Cores: 8}, young, known(1, 4*gb), 0, schedule.WaitMemory},
		{"the end of a light one gives no room", machine, other(10*mb, time.Hour, time.Minute), known(1, 4*gb), 0, schedule.LowMemory},
		{"a spawn does not end", machine, spawn, known(1, 4*gb), 0, schedule.LowMemory},
		{"a server without history does not end", machine, other(6*gb, 0, 2*time.Minute), known(1, 4*gb), 0, schedule.LowMemory},
		{"a task that runs much longer than usual does not end", machine, other(6*gb, time.Minute, 4*time.Minute), known(1, 4*gb), 0, schedule.LowMemory},
		{"the wait ends after 60 s", machine, build, known(1, 4*gb), time.Minute, schedule.LowMemory},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.request.Since = now.Add(-tt.waited)
			d := schedule.Decide(tt.machine, []schedule.Claim{tt.other}, []schedule.Request{tt.request}, schedule.Policy{})
			why := d[0].Reason
			if why.Kind != tt.want || d[0].Start != (tt.want == schedule.NoReason || tt.want == schedule.LowMemory) {
				t.Fatalf("start = %v, reason %+v", d[0].Start, why)
			}
			if why.Kind == schedule.WaitMemory && why.Needed+why.Missing+why.Kept <= why.Free {
				t.Fatalf("the numbers say that it fits: %+v", why)
			}
		})
	}
}

func TestTheSecondOfTwoHeavyTasksInTwoDalesRunsWhenTheFirstEnds(t *testing.T) {
	heavy := known(1, 2*gb)
	heavy.Since = now
	decide := func(claims []schedule.Claim) schedule.Decision {
		return schedule.Decide(machine(3*gb), claims, []schedule.Request{heavy}, schedule.Policy{})[0]
	}
	first := decide(nil)
	first.Claim.Elsewhere = true
	if second := decide([]schedule.Claim{first.Claim}); !first.Start || second.Start {
		t.Fatalf("first %+v, second %+v", first, second)
	}
	if second := decide(nil); !second.Start || second.Reason.Kind != schedule.NoReason {
		t.Fatalf("after the end of the first: %+v", second)
	}
}

func TestSmallTasksDoNotWaitForMemoryUntilTogetherTheyPass5Percent(t *testing.T) {
	pressed := machine(3 * gb)
	pressed.Pressure = true
	container := schedule.Snapshot{Now: now, Total: 512 * mb, Free: 120 * mb, Cores: 2}
	tests := []struct {
		name    string
		machine schedule.Snapshot
		small   int64
		want    int
	}{
		{"the system reports memory pressure", pressed, 60 * mb, 3},
		{"nothing more fits", machine(100 * mb), 60 * mb, 3},
		{"a container of 512 MB", container, 10 * mb, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			queue := queueOf(8, func(id int) schedule.Request { return known(id, tt.small) })
			large := known(9, 250*mb)
			large.CPU, large.Rest = 2, time.Hour
			got := started(schedule.Decide(tt.machine, []schedule.Claim{running(210*mb, 210*mb)}, append(queue, large), schedule.Policy{}))
			if len(got) != tt.want || slices.Contains(got, large.ID) {
				t.Fatalf("started %v, want %d small tasks", got, tt.want)
			}
		})
	}
}

func TestOneLargeTaskStartsBesideSmallOnesBecauseTheirEndGivesNoRoom(t *testing.T) {
	pressed := machine(gb)
	pressed.Pressure = true
	guess := running(100*mb, 100*mb)
	guess.Known = false
	tests := []struct {
		name    string
		machine schedule.Snapshot
		running schedule.Claim
		want    int
	}{
		{"a small task runs", machine(gb), running(100*mb, 50*mb), 1},
		{"a small task runs, under pressure", pressed, running(100*mb, 50*mb), 1},
		{"a task runs that dale does not know", machine(gb), guess, 0},
		{"a large task runs", machine(gb), running(gb, gb), 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			large := queueOf(3, func(id int) schedule.Request { return known(id, 700*mb) })
			got := started(schedule.Decide(tt.machine, []schedule.Claim{tt.running}, large, schedule.Policy{}))
			if len(got) != tt.want {
				t.Fatalf("started %v, want %d", got, tt.want)
			}
		})
	}
}

func TestTheLongestPathGoesFirstAndThenTheOrderOfTheFile(t *testing.T) {
	long := known(3, mb)
	long.Rest = time.Minute
	q := []schedule.Request{known(2, mb), known(1, mb), long}
	got := started(schedule.Decide(machine(3*gb), nil, q, schedule.Policy{}))
	if want := []schedule.RequestID{3, 1, 2}; !slices.Equal(got, want) {
		t.Fatalf("order %v, want %v", got, want)
	}
}

func TestATaskThatWaitsOneMinuteIsPassedOnlyBySmallTasks(t *testing.T) {
	old := known(1, 2*gb)
	old.Since = now.Add(-time.Minute)
	long := known(2, gb)
	long.Rest = time.Hour
	d := schedule.Decide(machine(2*gb), []schedule.Claim{running(gb, gb)}, []schedule.Request{long, old, known(3, mb)}, schedule.Policy{})
	if got := started(d); !slices.Equal(got, []schedule.RequestID{3}) {
		t.Fatalf("started %v, want only the small task", got)
	}
	if d[1].Reason.Kind != schedule.WaitTurn {
		t.Fatalf("got %+v, want a wait for its turn", d[1].Reason)
	}
}

func TestWithResourcesOffOneTaskRunsForEachCore(t *testing.T) {
	m := machine(0)
	m.Cores, m.Pressure = 3, true
	got := started(schedule.Decide(m, nil, queueOf(5, func(id int) schedule.Request { return known(id, 9*gb) }), schedule.Policy{Off: true}))
	if len(got) != 3 {
		t.Fatalf("started %v, want 3", got)
	}
}

// docs/architecture.md, section 4.4: less than this does not change the decision of another dale.
func TestAnotherDaleHearsOnlyOfAChangeThatMatters(t *testing.T) {
	old := schedule.Claim{ID: 1, MemoryNow: 300 * mb, CPUNow: 2, Growth: 1}
	for name, c := range map[string]struct {
		change func(*schedule.Claim)
		moved  bool
	}{
		"nothing":                       {func(*schedule.Claim) {}, false},
		"less than 1/16 of the margin":  {func(c *schedule.Claim) { c.MemoryNow += 31 * mb }, false},
		"1/16 of the margin":            {func(c *schedule.Claim) { c.MemoryNow -= 32 * mb }, true},
		"less than 1/16 of the 8 cores": {func(c *schedule.Claim) { c.CPUNow += 0.4 }, false},
		"1/16 of the 8 cores":           {func(c *schedule.Claim) { c.CPUNow -= 0.5 }, true},
		"it stops growing":              {func(c *schedule.Claim) { c.Growth = 0 }, true},
		"it grows less":                 {func(c *schedule.Claim) { c.Growth = 0.5 }, false},
		"another task":                  {func(c *schedule.Claim) { c.ID = 2 }, true},
	} {
		changed := old
		c.change(&changed)
		if got := schedule.Moved(machine(gb), []schedule.Claim{old}, []schedule.Claim{changed}); got != c.moved {
			t.Errorf("%s: Moved is %v", name, got)
		}
	}
}
