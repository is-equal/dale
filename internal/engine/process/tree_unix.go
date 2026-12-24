//go:build unix

package process

import (
	"errors"
	"os"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

type process struct {
	pid, ppid int
	id        identity
	zombie    bool
}

// identity is a pid and the time of its start, because the system gives the pid of a dead process
// again.
type identity string

// tree is a program and the others of its group. A program with the keyboard shares the group of
// dale, because the terminal then gives the Ctrl-C to both.
type tree struct {
	guardian *guardian   // nil in the guardian itself
	number   int         // for the guardian
	process  *os.Process // nil in the guardian itself
	group    int
	shared   bool
	dale     identity          // only for a shared group
	others   map[identity]bool // dale, and who was in the shared group before

	mu    sync.Mutex
	ended bool
	empty bool
	usage Usage
}

func startTree(g *guardian, c Command, files [3]*os.File, keyboard bool) (*tree, error) {
	t := &tree{guardian: g, number: g.next(), shared: keyboard}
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

// ownSession takes the terminal away. A program that asks for a password then fails at once. With
// only a group of its own, the system would stop it, and dale would wait for ever.
func ownSession() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true} }

func (t *tree) startAlone(c Command, files [3]*os.File) error {
	self, same := ownProgram()
	if !same {
		return t.startDirect(c, files)
	}
	p, err := startCopy(self, t.guardian, t.number, c, files)
	if err != nil {
		return err
	}
	t.process, t.group = p, p.Pid
	return nil
}

// startDirect is for a dale without its file, for example after an upgrade. The guardian knows the
// program only after it runs, but a deploy that stops in the middle is worse.
func (t *tree) startDirect(c Command, files [3]*os.File) error {
	p, err := os.StartProcess(c.Path, append([]string{c.Path}, c.Args...), &os.ProcAttr{
		Dir: c.Dir, Env: c.Env, Files: files[:], Sys: ownSession(),
	})
	if err != nil {
		return err
	}
	t.process, t.group = p, p.Pid
	t.guardian.began(t)
	return nil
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
	table, err := processesOf(t.group)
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
	if len(t.members()) == 0 {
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

func (t *tree) alive() bool { return !t.hasEnded() || len(t.members()) > 0 }

// members does not count a zombie, because in a container nobody clears the orphans.
func (t *tree) members() []int {
	if t.isEmpty() {
		return nil
	}
	table, err := processesOf(t.group)
	if err != nil {
		return nil
	}
	group := make(map[int]process, len(table))
	for _, p := range table {
		group[p.pid] = p
	}
	var pids []int
	for _, p := range table {
		if !p.zombie && (!t.shared || t.has(p, group)) {
			pids = append(pids, p.pid)
		}
	}
	return pids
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
	t.signal(sig)
	// A stopped program gets the signal only after it goes on.
	t.signal(unix.SIGCONT)
	return true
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
	for _, pid := range t.members() {
		if pid != leader {
			_ = unix.Kill(pid, sig)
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
	var memory uint64
	var cpu time.Duration
	for _, pid := range t.members() {
		used, spent := usageOf(pid)
		memory += used
		cpu += spent
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.usage = Usage{Memory: memory, Peak: max(t.usage.Peak, memory), CPU: max(t.usage.CPU, cpu)}
	return t.usage
}
