package terminal

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/schedule"
)

type State int

const (
	Waiting State = iota
	Running
	Done
	Failed
	Skipped
	Stopped
)

func (s State) String() string {
	return [...]string{"waiting", "running", "done", "failed", "skipped", "stopped"}[s]
}

type StepKind int

const (
	// Hidden keeps the output and shows it only after a failure: quiet, and name = run.
	Hidden StepKind = iota
	// Direct gives the terminal to the program. Call Suspend after the Update.
	Direct
	// Named shows each line at once with a name in front, and Close repeats the end after a failure.
	Named
	// Check repeats a hidden command until Limit.
	Check
	// Serving is a spawn: as Named, but it stays until Ctrl-C and repeats nothing.
	Serving
)

type Step struct {
	Kind     StepKind
	Start    time.Time
	Limit    time.Duration // of a Check
	Programs int           // of a Serving step
	// FailedTries is set when a Check works after some tries that failed. LastTry is the last of them.
	FailedTries int
	LastTry     Failure
}

// Item is the current item of a for. Number starts at 1, and Total 0 means no for.
type Item struct {
	Text          string
	Number, Total int
}

// Param is a parameter for the result line. A list repeats the name, and the value of a secret is
// its name, as in ${token}.
type Param struct{ Name, Value string }

// LockWait names who holds the lock that a task waits for.
type LockWait struct {
	Name, Holder string
	Elsewhere    bool // in another terminal
}

// Wait is what a task waits for before it starts: a lock, or memory and CPU.
type Wait struct {
	Since  time.Time
	Lock   LockWait
	Reason schedule.Reason
}

func (w Wait) active() bool { return !w.Since.IsZero() }

// Failure is a command that failed while its task went on.
type Failure struct {
	Command []string
	Reason  string // exit code 1
}

type Task struct {
	Name       string
	Params     []Param
	State      State
	Parallel   bool // other tasks can run at the same time
	Failing    bool // it failed, and its on exit still runs
	Start, End time.Time
	Step       Step
	Item       Item
	Wait       Wait
	Waited     time.Duration   // before Start, for the result line
	WaitedFor  string          // memory, cpu or lock
	Low        schedule.Reason // set if the task started without room for it
	Cause      string          // why it was skipped or stopped
	Ignored    []Failure       // that the file does not handle, of a task that is Done
	// SkippedSteps is of a task that is Done.
	SkippedSteps SkippedSteps
}

// SkippedSteps has how many if did no work, and why the first one did not: Name is Value, and not Wanted.
type SkippedSteps struct {
	Count               int
	Name, Value, Wanted string
}

// Add counts one more, and keeps only the first reason, because a loop can skip many.
func (s *SkippedSteps) Add(name, value, wanted string) {
	if s.Count == 0 {
		s.Name, s.Value, s.Wanted = name, value, wanted
	}
	s.Count++
}

func (t Task) failed() bool { return t.State == Failed || t.State == Running && t.Failing }

// plan is the only state of a run. The drawing is calculated from it.
type plan struct {
	start, end time.Time
	tasks      []Task
	begun      int
}

func newPlan(names []string, now time.Time) plan {
	p := plan{start: now}
	for _, name := range names {
		p.tasks = append(p.tasks, Task{Name: name})
	}
	return p
}

func (p *plan) many() bool { return len(p.tasks) > 1 }

func (p *plan) find(name string) int {
	return slices.IndexFunc(p.tasks, func(t Task) bool { return t.Name == name })
}

func (p *plan) isParallel(name string) bool {
	i := p.find(name)
	return i >= 0 && p.tasks[i].Parallel
}

// update gives back the state that it replaces.
func (p *plan) update(t Task) Task {
	i := p.find(t.Name)
	if i < 0 {
		p.tasks = append(p.tasks, Task{Name: t.Name})
		i = len(p.tasks) - 1
	}
	before := p.tasks[i]
	if before.State == Waiting && t.State == Running {
		p.begun++
	}
	p.tasks[i] = t
	return before
}

func (p *plan) count(states ...State) int {
	n := 0
	for _, t := range p.tasks {
		if slices.Contains(states, t.State) {
			n++
		}
	}
	return n
}

// goesOn tells whether a task that did not fail runs or waits for its turn. One that waits for other
// tasks does not count, because it can need the one that failed.
func (p *plan) goesOn() bool {
	return slices.ContainsFunc(p.tasks, func(t Task) bool {
		return t.State == Running && !t.Failing || t.State == Waiting && t.Wait.active()
	})
}

// elapsed writes a time that still counts: 7s, 1m 4s, 1h 2m.
func elapsed(d time.Duration) string {
	s := int(max(d, 0).Seconds())
	if s >= 3600 {
		return fmt.Sprintf("%dh %dm", s/3600, s%3600/60)
	}
	if s >= 60 {
		return fmt.Sprintf("%dm %ds", s/60, s%60)
	}
	return fmt.Sprintf("%ds", s)
}

// took writes the time of something that ended: 3.1s, 42s, 2m 5s.
func took(d time.Duration) string {
	if d = d.Round(100 * time.Millisecond); d < 10*time.Second {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	return elapsed(d.Round(time.Second))
}

func limitText(d time.Duration) string {
	if d >= time.Minute && d < time.Hour && d%time.Minute == 0 {
		return fmt.Sprintf("%dm", d/time.Minute)
	}
	return elapsed(d)
}

// quoted puts a value in quotes if a reader could not see where it ends.
func quoted(value string) string {
	value = plainText(value)
	unclear := func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }
	if value == "" || strings.ContainsFunc(value, unclear) {
		return diagnostic.Quoted(value)
	}
	return value
}

func (t Task) title() string {
	parts := []string{t.Name}
	for _, p := range t.Params {
		parts = append(parts, p.Name+"="+quoted(p.Value))
	}
	return strings.Join(parts, " ")
}
