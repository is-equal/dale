//go:build unix

package proc

import (
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// process is one line of the process table. The system gives a pid again to a new program, but never
// an id.
type process struct {
	pid, ppid    int
	id, parentID uint64
	// The version is new after each exec. Only macOS has it, and 0 is none.
	version, parentVersion uint64
	zombie                 bool
	name                   string
}

// send checks the id first, because another program can have the pid now.
func (p process) send(sig syscall.Signal) error {
	now, err := identify(p.pid)
	if err != nil {
		return err
	}
	if now.id != p.id {
		return unix.ESRCH
	}
	return unix.Kill(p.pid, sig)
}

// markTries is more than one because the environment is empty for a moment while a program starts.
const markTries = 3

// watcher knows which processes belong to which tree. A process joins the tree of its parent, of its
// session or of its mark, and it stays there when it leaves the parent and the session.
type watcher struct {
	self     process // dale
	run      string
	brand    brand
	joined   func(process)
	onAdd    func(pid int)
	reading  sync.Mutex // one search at a time, so that an old table never replaces a new one
	mu       sync.Mutex
	members  map[uint64]*tree
	versions map[uint64]*tree
	sessions map[int]*tree
	numbers  map[int]*tree
	ignored  map[uint64]bool
	tries    map[uint64]int
	strays   *tree // orphans of which nobody knows the tree
}

func newWatcher(self process, run string, b brand) *watcher {
	w := &watcher{
		self: self, run: run, brand: b, joined: func(process) {}, onAdd: func(int) {},
		members: map[uint64]*tree{}, versions: map[uint64]*tree{}, sessions: map[int]*tree{}, numbers: map[int]*tree{},
		ignored: map[uint64]bool{self.id: true}, tries: map[uint64]int{},
	}
	w.strays = newTree(w)
	return w
}

// refresh reads the process table. The table comes before the lock, so a program that starts at the
// same time is known when the search begins.
func (w *watcher) refresh() error {
	w.reading.Lock()
	defer w.reading.Unlock()
	table, err := processes()
	if err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, p := range table {
		if t := w.members[p.id]; t != nil {
			w.update(p, t)
		}
	}
	w.search(table)
	w.forgetTries(table)

	living := map[*tree][]process{}
	for _, p := range table {
		t := w.members[p.id]
		if t == nil {
			continue
		}
		if !p.zombie {
			living[t] = append(living[t], p)
			continue
		}
		if p.ppid == w.self.pid && p.id != t.leader.id {
			// An orphan that dale adopted. Only dale can clear it.
			_, _ = unix.Wait4(p.pid, nil, unix.WNOHANG, nil)
		}
	}
	for _, t := range w.numbers {
		t.living = living[t]
	}
	w.strays.living = living[w.strays]
	return nil
}

func (w *watcher) search(table []process) {
	var unknown []process
	for _, p := range table {
		if w.members[p.id] == nil && !w.ignored[p.id] && !startedBefore(p.id, w.self.id) {
			unknown = append(unknown, p)
		}
	}
	unknown = w.joinParents(unknown)
	unknown = w.joinWhere(unknown, w.treeOf)
	unknown = w.joinParents(unknown)
	if adopts {
		w.joinWhere(unknown, func(p process) *tree {
			if p.ppid != w.self.pid {
				return nil
			}
			return w.strays
		})
	}
}

// joinParents repeats because a child can come before its parent in the table.
func (w *watcher) joinParents(unknown []process) []process {
	for {
		rest := w.joinWhere(unknown, w.treeOfParent)
		if len(rest) == len(unknown) {
			return rest
		}
		unknown = rest
	}
}

func (w *watcher) joinWhere(unknown []process, treeOf func(process) *tree) []process {
	var rest []process
	for _, p := range unknown {
		t := treeOf(p)
		if t == nil {
			rest = append(rest, p)
			continue
		}
		w.join(p, t)
	}
	return rest
}

func (w *watcher) join(p process, t *tree) {
	w.members[p.id] = t
	t.living = append(t.living, p)
	w.record(p, t)
	w.onAdd(p.pid)
}

// update notes the new version of a member that called exec.
func (w *watcher) update(p process, t *tree) {
	if p.version != 0 && w.versions[p.version] == nil {
		w.record(p, t)
	}
}

func (w *watcher) record(p process, t *tree) {
	if p.version != 0 {
		w.versions[p.version] = t
	}
	w.joined(p)
}

func (w *watcher) treeOfParent(p process) *tree {
	if t := w.members[p.parentID]; t != nil {
		return t
	}
	return w.versions[p.parentVersion]
}

func (w *watcher) treeOf(p process) *tree {
	if sid, err := unix.Getsid(p.pid); err == nil && w.sessions[sid] != nil {
		return w.sessions[sid]
	}
	if w.tries[p.id] >= markTries {
		return nil
	}
	w.tries[p.id]++
	number, ok := numberIn(markOf(p.pid), w.run)
	if !ok {
		number, ok = w.brand.numberOn(p.pid)
	}
	if !ok {
		return nil
	}
	if t := w.numbers[number]; t != nil {
		return t
	}
	return w.strays
}

func (w *watcher) forgetTries(table []process) {
	seen := make(map[uint64]bool, len(table))
	for _, p := range table {
		seen[p.id] = true
	}
	for id := range w.tries {
		if !seen[id] {
			delete(w.tries, id)
		}
	}
}

// livingOf believes that nothing is alive only after two searches, because Linux gives the table one
// line at a time, and a program can move to a line that was already read.
func (w *watcher) livingOf(t *tree) []process {
	if living := w.livingOnce(t); len(living) > 0 {
		return living
	}
	return w.livingOnce(t)
}

func (w *watcher) livingOnce(t *tree) []process {
	// Without the table, the last one still says what to kill.
	_ = w.refresh()
	w.mu.Lock()
	defer w.mu.Unlock()
	return t.living
}

// tree is a program and all that it started.
type tree struct {
	watcher *watcher
	number  int
	leader  process
	session bool
	process leaderProcess

	// The lock of the watcher protects these.
	living   []process
	cpu      map[uint64]time.Duration
	usage    Usage
	measured time.Time
}

func newTree(w *watcher) *tree { return &tree{watcher: w, cpu: map[uint64]time.Duration{}} }

func (t *tree) alive() bool { return len(t.watcher.livingOf(t)) > 0 }

// ask signals each program and not the group, because a program with the keyboard is in the group of
// dale, and a daemon is in a group of its own.
func (t *tree) ask() bool { return t.signal(unix.SIGINT) }

func (t *tree) askToEnd() bool { return t.signal(unix.SIGTERM) }

func (t *tree) signal(sig syscall.Signal) bool {
	for _, p := range t.watcher.livingOf(t) {
		_ = p.send(sig)
		// A stopped program gets the signal only after it goes on.
		_ = p.send(unix.SIGCONT)
	}
	return true
}

const (
	killPause = 2 * time.Millisecond
	killLimit = 2 * time.Second
)

// kill repeats until nothing is alive, because a program can start another one before it dies.
func (t *tree) kill() []Survivor {
	for begin := time.Now(); ; time.Sleep(killPause) {
		living := t.watcher.livingOf(t)
		refused := 0
		for _, p := range living {
			if p.send(unix.SIGKILL) == unix.EPERM {
				refused++
			}
		}
		if len(living) > refused && time.Since(begin) < killLimit {
			continue
		}
		var left []Survivor
		for _, p := range living {
			left = append(left, Survivor{PID: p.pid, Name: p.name})
		}
		return left
	}
}

const sampleAge = 100 * time.Millisecond

func (t *tree) sample() Usage {
	w := t.watcher
	w.mu.Lock()
	usage, fresh := t.usage, time.Since(t.measured) < sampleAge
	w.mu.Unlock()
	if fresh {
		return usage
	}
	living := w.livingOf(t)
	var memory uint64
	cpu := make(map[uint64]time.Duration, len(living))
	for _, p := range living {
		used, spent := usageOf(p.pid)
		memory += used
		cpu[p.id] = spent
	}

	w.mu.Lock()
	defer w.mu.Unlock()
	for id, spent := range cpu {
		spent = max(spent, t.cpu[id])
		t.usage.CPU += spent - t.cpu[id]
		t.cpu[id] = spent
	}
	t.usage.Memory = memory
	t.usage.Peak = max(t.usage.Peak, memory)
	t.measured = time.Now()
	return t.usage
}

// forget is for a tree that is gone. Its pid can then become the session of another program.
func (t *tree) forget() {
	w := t.watcher
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.sessions, t.leader.pid)
	delete(w.numbers, t.number)
	t.living = nil
	for id, owner := range w.members {
		if owner == t {
			delete(w.members, id)
		}
	}
	for version, owner := range w.versions {
		if owner == t {
			delete(w.versions, version)
		}
	}
}
