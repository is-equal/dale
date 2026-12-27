// Package run runs a plan: the questions, the order of the tasks and their steps. It starts programs
// only through process and writes only through terminal.
package run

import (
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/plan"
	"github.com/is-equal/dale/internal/engine/process"
	"github.com/is-equal/dale/internal/engine/schedule"
	"github.com/is-equal/dale/internal/system"
	"github.com/is-equal/dale/internal/terminal"
)

const (
	// ctrlCCode is what a program that stops by Ctrl-C gives, as a shell does.
	ctrlCCode = 130
	// endGrace is how long a program has to stop if a task left it behind, or if dale takes no more of its output.
	endGrace = 5 * time.Second
)

// History has what the tasks used in other runs.
type History interface {
	Forecasts([]schedule.TaskKey) []schedule.Forecast
	Record(schedule.TaskKey, schedule.PastRun) error
}

// Stop is what stops dale before its end.
type Stop struct {
	Name string // for the result, such as Ctrl-C
	Code int    // the exit code of dale
	// Mild tells that the stop is no failure: a task that failed gives its own code, and a task whose steps all ended is done.
	Mild bool
}

// Options is what a run needs from outside.
type Options struct {
	Plan     *plan.Plan
	Screen   terminal.Screen
	Programs process.Launcher
	Gate     *Gate
	History  History // nil: nothing is kept
	// Interrupted closes at the first Ctrl-C, at another signal that stops dale, and always after OutputLost of the screen.
	Interrupted <-chan struct{}
	// StoppedBy tells what closed Interrupted.
	StoppedBy func() Stop
	// Pressed gets a value at each Ctrl-C.
	Pressed <-chan struct{}
	// Settle waits until dale read the Ctrl-C that a program of the terminal got at the same time.
	Settle    func()
	Now       func() time.Time
	Confirmed bool // --confirm
	// Next says how to run the call again when there is no person to ask.
	Next diagnostic.Text
	// Sources has the text of each file, by the path that the errors show.
	Sources  map[string]string
	Out, Err *os.File
	Pipe     system.Pipe // what comes to dale
}

type runner struct {
	Options
	tasks map[*plan.Task]*task
	// oneOutput tells whether the two outputs of dale go to the same place.
	oneOutput bool
	// worked tells whether a program began that did more than give a value to a line above a needs or a confirm. Until
	// then, a question has the plan, and a no does not say that other steps already ran.
	worked   atomic.Bool
	cleaning atomic.Int32 // the tasks whose on exit runs

	mu sync.Mutex
}

// Run does the whole plan and gives the exit code.
func Run(o Options) int {
	r := &runner{Options: o, tasks: map[*plan.Task]*task{}, oneOutput: sameFile(o.Out, o.Err)}
	for _, t := range o.Plan.Tasks {
		r.tasks[t] = newTask(r, t)
	}
	r.name()
	if code, ready := r.askFirst(); !ready {
		return code
	}
	r.schedule()

	ended := make(chan struct{})
	defer close(ended)
	go r.answerPresses(ended)
	r.require(goalOf(o.Plan), func() {})
	for _, t := range o.Plan.Tasks {
		r.tasks[t].skip()
	}
	return r.code()
}

// code is the one of what stopped dale, if that cut a task. If not, it is the one of the first task that failed in the
// order of the file, so that the same failures always give the same code. A mild stop comes after the failures.
func (r *runner) code() int {
	stop := Stop{}
	if slices.ContainsFunc(r.Plan.Tasks, func(t *plan.Task) bool { return r.tasks[t].cut }) {
		stop = r.StoppedBy()
	}
	if stop.Code != 0 && !stop.Mild {
		return stop.Code
	}
	for _, t := range r.Plan.Tasks {
		if code := r.tasks[t].code; code != 0 {
			return code
		}
	}
	return stop.Code
}

func sameFile(a, b *os.File) bool {
	first, errA := a.Stat()
	second, errB := b.Stat()
	return errA == nil && errB == nil && os.SameFile(first, second)
}

// hasReader tells whether another program reads what is written here. It is false if dale does not know.
func hasReader(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&(os.ModeNamedPipe|os.ModeSocket) != 0
}

func (r *runner) interrupted() bool { return isClosed(r.stopped()) }

// name gives each task the name that the screen and the questions use.
func (r *runner) name() {
	count, same, nth := map[string]int{}, map[string]int{}, map[string]int{}
	for _, t := range r.Plan.Tasks {
		count[t.Name()]++
		same[t.Label().String()]++
	}
	for _, t := range r.Plan.Tasks {
		k := r.tasks[t]
		k.view.Title = diagnostic.FromFile(t.Name())
		if count[t.Name()] > 1 {
			k.view.Title = t.Label()
			// The screen knows a task by its name, and two secrets look the same.
			if label := t.Label().String(); same[label] > 1 {
				nth[label]++
				k.view.Title = diagnostic.Say("<label> (<number>)", t.Label(), diagnostic.Count(nth[label]))
			}
		} else {
			for _, pair := range t.Values() {
				k.view.Params = append(k.view.Params, terminal.Param{Name: pair.Name, Value: pair.Value})
			}
		}
		k.view.Name = k.view.Title.String()
	}
}

// schedule gives the screen the names, and each task its place in the queue.
func (r *runner) schedule() {
	names := make([]string, len(r.Plan.Tasks))
	for i, t := range r.Plan.Tasks {
		names[i] = r.tasks[t].view.Name
	}
	r.Screen.Start(names)
	for _, t := range r.Plan.Tasks {
		if t.Parallel {
			r.tasks[t].update(func(v *terminal.Task) { v.Parallel = true })
		}
	}

	if r.History == nil {
		return
	}
	keys := make([]schedule.TaskKey, len(r.Plan.Tasks))
	for i, t := range r.Plan.Tasks {
		keys[i] = r.tasks[t].key()
	}
	for i, forecast := range r.History.Forecasts(keys) {
		k := r.tasks[r.Plan.Tasks[i]]
		k.forecast, k.rest = forecast, forecast.Duration
	}
	// The plan has each task after its needs, so a walk from the end sees who asks first.
	for _, task := range slices.Backward(r.Plan.Tasks) {
		k := r.tasks[task]
		for _, group := range k.plan.Needs {
			for _, need := range group.Tasks {
				other := r.tasks[need]
				other.rest = max(other.rest, other.forecast.Duration+k.rest)
			}
		}
	}
}

// require runs a task once, and gives its result to everyone who needs it. It calls arrived when it
// waits for the first time or ends: until all the tasks of a group arrived, the gate starts none, so
// the order of the goroutines does not choose the first one.
func (r *runner) require(t *plan.Task, arrived func()) (worked bool) {
	defer arrived()
	k := r.tasks[t]
	r.mu.Lock()
	begun := k.begun
	k.begun = true
	r.mu.Unlock()
	if begun {
		arrived()
		waitTask(k)
		return k.worked
	}
	defer close(k.ended)
	k.worked = k.perform(arrived)
	return k.worked
}

// requireGroup waits for every task of a parallel group, also after a failure, so that the person sees
// all the failures and the free memory does not choose which ones.
func (r *runner) requireGroup(group *plan.Group, arrived func()) bool {
	if !group.Parallel {
		for _, t := range group.Tasks {
			if !r.require(t, arrived) {
				return false
			}
		}
		return true
	}
	r.Gate.Hold(len(group.Tasks))
	arrived()
	var all sync.WaitGroup
	worked := make([]bool, len(group.Tasks))
	for i, t := range group.Tasks {
		all.Go(func() { worked[i] = r.require(t, sync.OnceFunc(r.Gate.Release)) })
	}
	all.Wait()
	for _, ok := range worked {
		if !ok {
			return false
		}
	}
	return true
}

// othersContinue tells whether a task still runs, or starts later, after this one failed. It follows the
// needs in the order of the file, because a task that is ready can have nothing on the screen yet.
func (r *runner) othersContinue(failed *task) bool {
	if r.interrupted() {
		return false
	}
	continues := false
	works := map[*plan.Task]bool{failed.plan: false}
	var visit func(*plan.Task) bool
	visitGroup := func(group plan.Group) bool {
		all := true
		for _, t := range group.Tasks {
			all = visit(t) && all
			if !all && !group.Parallel {
				return false
			}
		}
		return all
	}
	visit = func(t *plan.Task) bool {
		if ok, seen := works[t]; seen {
			return ok
		}
		state := r.tasks[t].state()
		if state > terminal.Running {
			works[t] = state == terminal.Done
			return works[t]
		}
		works[t] = !slices.ContainsFunc(t.Needs, func(g plan.Group) bool { return !visitGroup(g) })
		continues = continues || works[t] && len(t.Check.Decl.Body.Steps) > len(t.Needs)
		return works[t]
	}
	visit(goalOf(r.Plan))
	return continues
}

func (k *task) request() schedule.Request {
	return schedule.Request{
		ID: schedule.RequestID(k.plan.Number), Task: k.plan.Name(), Memory: k.forecast.Memory, CPU: k.forecast.CPU,
		Known: k.forecast.Known, Usual: k.forecast.Duration, Rest: k.rest, Order: k.plan.Number, Since: k.r.Now(),
	}
}
