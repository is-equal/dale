package run

import (
	"errors"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/is-equal/dale/internal/engine/process"
	"github.com/is-equal/dale/internal/engine/schedule"
)

const (
	decideEvery = 500 * time.Millisecond
	// cpuEvery is the shortest time between two samples of the CPU, because the systems count it in steps of up to 16 ms.
	cpuEvery = 100 * time.Millisecond
)

// Ledger is where the dales of one user see the claims of the others.
type Ledger interface {
	Update(func([]schedule.Claim) []schedule.Claim) error
}

// Gate makes a task wait until the computer has room for it.
type Gate struct {
	Machine schedule.Machine
	Ledger  Ledger // nil: only the tasks of this dale count
	Policy  schedule.Policy
	Now     func() time.Time
	// Blind runs once if the computer cannot be measured.
	Blind func()
	// Alone runs once if the ledger does not work. Until it works again, only the tasks of this dale count.
	Alone func(error)

	mu      sync.Mutex
	queue   []*waiter
	running map[schedule.RequestID]*holder
	shared  []schedule.Claim // what the ledger has of this dale
	stop    chan struct{}
	look    *time.Ticker // for the next decision without a change
	cpu     cpuSample
	gone    time.Duration // the CPU time of the tasks that ended
	others  float64       // the cores that programs outside of this dale used until the last sample
	held    int           // the tasks that Hold waits for
	warned  bool          // of low memory: one warning for each call is enough
	alone   bool          // Alone ran
}

type waiter struct {
	request schedule.Request
	usage   func() process.Usage
	why     chan schedule.Reason // the newest reason of the wait
	started chan schedule.Reason
}

// cpuSample is the CPU time of all programs, and of the tasks of this dale, until one moment.
type cpuSample struct {
	at       time.Time
	all, own time.Duration
}

type holder struct {
	claim schedule.Claim
	usage func() process.Usage
	at    time.Time
	cpu   time.Duration
}

// Hold starts no task until Release was called n times.
func (g *Gate) Hold(n int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.held += n
}

func (g *Gate) Release() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.held--
	if g.held == 0 {
		g.decide()
	}
}

// Enter waits for room. It gives the reason of a start without enough memory, and false if stop
// closed first. tell gets the newest reason of the wait. It runs here and not in decide, because it writes
// to the screen, and a blocked screen must not hold a lock. arrived runs when the task is in the queue.
func (g *Gate) Enter(r schedule.Request, usage func() process.Usage, tell func(schedule.Reason), arrived func(), stop <-chan struct{}) (schedule.Reason, bool) {
	w := &waiter{request: r, usage: usage, why: make(chan schedule.Reason, 1), started: make(chan schedule.Reason, 1)}
	g.mu.Lock()
	g.queue = append(g.queue, w)
	g.decide()
	if g.stop == nil {
		g.stop, g.look = make(chan struct{}), time.NewTicker(decideEvery)
		go g.repeat(g.stop)
	}
	if len(g.queue) > 0 {
		g.look.Reset(cpuEvery) // the CPU of this decision can be old, or a guess
	}
	g.mu.Unlock()
	arrived()
	for {
		select {
		case why := <-w.why:
			tell(why)
		case low := <-w.started:
			return low, true
		case <-stop:
			g.giveUp(w)
			return schedule.Reason{}, false
		}
	}
}

func (g *Gate) giveUp(w *waiter) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.queue = slices.DeleteFunc(g.queue, func(other *waiter) bool { return other == w })
	select {
	case <-w.started:
		g.remove(w.request.ID)
	default:
	}
}

func (g *Gate) Leave(id schedule.RequestID) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.remove(id)
}

func (g *Gate) remove(id schedule.RequestID) {
	if h := g.running[id]; h != nil {
		g.gone += h.usage().CPU
	}
	delete(g.running, id)
	g.decide()
}

// Close stops the measuring.
func (g *Gate) Close() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.stop != nil {
		close(g.stop)
	}
}

func (g *Gate) repeat(stop <-chan struct{}) {
	defer g.look.Stop()
	for {
		select {
		case <-stop:
			return
		case <-g.look.C:
			g.mu.Lock()
			g.look.Reset(decideEvery)
			if !isClosed(stop) { // the ledger can be closed after Close
				g.decide()
			}
			g.mu.Unlock()
		}
	}
}

// decide starts the tasks that fit. The caller holds the lock.
func (g *Gate) decide() {
	if g.running == nil {
		g.running = map[schedule.RequestID]*holder{}
	}
	now := g.read()
	g.measure(&now)
	asks := len(g.queue) > 0 && g.held == 0
	if !asks && !schedule.Moved(now, g.shared, g.claims()) {
		return // nothing to read or to say, so the disk and the other dales have no work
	}
	var share []schedule.Claim
	start := func(claims []schedule.Claim) []schedule.Claim {
		claims = slices.DeleteFunc(claims, func(c schedule.Claim) bool { return !c.Elsewhere })
		if asks {
			g.start(now, append(claims, g.claims()...))
		}
		share = g.shared
		if mine := g.claims(); schedule.Moved(now, share, mine) {
			share = mine
		}
		return share
	}
	if g.Ledger != nil {
		err := g.Ledger.Update(start)
		if err == nil {
			g.shared = share
			return
		}
		if errors.Is(err, schedule.ErrStopped) {
			return
		}
		if !g.alone {
			g.alone = true
			g.Alone(err)
		}
	}
	start(nil)
}

// claims gives the ones of this dale, in the order of the ID.
func (g *Gate) claims() []schedule.Claim {
	var all []schedule.Claim
	for _, id := range slices.Sorted(maps.Keys(g.running)) {
		all = append(all, g.running[id].claim)
	}
	return all
}

func (g *Gate) read() schedule.Snapshot {
	now, err := g.Machine.Read()
	if err != nil && !g.Policy.Off {
		g.Policy.Off = true
		g.Blind()
	}
	if now.Now.IsZero() {
		now.Now = g.Now()
	}
	if now.CPUAt.IsZero() {
		now.CPUAt = now.Now
	}
	return now
}

// measure takes the use of the tasks, and gives now the CPU that all programs use. The CPU of the other programs is what
// all used since the last sample without what the tasks of this dale used, also the ones that ended. Between two samples
// it keeps its value, because the tasks of a group ask some microseconds apart, and that time has no step of a counter.
func (g *Gate) measure(now *schedule.Snapshot) {
	isFirst, isDue := g.cpu.at.IsZero(), now.CPUAt.Sub(g.cpu.at) >= cpuEvery
	own, tasks := g.gone, 0.0
	for _, h := range g.running {
		if isDue || h.isDue(now.Now) {
			usage := h.usage()
			own += usage.CPU
			h.measure(now.Now, usage)
		}
		tasks += h.claim.CPUNow
	}
	if isDue {
		others := (now.CPUTime - g.cpu.all) - (own - g.cpu.own)
		g.others = max(0, float64(others)/float64(now.CPUAt.Sub(g.cpu.at)))
		g.cpu = cpuSample{at: now.CPUAt, all: now.CPUTime, own: own}
	}
	if isFirst {
		g.others = now.Demand
	}
	now.BusyCPU = tasks + min(g.others, now.Cores)
}

func (g *Gate) start(now schedule.Snapshot, claims []schedule.Claim) {
	requests := make([]schedule.Request, len(g.queue))
	for i, w := range g.queue {
		requests[i] = w.request
	}
	for _, d := range schedule.Decide(now, claims, requests, g.Policy) {
		i := slices.IndexFunc(g.queue, func(w *waiter) bool { return w.request.ID == d.Request })
		w := g.queue[i]
		if !d.Start {
			select { // the task did not read the last reason yet
			case <-w.why:
			default:
			}
			w.why <- d.Reason
			continue
		}
		g.running[d.Request] = &holder{claim: d.Claim, usage: w.usage, at: now.Now}
		g.queue = slices.Delete(g.queue, i, i+1)
		if g.warned {
			d.Reason = schedule.Reason{}
		}
		g.warned = g.warned || d.Reason.Kind == schedule.LowMemory
		w.started <- d.Reason
	}
}

// isDue is true earlier for the first measure, because until then the memory that the task took counts twice: it is not
// free anymore, and it is still missing from the forecast.
func (h *holder) isDue(now time.Time) bool {
	if h.claim.MemoryNow == 0 {
		return now.Sub(h.at) >= cpuEvery/2
	}
	return now.Sub(h.at) >= decideEvery/2
}

func (h *holder) measure(now time.Time, usage process.Usage) {
	if !h.isDue(now) {
		return
	}
	passed := now.Sub(h.at)
	memory := int64(usage.Memory)
	h.claim.Growth = 0
	if h.claim.MemoryNow > 0 {
		grown := float64(memory-h.claim.MemoryNow) / float64(h.claim.MemoryNow)
		h.claim.Growth = max(0, grown/passed.Seconds())
	}
	h.claim.MemoryNow = memory
	h.claim.CPUNow = max(0, float64(usage.CPU-h.cpu)/float64(passed))
	h.at, h.cpu = now, usage.CPU
}
