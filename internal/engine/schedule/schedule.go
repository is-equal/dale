// Package schedule decides which tasks start now, and keeps on disk what dale runs share: the history of
// the tasks, the claims of the running tasks and the named locks. The decision is a calculation from numbers:
// the caller gives the machine and the claims. Deleting the folder on disk is safe.
package schedule

import (
	"cmp"
	"math"
	"slices"
	"time"
)

const (
	mib = 1 << 20
	gib = 1 << 30

	starvedAfter = time.Minute
	// How long the first task of a dale waits for the memory of another dale.
	longestWait = time.Minute
	// A task that started under 2 s ago, or grew 5% in the last second, is not settled.
	settledAge    = 2 * time.Second
	settledGrowth = 0.05
	// Bazel counts the same share of the CPU of a new action.
	cpuShare = 0.6
)

type RequestID int

// Snapshot is the machine at one moment. Memory is in bytes and CPU is in cores.
type Snapshot struct {
	Now      time.Time
	Total    int64
	Free     int64
	Cores    float64
	Pressure bool    // programs already suffer from the lack of memory
	BusyCPU  float64 // of all programs. A Machine leaves it empty, because it needs the time between two reads

	// CPUTime is what all programs used until CPUAt. Only the difference of two reads has a meaning.
	CPUTime time.Duration
	CPUAt   time.Time // zero: Now
	// Demand is how many threads of other programs want a core, for the first decision, which has only one read. It is 0
	// if the system does not tell.
	Demand float64
}

// Claim is what a started task holds, in this dale or in another one of the same user.
type Claim struct {
	ID        RequestID
	Task      string
	Memory    int64 // forecast
	MemoryNow int64
	CPU       float64 // forecast
	CPUNow    float64
	Known     bool
	Spawn     bool // it does not end by itself
	Started   time.Time
	Usual     time.Duration // of its other runs; 0 without history
	Growth    float64       // share that MemoryNow grew in the last second
	Elsewhere bool          `json:"-"` // of another dale
}

// Request is a task that waits only for memory and CPU.
type Request struct {
	ID     RequestID
	Task   string
	Memory int64 // 0 without history
	CPU    float64
	Known  bool
	Spawn  bool
	Usual  time.Duration // of its other runs; 0 without history
	Rest   time.Duration // longest time from its start to the end of the plan; 0 without history
	Order  int           // place in the file
	Since  time.Time     // when it began to wait
}

type Policy struct {
	Off    bool // DALE_RESOURCES=off, or the machine cannot be read
	Nested bool // a task started this dale, and it already holds the memory and CPU
}

type Kind int

const (
	NoReason Kind = iota
	WaitPressure
	WaitMemory
	WaitCPU
	WaitFirstRun
	WaitTurn  // a task that waits for 1 minute goes first; Holder names it
	LowMemory // it starts, but it may not fit
)

type Holder struct {
	Task      string
	Memory    int64
	CPU       float64
	Elsewhere bool
}

type Reason struct {
	Kind    Kind
	Needed  int64
	Free    int64
	Missing int64   // what the running tasks did not take yet
	Kept    int64   // what dale leaves for the system
	CPU     float64 // the share of the forecast that counts
	Busy    float64
	Cores   float64 // 0 if only the number of tasks decides
	Holder  Holder
}

type Decision struct {
	Request RequestID
	Start   bool
	Reason  Reason
	Claim   Claim // to write in the ledger when Start is true
}

// Decide gives one decision for each request, in the order of priority. A started request
// counts for the ones after it.
func Decide(m Snapshot, claims []Claim, queue []Request, p Policy) []Decision {
	load := measure(m, claims)
	var decisions []Decision
	var starved string
	for _, r := range byPriority(queue, m.Now) {
		r = withDefaults(r, m)
		d := Decision{Request: r.ID, Claim: claimOf(r, m.Now)}
		d.Start, d.Reason = load.judge(m, r, p)
		if d.Start && starved != "" && !d.Claim.small(m) && !p.Off {
			d.Start, d.Reason = false, Reason{Kind: WaitTurn, Holder: Holder{Task: starved}}
		}
		if d.Start {
			load.add(d.Claim, m)
		} else if starved == "" && isStarved(r, m.Now) {
			starved = r.Task
		}
		decisions = append(decisions, d)
	}
	return decisions
}

func isStarved(r Request, now time.Time) bool {
	return !r.Since.IsZero() && now.Sub(r.Since) >= starvedAfter
}

func byPriority(queue []Request, now time.Time) []Request {
	sorted := slices.Clone(queue)
	slices.SortStableFunc(sorted, func(a, b Request) int {
		aStarved, bStarved := isStarved(a, now), isStarved(b, now)
		if aStarved != bStarved {
			if aStarved {
				return -1
			}
			return 1
		}
		if aStarved {
			return a.Since.Compare(b.Since)
		}
		return cmp.Or(cmp.Compare(b.Rest, a.Rest), cmp.Compare(a.Order, b.Order))
	})
	return sorted
}

func withDefaults(r Request, m Snapshot) Request {
	if !r.Known && r.Memory == 0 {
		// Buck2 starts an unknown action with the smaller of 1 GiB and a fifth of the limit.
		r.Memory = min(gib, m.Free/5)
		r.CPU = max(r.CPU, 1)
	}
	return r
}

func claimOf(r Request, now time.Time) Claim {
	return Claim{ID: r.ID, Task: r.Task, Memory: r.Memory, CPU: r.CPU, Known: r.Known, Spawn: r.Spawn, Usual: r.Usual, Started: now}
}

// Moved tells whether the claims of this dale changed enough since the old ones for a decision of another
// dale. Both lists are in the order of the ID. A sixteenth is far below the memory that dale keeps for the
// system, and below the error of a forecast.
func Moved(m Snapshot, old, now []Claim) bool {
	memory, cpu := float64(margin(m))/16, m.Cores/16
	return !slices.EqualFunc(old, now, func(a, b Claim) bool {
		return a.ID == b.ID && a.settled() == b.settled() &&
			(a.MemoryNow == 0) == (b.MemoryNow == 0) && // 0 is a task that nobody measured yet
			math.Abs(float64(a.MemoryNow-b.MemoryNow)) < memory && math.Abs(a.CPUNow-b.CPUNow) < cpu
	})
}

// settled tells that the memory of a task does not grow. For a known task, the growth does not count.
func (c Claim) settled() bool { return c.Known || c.Growth < settledGrowth }

// small tells that a task is light in memory and in CPU.
func (c Claim) small(m Snapshot) bool { return c.light(m) && c.CPU <= 1 }

func (c Claim) light(m Snapshot) bool { return c.Known && c.holds() <= lightShare(m) }

func lightShare(m Snapshot) int64 { return m.Total / 20 }

// lasts tells that a task does not end soon, as a server. A server that the person stops leaves no
// history, so without history 1 minute is enough.
func (c Claim) lasts(now time.Time) bool {
	return c.Spawn || now.Sub(c.Started) > max(time.Minute, 3*c.Usual)
}

// load is the sum of the claims.
type load struct {
	missing   int64
	busy      float64
	own       int   // tasks that end, in this dale
	ownMemory int64 // all tasks of this dale
	ownLight  int64 // the light tasks of this dale
	awaited   Claim // the largest of another dale that ends soon
	unknown   int
	doubt     int64 // what one unknown task that is not settled can still take beyond its forecast
	topMemory Holder
	topCPU    Holder
}

func measure(m Snapshot, claims []Claim) load {
	var l load
	var usedCPU float64
	for _, c := range claims {
		usedCPU += c.CPUNow
		l.add(c, m)
	}
	l.busy += max(0, m.BusyCPU-usedCPU)
	return l
}

// holds is the memory that comes free when the task ends, with the part that it did not take yet.
func (c Claim) holds() int64 { return max(c.Memory, c.MemoryNow) }

func (c Claim) holder() Holder {
	return Holder{Task: c.Task, Memory: c.MemoryNow, CPU: c.CPUNow, Elsewhere: c.Elsewhere}
}

func (l *load) add(c Claim, m Snapshot) {
	l.missing += max(0, c.Memory-c.MemoryNow)
	l.busy += max(c.CPU, c.CPUNow)
	if c.Elsewhere {
		if !c.lasts(m.Now) && c.holds() > l.awaited.holds() {
			l.awaited = c
		}
	} else {
		if !c.Spawn {
			l.own++
		}
		l.ownMemory += c.holds()
		if c.light(m) {
			l.ownLight += c.holds()
		}
	}
	if !c.Known {
		l.unknown++
		if m.Now.Sub(c.Started) < settledAge || !c.settled() {
			l.doubt = max(l.doubt, c.holds())
		}
	}
	holder := c.holder()
	if holder.Memory > l.topMemory.Memory {
		l.topMemory = holder
	}
	if holder.CPU > l.topCPU.CPU {
		l.topCPU = holder
	}
}

func (l *load) judge(m Snapshot, r Request, p Policy) (bool, Reason) {
	why := Reason{
		Needed: r.Memory, Free: m.Free, Missing: l.missing, Kept: margin(m),
		CPU: cpuShare * r.CPU, Busy: l.busy, Cores: m.Cores,
	}
	wait := func(k Kind, h Holder) (bool, Reason) {
		why.Kind, why.Holder = k, h
		return false, why
	}
	if p.Off {
		if l.own < max(1, int(m.Cores)) {
			return true, Reason{}
		}
		return false, Reason{Kind: WaitCPU}
	}
	kind, holder := l.memory(m, r, p)
	if kind == WaitMemory || kind == WaitPressure {
		return wait(kind, holder)
	}
	if l.own > 0 && !claimOf(r, m.Now).small(m) && why.CPU+why.Busy > m.Cores {
		return wait(WaitCPU, l.topCPU)
	}
	if l.own > 0 && !r.Known && l.unknown >= 2 && l.room(m, r)-l.doubt < margin(m) {
		return wait(WaitFirstRun, Holder{})
	}
	if kind == LowMemory {
		why.Kind = kind
		return true, why
	}
	return true, Reason{}
}

// margin is what stays free for the system. It is at most a quarter of the memory, because with 512 MB kept, no
// two tasks run together in a container of 256 MB.
func margin(m Snapshot) int64 { return min(max(m.Total/10, 512*mib), 4*gib, m.Total/4) }

// room is the memory that stays free after this task and the running ones take their forecasts.
func (l *load) room(m Snapshot, r Request) int64 { return m.Free - l.missing - r.Memory }

// memory lets at most one large task start without room, beside light ones that together hold 5% of the
// memory. This is almost the same as one task after the other, so a longer wait protects nothing.
func (l *load) memory(m Snapshot, r Request, p Policy) (Kind, Holder) {
	if r.Known && l.ownLight+r.Memory <= lightShare(m) {
		return NoReason, Holder{}
	}
	room := l.room(m, r)
	noRoom := room < margin(m)
	// The use of an unknown task is a guess, so it does not count as light.
	onlyLight := l.unknown == 0 && l.ownMemory <= lightShare(m)
	if l.own > 0 && !onlyLight {
		if m.Pressure {
			return WaitPressure, l.topMemory
		}
		if noRoom {
			return WaitMemory, l.topMemory
		}
		return NoReason, Holder{}
	}
	// The forecast of an unknown task is a guess, so only the state of the machine counts.
	short := m.Pressure || noRoom
	if !r.Known {
		short = m.Pressure || m.Free < margin(m)
	}
	if p.Nested || !short {
		return NoReason, Holder{}
	}
	helps := l.awaited.holds() > lightShare(m) && room+l.awaited.holds() >= margin(m)
	if helps && m.Now.Sub(r.Since) < longestWait {
		kind := WaitMemory
		if !noRoom {
			kind = WaitPressure
		}
		if l.awaited.MemoryNow == 0 { // not measured yet
			return kind, Holder{}
		}
		return kind, l.awaited.holder()
	}
	if r.Memory > m.Free {
		return LowMemory, Holder{}
	}
	return NoReason, Holder{}
}
