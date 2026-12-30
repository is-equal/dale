package terminal

import (
	"fmt"
	"slices"
	"time"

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
	// Printing is a line of the task itself, and not of a program. Call Print after the Update.
	Printing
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
	Text          diagnostic.Text
	Number, Total int
	// Turn is another one for each item that begins in the task, because the items of two loops can look the same.
	Turn int
	// Around is the item of the for around this one, or nil.
	Around *Item
}

// isIn tells whether this is the item, or one of a for inside it.
func (i *Item) isIn(outer *Item) bool {
	return i != nil && (i.Turn == outer.Turn || i.Around.isIn(outer))
}

// Param is a parameter for the result line. A list repeats the name, and the value of a secret is
// its name, as in ${token}.
type Param struct {
	Name  string
	Value diagnostic.Text
}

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
	Command diagnostic.Text
	Reason  diagnostic.Text // exit code 1
}

type Task struct {
	// Name is what the calls about this task use. It is unique in the plan, and can have values in it.
	Name string
	// Title is how the screen writes the name. Without one, all of Name is from outside.
	Title    diagnostic.Text
	Params   []Param
	State    State
	Parallel bool // other tasks can run at the same time
	Failing  bool // it failed, and its on exit still runs
	// OthersContinue tells whether other tasks run after this one failed.
	OthersContinue bool
	Start, End     time.Time
	Step           Step
	Item           Item
	Wait           Wait
	Waited         time.Duration   // before Start, for the result line
	WaitedFor      diagnostic.Text // memory, cpu or lock; empty for another reason
	Low            schedule.Reason // set if the task started without room for it
	Cause          diagnostic.Text // why it was skipped or stopped, or failed because a task that it needs failed
	Ignored        []Failure       // that the file does not handle, of a task that is Done
	Handled        []Failure       // whose on error did more than print, of a task that is Done
	// SkippedSteps is of a task that is Done.
	SkippedSteps SkippedSteps
	// ReturnedAt is the line of a return that left steps out, of a task that is Done, or 0.
	ReturnedAt int
}

// SkippedSteps has how many if did no work, and why the first one did not: Name is Value, and not Wanted.
type SkippedSteps struct {
	Count         int
	Name          string
	Value, Wanted diagnostic.Text
}

// Add counts one more, and keeps only the first reason, because a loop can skip many.
func (s *SkippedSteps) Add(name string, value, wanted diagnostic.Text) {
	if s.Count == 0 {
		s.Name, s.Value, s.Wanted = name, value, wanted
	}
	s.Count++
}

// label is the name in front of the lines of the task. Only parallel tasks have one, because their lines mix.
func (t Task) label() string {
	if t.Parallel {
		return t.Name
	}
	return ""
}

func (t Task) failed() bool { return t.State == Failed || t.State == Running && t.Failing }

// plan is the only state of a run. The drawing is calculated from it.
type plan struct {
	start, end time.Time
	tasks      []Task
	begun      map[string]int // the place of each task in the order it began, from 1; also the tasks that started no program
}

func newPlan(names []string, now time.Time) plan {
	p := plan{start: now, begun: map[string]int{}}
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
	if _, seen := p.begun[t.Name]; !seen && t.State != Waiting && t.State != Skipped {
		p.begun[t.Name] = len(p.begun) + 1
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

// elapsed writes a time that still counts: 7s, 1m 4s, 1h 2m.
func elapsed(d time.Duration) shown {
	s := int(max(d, 0).Seconds())
	if s >= 3600 {
		return shown(fmt.Sprintf("%dh %dm", s/3600, s%3600/60))
	}
	if s >= 60 {
		return shown(fmt.Sprintf("%dm %ds", s/60, s%60))
	}
	return shown(fmt.Sprintf("%ds", s))
}

// took writes the time of something that ended: 3.1s, 42s, 2m 5s.
func took(d time.Duration) shown {
	if d = d.Round(100 * time.Millisecond); d < 10*time.Second {
		return shown(fmt.Sprintf("%.1fs", d.Seconds()))
	}
	return elapsed(d.Round(time.Second))
}

func limitText(d time.Duration) shown {
	if d >= time.Minute && d < time.Hour && d%time.Minute == 0 {
		return shown(fmt.Sprintf("%dm", d/time.Minute))
	}
	return elapsed(d)
}

func (l look) title(t Task) shown {
	parts := []shown{l.name(t)}
	for _, p := range t.Params {
		parts = append(parts, shown(p.Name)+"="+l.secrets.show(p.Value))
	}
	return joined(parts, " ")
}
