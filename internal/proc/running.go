package proc

import (
	"sync"
	"time"
)

// ending is what the system says about the first program of a tree when it ends.
type ending struct {
	code, signal int
	ctrlC        bool
	cpu          time.Duration
	peak         uint64
}

type running struct {
	unit     UnitID
	keyboard bool
	cleanup  bool
	tree     *tree
	wires    *wires
	terminal *terminalState

	mu          sync.Mutex
	ended       bool
	timedOut    bool
	interrupted bool
	stopping    bool
	stops       sync.WaitGroup // the stops that began before the end
	survivors   []Survivor

	giveUp    sync.Once
	abandoned chan struct{} // closed if the system does not let dale kill the program
	done      chan struct{}
	exit      Exit
	usage     Usage
}

func start(h *host, o Options, c Command, unit UnitID) (*running, error) {
	keyboard := c.Keyboard && !c.Cleanup && c.Stdin == nil && isTerminal(o.Keyboard)
	w, err := connect(c, o.Keyboard, keyboard)
	if err != nil {
		return nil, err
	}
	var terminal *terminalState
	if keyboard || w.direct {
		terminal = saveTerminal(o.Keyboard)
	}
	t, err := h.start(c, w.child, keyboard)
	if err != nil {
		w.abort()
		return nil, err
	}
	w.started()
	r := &running{
		unit: unit, keyboard: keyboard, cleanup: c.Cleanup, tree: t, wires: w, terminal: terminal,
		abandoned: make(chan struct{}), done: make(chan struct{}),
	}
	go r.supervise(c.Timeout, o.Grace)
	return r, nil
}

func (r *running) supervise(timeout, grace time.Duration) {
	defer close(r.done)
	if timeout > 0 {
		timer := time.AfterFunc(timeout, func() { r.runOut(grace) })
		defer timer.Stop()
	}
	ended := make(chan ending, 1)
	go func() { ended <- r.tree.wait() }()
	var end ending
	select {
	case end = <-ended:
	case <-r.abandoned:
		end = ending{code: 1}
	}

	r.mu.Lock()
	r.ended = true
	r.mu.Unlock()
	r.stops.Wait()
	r.terminal.restore()

	r.mu.Lock()
	timedOut, interrupted, survivors := r.timedOut, r.interrupted, r.survivors
	r.mu.Unlock()
	r.exit = Exit{Code: end.code, Signal: end.signal, TimedOut: timedOut, Interrupted: r.keyboard && end.ctrlC}
	if timedOut {
		r.exit.Code = timeoutCode
	}
	r.exit.Err = r.wires.finish(r.exit.Code == 0 && !interrupted)
	if len(survivors) > 0 {
		r.exit.Err = survivorsError(survivors)
	}
	r.usage = r.tree.sample()
	r.usage.CPU = max(r.usage.CPU, end.cpu)
	if r.usage.Peak == 0 {
		r.usage.Peak = end.peak
	}
}

func (r *running) Sample() Usage { return r.tree.sample() }

func (r *running) Wait() (Exit, Usage) {
	<-r.done
	return r.exit, r.usage
}

func (r *running) Stop(grace time.Duration) {
	if r.beginStop(false) {
		defer r.stops.Done()
	}
	r.askAndKill(grace)
}

func (r *running) runOut(grace time.Duration) {
	if !r.beginStop(true) {
		return
	}
	defer r.stops.Done()
	r.askAndKill(grace)
}

// beginStop says if the program still runs. Wait then also waits for this stop.
func (r *running) beginStop(timedOut bool) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended {
		return false
	}
	r.interrupted = true
	r.stopping = true
	r.timedOut = r.timedOut || timedOut
	r.stops.Add(1)
	return true
}

func (r *running) askAndKill(grace time.Duration) {
	if grace > 0 && r.tree.ask() {
		r.waitGone(grace)
	}
	r.kill()
}

// end stops what the program left behind. A daemon and a background job of a shell ignore SIGINT,
// so here dale asks with the signal that they obey.
func (r *running) end(grace time.Duration) []Survivor {
	if !r.hasEnded() {
		r.Stop(grace)
	} else if grace > 0 && r.tree.askToEnd() {
		r.waitGone(grace)
	}
	left := r.kill()
	<-r.done
	r.tree.forget()
	return left
}

func (r *running) kill() []Survivor {
	left := r.tree.kill()
	if len(left) == 0 {
		return nil
	}
	r.mu.Lock()
	r.survivors = left
	r.mu.Unlock()
	r.giveUp.Do(func() { close(r.abandoned) })
	return left
}

// waitGone also asks in the second way after a part of the time, if the program ended and what it
// left behind did not.
func (r *running) waitGone(grace time.Duration) {
	begin := time.Now()
	asked := false
	for pause := 5 * time.Millisecond; r.tree.alive(); pause = min(2*pause, 100*time.Millisecond) {
		passed := time.Since(begin)
		if passed >= grace {
			return
		}
		if !asked && passed >= grace/5 && r.hasEnded() {
			asked = r.tree.askToEnd()
		}
		time.Sleep(min(pause, grace-passed))
	}
}

func (r *running) hasEnded() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.ended
}

// interrupt marks a program that still runs, and says if the caller has to stop it.
func (r *running) interrupt(stop bool) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended {
		return false
	}
	r.interrupted = true
	if !stop || r.stopping {
		return false
	}
	r.stopping = true
	return true
}
