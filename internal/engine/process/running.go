package process

import (
	"cmp"
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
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
	name     string
	unit     UnitID
	keyboard bool
	cleanup  bool
	tree     *tree
	wires    *wires
	terminal *terminalState
	paused   *atomic.Bool // of Programs

	mu          sync.Mutex
	ended       bool
	timedOut    bool
	interrupted bool
	stopping    bool
	stops       sync.WaitGroup // the stops that began before the end
	stuck       bool

	giveUp    sync.Once
	abandoned chan struct{} // closed if the system does not let dale kill the program
	done      chan struct{}
	exit      Exit
	usage     Usage
}

func start(g *guardian, o Options, c Command, unit UnitID, paused *atomic.Bool, forced <-chan struct{}) (*running, error) {
	keyboard := c.Keyboard && !c.Cleanup && c.Stdin == nil && isTerminal(o.Keyboard)
	w, err := connect(c, o.Keyboard, keyboard)
	if err != nil {
		return nil, err
	}
	var terminal *terminalState
	if keyboard || w.direct {
		paused.Store(false) // a pause before this program says nothing about who has the terminal now
		terminal = saveTerminal(o.Keyboard)
	}
	t, err := startTree(g, c, w.child, keyboard, forced)
	if err != nil {
		w.abort()
		return nil, err
	}
	w.started()
	r := &running{
		name: cmp.Or(c.Name, filepath.Base(c.Path)), unit: unit, keyboard: keyboard, cleanup: c.Cleanup, tree: t, wires: w, terminal: terminal, paused: paused,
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
	r.terminal.restore(r.tree, r.paused.Load())

	r.mu.Lock()
	timedOut, interrupted, stuck := r.timedOut, r.interrupted, r.stuck
	r.mu.Unlock()
	r.exit = Exit{Code: end.code, Signal: end.signal, TimedOut: timedOut, Interrupted: r.keyboard && end.ctrlC}
	if timedOut {
		r.exit.Code = timeoutCode
	}
	r.exit.Err = r.wires.finish(r.exit.Code == 0 && !interrupted)
	r.exit.Cut = interrupted || stuck || endedEarly(end.code) || r.wires.isCut
	if stuck {
		r.exit.Err = r.stuckError()
	}
	r.usage = r.tree.sample()
	r.usage.CPU = max(r.usage.CPU, end.cpu)
	if r.usage.Peak == 0 {
		r.usage.Peak = end.peak
	}
}

// endedEarly tells whether a signal or a crash ended the program. It also knows a program of a shell, because the shell
// gives its signal as 128 + N. No system has a signal above 64, and 255 is a common code of programs such as ssh.
//
// A crash on Windows gives an NTSTATUS from 0xC0000000 on, and an exception of C++ or of .NET one from 0xE0000000 on:
// https://learn.microsoft.com/openspecs/windows_protocols/ms-erref/87fba13e-bf06-450e-83b1-9241dc81e781
// From 0xF0000000 on are the small negative numbers, such as -1, which many programs give for a common failure.
func endedEarly(code int) bool {
	status := uint32(code) // an int of 32 bits has it as a negative number
	return code > 128 && code <= 128+64 || status >= 0xC0000000 && status < 0xF0000000
}

func (r *running) Sample() Usage { return r.tree.sample() }

func (r *running) Wait() (Exit, Usage) {
	<-r.done
	return r.exit, r.usage
}

func (r *running) Stop(grace time.Duration) {
	if grace > 0 && !r.interrupt(true) {
		return
	}
	_ = r.stop(syscall.SIGTERM, grace)
}

// stopLater does not wait. Wait gives the error of a program that cannot be stopped.
func (r *running) stopLater(sig syscall.Signal, grace time.Duration) {
	go func() { _ = r.stop(sig, grace) }()
}

func (r *running) stop(sig syscall.Signal, grace time.Duration) error {
	if r.beginStop(false) {
		defer r.stops.Done()
	}
	return r.askAndKill(sig, grace)
}

func (r *running) runOut(grace time.Duration) {
	if !r.beginStop(true) {
		return
	}
	defer r.stops.Done()
	_ = r.askAndKill(syscall.SIGTERM, grace)
}

// beginStop says if the program still runs. Wait then also waits for this stop. A timeout that ends while something else
// stops the program is not the reason of its end.
func (r *running) beginStop(timedOut bool) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended || timedOut && r.stopping {
		return false
	}
	r.interrupted = true
	r.stopping = true
	r.timedOut = r.timedOut || timedOut
	r.stops.Add(1)
	return true
}

func (r *running) askAndKill(sig syscall.Signal, grace time.Duration) error {
	if grace > 0 && r.tree.alive() && r.tree.ask(sig) {
		r.waitGone(grace)
	}
	if r.tree.kill() {
		return nil
	}
	r.mu.Lock()
	r.stuck = true
	r.mu.Unlock()
	r.giveUp.Do(func() { close(r.abandoned) })
	return r.stuckError()
}

func (r *running) isStuck() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.stuck
}

func (r *running) stuckError() error { return fmt.Errorf("%w %s", ErrCannotStop, r.name) }

// end stops what the program left behind too. If it cannot, the group stays with the guardian, or in its job on
// Windows, and the end of dale tries once more. A program that already could not be stopped had its grace.
func (r *running) end(grace time.Duration) error {
	if r.isStuck() {
		grace = 0
	}
	err := r.stop(syscall.SIGTERM, grace)
	<-r.done
	if err == nil {
		r.tree.forget()
	}
	return err
}

// waitGone asks once more after a part of the time, if only what the program left behind is alive. A shell
// makes its background programs ignore SIGINT.
func (r *running) waitGone(grace time.Duration) {
	begin := time.Now()
	asked := false
	for pause := 5 * time.Millisecond; r.tree.alive(); pause = min(2*pause, 100*time.Millisecond) {
		passed := time.Since(begin)
		if passed >= grace {
			return
		}
		r.tree.askMissed()
		if !asked && passed >= grace/5 && r.tree.hasEnded() {
			asked = r.tree.ask(syscall.SIGTERM)
		}
		time.Sleep(min(pause, grace-passed))
	}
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
