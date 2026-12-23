// Package proc is the only place that starts and stops programs. When dale ends, no program that it
// started, and none that those started, is still alive.
package proc

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

// UnitID is the task that a program belongs to.
type UnitID int

type Command struct {
	Path     string   // found before, never looked up here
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
	// End stops what the programs of a task left behind. It fails if one cannot be stopped.
	End(unit UnitID, grace time.Duration) error
	// Forced is closed when three quick interrupts kill everything. After it, nothing starts.
	Forced() <-chan struct{}
}

type Running interface {
	Sample() Usage
	Wait() (Exit, Usage)
	// Stop asks the whole tree to stop, waits, then kills it.
	Stop(grace time.Duration)
}

// Exit is how a program ended. Signal is 0 if no signal ended it.
type Exit struct {
	Code, Signal int
	TimedOut     bool
	Interrupted  bool  // the Ctrl-C of the terminal ended a program with the keyboard
	Err          error // the file of ReplaceFile was not saved, or a program could not be stopped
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

var ErrInterrupted = errors.New("interrupted")

// Survivor is a program that the system does not let dale stop, for example one of root.
type Survivor struct {
	PID  int
	Name string
}

type SurvivorsError struct{ Programs []Survivor }

func (e *SurvivorsError) Error() string {
	names := make([]string, len(e.Programs))
	for i, s := range e.Programs {
		names[i] = fmt.Sprintf("%s (pid %d)", s.Name, s.PID)
	}
	return "cannot stop " + strings.Join(names, ", ")
}

func survivorsError(left []Survivor) error {
	if len(left) == 0 {
		return nil
	}
	return &SurvivorsError{left}
}

type Options struct {
	Keyboard *os.File         // nil: the standard input
	Guardian []string         // the command that calls GuardianMain; nil: this binary with GuardianArg
	Grace    time.Duration    // for a timeout and an interrupt; 0: 5 s
	Now      func() time.Time // for the three quick presses; nil: the clock of the system
}

// Programs starts the programs of one dale and knows all of them.
type Programs struct {
	options Options
	force   sync.Once
	forced  chan struct{}

	mu          sync.Mutex
	host        *host
	running     map[*running]bool
	interrupted bool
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
	return &Programs{options: o, forced: make(chan struct{}), running: map[*running]bool{}}
}

func (p *Programs) Forced() <-chan struct{} { return p.forced }

// Start holds the lock until the program is known, so that an interrupt never misses one.
func (p *Programs) Start(c Command, unit UnitID) (Running, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || p.interrupted && !c.Cleanup {
		return nil, ErrInterrupted
	}
	if p.host == nil {
		h, err := openHost(p.options)
		if err != nil {
			return nil, err
		}
		p.host = h
	}
	r, err := start(p.host, p.options, c, unit)
	if err != nil {
		return nil, fmt.Errorf("cannot start %s: %w", c.Path, err)
	}
	p.running[r] = true
	return r, nil
}

// Interrupt does what Ctrl-C asks for. A program with the keyboard already got the Ctrl-C from the
// terminal, and a REPL uses it only to clear a line, so dale waits for that program. Three quick
// calls kill everything.
func (p *Programs) Interrupt(sig os.Signal) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.options.Now()
	if now.Sub(p.pressed) > pressWindow {
		p.presses = 0
	}
	p.presses++
	p.pressed = now
	p.interrupted = true
	if p.presses >= forcePresses {
		p.closed = true
		p.force.Do(func() { close(p.forced) })
		for r := range p.running {
			go r.Stop(0)
		}
		return
	}
	for r := range p.running {
		waits := r.keyboard && sig == os.Interrupt
		if !r.cleanup && r.interrupt(!waits) {
			go r.Stop(p.options.Grace)
		}
	}
}

func (p *Programs) End(unit UnitID, grace time.Duration) error {
	return survivorsError(p.end(grace, func(r *running) bool { return r.unit == unit }))
}

// Close kills what is still alive. Call it before dale ends. After it, nothing starts.
func (p *Programs) Close() error {
	p.mu.Lock()
	p.closed = true
	host := p.host
	p.mu.Unlock()
	if host == nil {
		return nil
	}
	left := p.end(0, func(*running) bool { return true })
	return survivorsError(append(left, host.close()...))
}

// end keeps the programs in the list until they are gone, so that three presses still reach them.
func (p *Programs) end(grace time.Duration, match func(*running) bool) []Survivor {
	var left []Survivor
	var all sync.WaitGroup
	p.mu.Lock()
	for r := range p.running {
		if !match(r) {
			continue
		}
		all.Go(func() {
			survivors := r.end(grace)
			p.mu.Lock()
			defer p.mu.Unlock()
			delete(p.running, r)
			left = append(left, survivors...)
		})
	}
	p.mu.Unlock()
	all.Wait()
	return left
}
