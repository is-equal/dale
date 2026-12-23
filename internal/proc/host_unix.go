//go:build unix

package proc

import (
	"os"
	"sync"
	"syscall"
	"time"
)

// pollTime is how often dale looks at the process table while a program runs.
const pollTime = 500 * time.Millisecond

type leaderProcess = *os.Process

// host starts the programs and watches them.
type host struct {
	watcher  *watcher
	guardian *guardian
	forks    *forkWatch
	number   int
	stop     chan struct{}
	stopped  sync.WaitGroup
}

func openHost(o Options) (*host, error) {
	if err := adoptOrphans(); err != nil {
		return nil, err
	}
	self, err := identify(os.Getpid())
	if err != nil {
		return nil, err
	}
	w := newWatcher(self, newRun(), takeBrand())
	forks, err := watchForks(w)
	if err != nil {
		return nil, err
	}
	guardian, err := startGuardian(o.Guardian, w)
	if err != nil {
		forks.close()
		return nil, err
	}
	h := &host{watcher: w, guardian: guardian, forks: forks, stop: make(chan struct{})}
	w.joined = guardian.member
	w.onAdd = forks.add
	h.stopped.Go(h.poll)
	return h, nil
}

func (h *host) poll() {
	ticker := time.NewTicker(pollTime)
	defer ticker.Stop()
	for {
		select {
		case <-h.stop:
			return
		case <-ticker.C:
		}
		for _, t := range h.watcher.trees() {
			t.sample()
		}
	}
}

func (w *watcher) trees() []*tree {
	w.mu.Lock()
	defer w.mu.Unlock()
	trees := make([]*tree, 0, len(w.numbers))
	for _, t := range w.numbers {
		trees = append(trees, t)
	}
	return trees
}

// start keeps the lock from the fork until the program is known, so that no search sees a process
// that it cannot place.
func (h *host) start(c Command, files [3]*os.File, keyboard bool) (*tree, error) {
	w := h.watcher
	w.mu.Lock()
	defer w.mu.Unlock()
	h.number++
	w.brand.putOn(h.number)
	p, err := os.StartProcess(c.Path, append([]string{c.Path}, c.Args...), &os.ProcAttr{
		Dir: c.Dir, Env: withMark(c.Env, w.run, h.number), Files: files[:],
		// Without a terminal, a program that asks for a password fails at once. With only a group of
		// its own, the system would stop it, and dale would wait for ever.
		Sys: &syscall.SysProcAttr{Setsid: !keyboard},
	})
	if err != nil {
		return nil, err
	}
	leader, err := identify(p.Pid)
	if err != nil {
		_ = p.Kill()
		_, _ = p.Wait()
		return nil, err
	}
	t := newTree(w)
	t.number, t.leader, t.process = h.number, leader, p
	w.numbers[t.number] = t
	if !keyboard {
		w.sessions[p.Pid] = t
		h.guardian.session(p.Pid)
	}
	w.join(leader, t)
	return t, nil
}

func (t *tree) wait() ending {
	state, err := t.process.Wait()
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

// close kills the orphans and sends the guardian away.
func (h *host) close() []Survivor {
	close(h.stop)
	h.stopped.Wait()
	left := h.watcher.strays.kill()
	h.forks.close()
	h.guardian.dismiss()
	return left
}
