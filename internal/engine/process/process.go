// Package process is the only place that starts and stops programs. When dale ends, no program that it
// started is still alive, and none of its group (macOS, Linux) or its job (Windows).
package process

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

// UnitID is the task that a program belongs to.
type UnitID int

type Command struct {
	Path     string   // found before, never looked up here
	Name     string   // for an error, as the messages of dale write it. The end of Path can be a part of a secret
	Args     []string // without the name of the program
	Dir      string
	Env      []string  // the whole environment, already built
	Stdin    io.Reader // nil: the keyboard if Keyboard, else empty
	Stdout   *Sink     // the same Sink in both outputs gives the program one pipe
	Stderr   *Sink
	Keyboard bool          // ignored if dale has no terminal
	Cleanup  bool          // a step of "on exit": it also starts after an interrupt, and it has no keyboard
	Timeout  time.Duration // 0: none
}

type Launcher interface {
	Start(Command, UnitID) (Running, error)
	// End stops what the programs of a task left behind. It fails with ErrCannotStop if one cannot be stopped.
	End(unit UnitID, grace time.Duration) error
	// Forced is closed when three quick Ctrl-C kill everything. After it, nothing starts.
	Forced() <-chan struct{}
}

type Running interface {
	Sample() Usage
	Wait() (Exit, Usage)
	// Stop asks the program and its group to stop, waits, then kills them. With a grace, it does nothing if something
	// else already stops them, because a second signal can cut their cleaning.
	Stop(grace time.Duration)
}

// Exit is how a program ended. Signal is 0 if no signal ended it.
type Exit struct {
	Code, Signal int
	TimedOut     bool
	Interrupted  bool // the Ctrl-C of the terminal ended a program with the keyboard
	// Cut tells whether the program could not write its output to the end, or dale did not read it to the end. The last
	// line can then stop anywhere, also inside a secret.
	Cut bool
	// Err says that the file of ReplaceFile was not saved, or it is ErrCannotStop. Read it before the code, which can
	// be 0, because the first program can end well while another one of its group stays alive.
	Err error
}

// Usage covers the program and all that it started.
type Usage struct {
	Memory uint64        // now
	Peak   uint64        // the highest sum that was seen
	CPU    time.Duration // since the start
}

const (
	timeoutCode  = 124
	defaultGrace = 5 * time.Second
	pressWindow  = 2 * time.Second
	forcePresses = 3
)

var (
	ErrInterrupted = errors.New("interrupted")
	// ErrCannotStop comes with the name of the program after it.
	ErrCannotStop = errors.New("cannot stop")
)

// Cause gives why a Start failed, in the words of the system, such as "too many open files".
func Cause(err error) error {
	if reason, ok := errors.AsType[syscall.Errno](err); ok {
		return reason
	}
	return err
}

type Options struct {
	Keyboard *os.File         // nil: the standard input
	Grace    time.Duration    // for a timeout and an interrupt; 0: 5 s
	Now      func() time.Time // for the three quick presses; nil: the clock of the system
}

// Programs starts the programs of one dale and knows all of them.
type Programs struct {
	options Options
	force   sync.Once
	forced  chan struct{}
	starts  chan struct{} // a place for each start that can run now

	guardian func() (*guardian, error) // starts it at the first call

	// paused tells whether a Ctrl-Z stopped dale while the last program ran, and no fg came after it. Only then the shell
	// can have the terminal.
	paused atomic.Bool

	mu          sync.Mutex
	starting    sync.WaitGroup // to add only with the lock and before closed
	started     bool           // the guardian
	running     map[*running]bool
	interrupted bool
	asked       syscall.Signal // of the last interrupt
	closed      bool
	presses     int
	pressed     time.Time
}

var _ Launcher = (*Programs)(nil)

func New(o Options) *Programs {
	if o.Keyboard == nil {
		o.Keyboard = os.Stdin
	}
	if o.Grace == 0 {
		o.Grace = defaultGrace
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	forced := make(chan struct{})
	return &Programs{
		options: o, forced: forced, running: map[*running]bool{},
		// Each start needs a processor, so more at once only use more memory.
		starts:   make(chan struct{}, runtime.GOMAXPROCS(0)),
		guardian: sync.OnceValues(func() (*guardian, error) { return startGuardian(forced) }),
	}
}

func (p *Programs) Forced() <-chan struct{} { return p.forced }

// Prepare starts the guardian while dale does other work. Call it only if a program will start.
func (p *Programs) Prepare() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.started = true
	go func() { _, _ = p.guardian() }() // Start gives the same error
}

// Start does not hold the lock while the system starts the program, because Interrupt needs it.
func (p *Programs) Start(c Command, unit UnitID) (Running, error) {
	p.starts <- struct{}{}
	defer func() { <-p.starts }()
	if !p.beginStart(c.Cleanup) {
		return nil, ErrInterrupted
	}
	defer p.starting.Done()
	g, err := p.guardian()
	if err != nil {
		return nil, err
	}
	r, err := start(g, p.options, c, unit, &p.paused, p.forced)
	if err != nil {
		return nil, fmt.Errorf("cannot start %s: %w", c.Path, err)
	}
	p.know(r)
	return r, nil
}

func (p *Programs) beginStart(cleanup bool) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || p.interrupted && !cleanup {
		return false
	}
	p.started = true
	p.starting.Add(1)
	return true
}

// know puts a new program in the list. An interrupt that came during its start did not find it there,
// and the Ctrl-C of the terminal can come before the program exists, so it is stopped here.
func (p *Programs) know(r *running) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.running[r] = true
	if p.closed {
		go r.Stop(0)
		return
	}
	if p.interrupted && !r.cleanup && r.interrupt(true) {
		r.stopLater(p.asked, p.options.Grace)
	}
}

// Interrupt does what Ctrl-C asks for. A program with the keyboard already got the Ctrl-C from the
// terminal, and a REPL uses it only to clear a line, so dale waits for that program. Three quick
// Ctrl-C kill everything. Another signal does not count, because a supervisor can send it more than once.
func (p *Programs) Interrupt(sig os.Signal) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if sig == os.Interrupt {
		p.countPress()
	}
	p.interrupted = true
	if p.presses >= forcePresses {
		p.closed = true
		p.force.Do(func() { close(p.forced) })
		for r := range p.running {
			go r.Stop(0)
		}
		return
	}
	p.asked = syscall.SIGTERM
	if sig == os.Interrupt {
		p.asked = syscall.SIGINT
	}
	for r := range p.running {
		waits := r.keyboard && sig == os.Interrupt
		if !r.cleanup && r.interrupt(!waits) {
			r.stopLater(p.asked, p.options.Grace)
		}
	}
}

// countPress runs with the lock.
func (p *Programs) countPress() {
	now := p.options.Now()
	if now.Sub(p.pressed) > pressWindow {
		p.presses = 0
	}
	p.presses++
	p.pressed = now
}

func (p *Programs) End(unit UnitID, grace time.Duration) error {
	return p.end(grace, func(r *running) bool { return r.unit == unit })
}

// Close kills what is still alive. Call it before dale ends. After it, nothing starts.
func (p *Programs) Close() error {
	p.mu.Lock()
	p.closed = true
	started := p.started
	p.mu.Unlock()
	if !started {
		return nil
	}
	p.starting.Wait()
	if g, err := p.guardian(); err == nil {
		defer g.close()
	}
	return p.end(0, func(*running) bool { return true })
}

// end keeps the programs in the list until they are gone, so that three presses still reach them.
func (p *Programs) end(grace time.Duration, match func(*running) bool) error {
	var failed error
	var all sync.WaitGroup
	p.mu.Lock()
	for r := range p.running {
		if !match(r) {
			continue
		}
		all.Go(func() {
			err := r.end(grace)
			p.mu.Lock()
			defer p.mu.Unlock()
			delete(p.running, r)
			failed = errors.Join(failed, err)
		})
	}
	p.mu.Unlock()
	all.Wait()
	return failed
}
