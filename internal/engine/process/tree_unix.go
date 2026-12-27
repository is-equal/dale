//go:build unix

package process

import (
	"errors"
	"os"
	"slices"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

type process struct {
	pid, ppid int
	id        identity
	zombie    bool
	started   time.Time // only on macOS, for askMissed
}

// listing gives the programs of a group. An error means that dale does not know them, and never that there is none.
type listing func(group int) ([]process, error)

// identity is a pid and the time of its start, because the system gives the pid of a dead process
// again.
type identity string

// tree is a program and the others of its group. A program with the keyboard shares the group of
// dale, because the terminal then gives the Ctrl-C to both.
type tree struct {
	guardian *guardian   // nil in the guardian itself
	number   int         // for the guardian
	process  *os.Process // nil in the guardian itself
	list     listing
	group    int
	shared   bool
	dale     identity          // only for a shared group
	others   map[identity]bool // dale, and who was in the shared group before

	mu    sync.Mutex
	ended bool
	empty bool
	usage Usage
	asked request
}

// request is the last signal of ask.
type request struct {
	signal syscall.Signal
	at     time.Time
	got    map[identity]bool
}

func startTree(g *guardian, c Command, files [3]*os.File, keyboard bool) (*tree, error) {
	t := &tree{guardian: g, number: g.next(), list: g.list, shared: keyboard}
	start := t.startAlone
	if keyboard {
		start = t.startShared
	}
	if err := start(c, files); err != nil {
		g.ended(t.number)
		return nil, err
	}
	return t, nil
}

func (t *tree) startShared(c Command, files [3]*os.File) error {
	if err := t.share(); err != nil {
		return err
	}
	t.guardian.began(t)
	p, err := os.StartProcess(c.Path, append([]string{c.Path}, c.Args...), &os.ProcAttr{
		Dir: c.Dir, Env: c.Env, Files: files[:], Sys: &syscall.SysProcAttr{},
	})
	t.process = p
	return err
}

func (t *tree) share() error {
	t.group = unix.Getpgrp()
	table, err := t.list(t.group)
	for begin := time.Now(); err != nil && time.Since(begin) < killLimit; time.Sleep(killPause) {
		table, err = t.list(t.group)
	}
	if err != nil {
		return err
	}
	t.others = map[identity]bool{}
	for _, p := range table {
		t.others[p.id] = true
		if p.pid == os.Getpid() {
			t.dale = p.id
		}
	}
	if t.dale == "" {
		return errors.New("dale does not find itself in its group")
	}
	return nil
}

func (t *tree) wait() ending {
	state, err := t.process.Wait()
	t.mu.Lock()
	t.ended = true
	t.mu.Unlock()
	if members, listed := t.members(); listed == nil && len(members) == 0 {
		t.forget()
	}
	if err != nil {
		return ending{code: 1}
	}
	end := ending{code: state.ExitCode(), cpu: state.UserTime() + state.SystemTime()}
	if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		end.signal = int(status.Signal())
		end.code = 128 + end.signal
		end.ctrlC = status.Signal() == syscall.SIGINT
	}
	if spent, ok := state.SysUsage().(*syscall.Rusage); ok {
		end.peak = uint64(spent.Maxrss) * maxrssUnit
	}
	return end
}

// isEmpty remembers the end of the group, because the system can then give its number to another one.
func (t *tree) isEmpty() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ended && !t.shared && !t.empty && unix.Kill(-t.group, 0) == unix.ESRCH {
		t.leave()
	}
	return t.empty
}

// leave takes the group from the list of the guardian. The caller holds the lock.
func (t *tree) leave() {
	if !t.empty && t.guardian != nil {
		t.guardian.ended(t.number)
	}
	t.empty = true
}

func (t *tree) forget() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.leave()
}

func (t *tree) hasEnded() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.ended
}

// alive is also true if dale does not know, because a program that it takes for dead stays alive.
func (t *tree) alive() bool {
	if !t.hasEnded() {
		return true
	}
	members, err := t.members()
	return err != nil || len(members) > 0
}

// members does not count a zombie, because in a container nobody clears the orphans.
func (t *tree) members() ([]process, error) { return t.membersOf(t.list) }

func (t *tree) membersOf(list listing) ([]process, error) {
	if t.isEmpty() {
		return nil, nil
	}
	table, err := list(t.group)
	if err != nil {
		return nil, err
	}
	group := make(map[int]process, len(table))
	for _, p := range table {
		group[p.pid] = p
	}
	var members []process
	for _, p := range table {
		if !p.zombie && (!t.shared || t.has(p, group)) {
			members = append(members, p)
		}
	}
	return members, nil
}

// leftTerminalTo tells whether a group that has the terminal is what this program left there: its own group, or one where
// nobody lives. It is false if dale does not know.
func (t *tree) leftTerminalTo(group int) bool {
	if group == t.process.Pid {
		return true
	}
	table, err := t.list(group)
	return err == nil && !slices.ContainsFunc(table, func(p process) bool { return !p.zombie })
}

// has tells whether a member of the shared group comes from this program, and not for example from
// the other side of "dale test | tee log". A program in the background has no parent in the group
// after its script ended. The guardian can come before the system gives the program of a dead dale
// another parent, and there dale is still the parent.
func (t *tree) has(p process, group map[int]process) bool {
	for range group {
		if t.process != nil && p.pid == t.process.Pid {
			return true
		}
		if t.others[p.id] {
			return false
		}
		parent, ok := group[p.ppid]
		if !ok || p.ppid == 1 {
			return true
		}
		if t.process == nil && parent.id == t.dale {
			return true
		}
		p = parent
	}
	return false
}

func (t *tree) ask(sig syscall.Signal) bool {
	got := map[identity]bool{}
	members, err := t.members()
	for _, p := range members {
		got[p.id] = true
	}
	t.signal(sig)
	asked := request{signal: sig, at: time.Now(), got: got}
	if err != nil {
		// askMissed then does nothing, because a program would get the signal twice.
		asked = request{}
	}
	t.mu.Lock()
	t.asked = asked
	t.mu.Unlock()
	// A stopped program gets the signal only after it goes on.
	t.signal(unix.SIGCONT)
	return true
}

// askMissed gives the signal of ask to a program that was being born at that moment. On macOS the signal to a
// group misses it, and the list of the group too. A program that started after the signal does not get it,
// because it can be the cleaning of another one. Linux starts the birth again after the signal.
func (t *tree) askMissed() {
	members, _ := t.members() // waitGone asks again soon
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, p := range members {
		if t.asked.got[p.id] || p.started.IsZero() || p.started.After(t.asked.at) {
			continue
		}
		t.asked.got[p.id] = true
		_ = unix.Kill(p.pid, t.asked.signal)
	}
}

func (t *tree) signal(sig syscall.Signal) {
	if !t.shared {
		if !t.isEmpty() {
			_ = unix.Kill(-t.group, sig)
		}
		return
	}
	leader := 0
	if t.process != nil {
		// An interactive shell leaves the group, and it still has to end.
		leader = t.process.Pid
		_ = t.process.Signal(sig)
	}
	// The group has programs of others too, so without a list only the leader gets the signal.
	members, _ := t.members()
	for _, p := range members {
		if p.pid != leader {
			_ = unix.Kill(p.pid, sig)
		}
	}
}

const (
	killPause = 2 * time.Millisecond
	killLimit = 2 * time.Second
)

// kill fails if a program is still alive after some time, for example one of root.
func (t *tree) kill() bool {
	for begin := time.Now(); t.alive(); time.Sleep(killPause) {
		if time.Since(begin) > killLimit {
			return false
		}
		t.signal(unix.SIGKILL)
	}
	return true
}

func (t *tree) sample() Usage {
	members, err := t.membersOf(glanceOf)
	var memory uint64
	var cpu time.Duration
	for _, p := range members {
		used, spent := usageOf(p.pid)
		memory += used
		cpu += spent
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if err != nil {
		return t.usage
	}
	t.usage = Usage{Memory: memory, Peak: max(t.usage.Peak, memory), CPU: max(t.usage.CPU, cpu)}
	return t.usage
}
