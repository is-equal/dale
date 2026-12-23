// Package sched decides which tasks start now. The decision is a calculation from numbers:
// the caller reads the machine and keeps the claims.
package sched

import (
	"cmp"
	"slices"
	"time"
)

const (
	mib = 1 << 20
	gib = 1 << 30

	starvedAfter = time.Minute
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
	BusyCPU  float64 // of all programs; 0 at the first read
	Pressure bool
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
	Growth    float64 // share that MemoryNow grew in the last second
	Elsewhere bool    `json:"-"` // of another dale
}

// Request is a task that waits only for memory and CPU.
type Request struct {
	ID     RequestID
	Task   string
	Memory int64 // 0 without history
	CPU    float64
	Known  bool
	Spawn  bool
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
	LowMemory // it starts, but there is no room for it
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
	Missing int64 // what the running tasks did not take yet
	Margin  int64
	CPU     float64
	Busy    float64
	Cores   float64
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
		if d.Start && starved != "" && !small(r, m) && !p.Off {
			d.Start, d.Reason = false, Reason{Kind: WaitTurn, Holder: Holder{Task: starved}}
		}
		if d.Start {
			load.add(d.Claim, m.Now)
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
	return Claim{ID: r.ID, Task: r.Task, Memory: r.Memory, CPU: r.CPU, Known: r.Known, Spawn: r.Spawn, Started: now}
}

func small(r Request, m Snapshot) bool {
	return r.Known && r.Memory <= m.Total/20 && r.CPU <= 1
}

// load is the sum of the claims.
type load struct {
	missing   int64
	busy      float64
	ending    int // tasks that end, in all dales
	own       int // tasks that end, in this dale
	unknown   int
	unsettled bool
	topMemory Holder
	topCPU    Holder
}

func measure(m Snapshot, claims []Claim) load {
	var l load
	var usedCPU float64
	for _, c := range claims {
		usedCPU += c.CPUNow
		l.add(c, m.Now)
	}
	l.busy += max(0, m.BusyCPU-usedCPU)
	return l
}

func (l *load) add(c Claim, now time.Time) {
	l.missing += max(0, c.Memory-c.MemoryNow)
	l.busy += max(c.CPU, c.CPUNow)
	if !c.Spawn {
		l.ending++
		if !c.Elsewhere {
			l.own++
		}
	}
	if !c.Known {
		l.unknown++
		l.unsettled = l.unsettled || now.Sub(c.Started) < settledAge || c.Growth >= settledGrowth
	}
	holder := Holder{Task: c.Task, Memory: c.MemoryNow, CPU: c.CPUNow, Elsewhere: c.Elsewhere}
	if holder.Memory > l.topMemory.Memory {
		l.topMemory = holder
	}
	if holder.CPU > l.topCPU.CPU {
		l.topCPU = holder
	}
}

func (l *load) judge(m Snapshot, r Request, p Policy) (bool, Reason) {
	why := Reason{
		Needed: r.Memory, Free: m.Free, Missing: l.missing, Margin: min(max(m.Total/10, 512*mib), 4*gib),
		CPU: r.CPU, Busy: l.busy, Cores: m.Cores,
	}
	wait := func(k Kind, h Holder) (bool, Reason) {
		why.Kind, why.Holder = k, h
		return false, why
	}
	if p.Off {
		if l.own < max(1, int(m.Cores)) {
			return true, Reason{}
		}
		return wait(WaitCPU, Holder{})
	}
	noRoom := m.Free-l.missing-r.Memory < why.Margin
	if p.Nested && l.own == 0 {
		return true, Reason{}
	}
	if l.ending == 0 {
		if noRoom {
			why.Kind = LowMemory
			return true, why
		}
		return true, Reason{}
	}
	if m.Pressure {
		return wait(WaitPressure, l.topMemory)
	}
	if noRoom {
		return wait(WaitMemory, l.topMemory)
	}
	if !small(r, m) && l.busy+cpuShare*r.CPU > m.Cores {
		return wait(WaitCPU, l.topCPU)
	}
	if !r.Known && l.unknown >= 2 && l.unsettled {
		return wait(WaitFirstRun, Holder{})
	}
	return true, Reason{}
}
