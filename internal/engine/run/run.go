// Package run runs a plan: the question, the order of the tasks and their steps. It starts programs
// only through process and writes only through terminal.
package run

import (
	"context"
	"errors"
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
	// endGrace is how long a program that a task left behind has to stop.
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
}

// Options is what a run needs from outside.
type Options struct {
	Plan     *plan.Plan
	Screen   terminal.Screen
	Programs process.Launcher
	Gate     *Gate
	History  History // nil: nothing is kept
	// Interrupted closes at the first Ctrl-C, or at another signal that stops dale.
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
	cleaning  atomic.Int32 // the tasks whose on exit runs

	mu     sync.Mutex
	hidden map[string]bool
}

// Run does the whole plan and gives the exit code.
func Run(o Options) int {
	r := &runner{Options: o, tasks: map[*plan.Task]*task{}, hidden: map[string]bool{}, oneOutput: sameFile(o.Out, o.Err)}
	for _, t := range o.Plan.Tasks {
		r.tasks[t] = newTask(r, t)
	}
	if code, ready := r.prepare(); !ready {
		return code
	}
	r.schedule()

	ended := make(chan struct{})
	defer close(ended)
	go r.answerPresses(ended)
	goal := o.Plan.Tasks[len(o.Plan.Tasks)-1]
	r.require(goal, func() {})
	for _, t := range o.Plan.Tasks {
		r.tasks[t].skip()
	}
	if r.interrupted() {
		return r.StoppedBy().Code
	}
	return r.code()
}

// code is the one of the first task that failed in the order of the file, so that the same failures
// always give the same code.
func (r *runner) code() int {
	for _, t := range r.Plan.Tasks {
		if code := r.tasks[t].code; code != 0 {
			return code
		}
	}
	return 0
}

// answerPresses says how to stop an on exit, because a Ctrl-C does not reach its programs.
func (r *runner) answerPresses(ended <-chan struct{}) {
	for {
		select {
		case <-ended:
			return
		case <-r.Pressed:
			if r.cleaning.Load() > 0 && !isClosed(r.Programs.Forced()) {
				r.Screen.Note(diagnostic.Say("On exit: running, press Ctrl-C three times quickly to stop it"))
				return
			}
		}
	}
}

func isClosed(c <-chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

func sameFile(a, b *os.File) bool {
	first, errA := a.Stat()
	second, errB := b.Stat()
	return errA == nil && errB == nil && os.SameFile(first, second)
}

func untilClosed(done <-chan struct{}) context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-done
		cancel()
	}()
	return ctx
}

// hide tells the screen each secret once, because a for can keep the same one many times.
func (r *runner) hide(secrets []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, secret := range secrets {
		if !r.hidden[secret] {
			r.hidden[secret] = true
			r.Screen.Hide(secret)
		}
	}
}

func (r *runner) interrupted() bool { return isClosed(r.Interrupted) }

// prepare asks the person. ready is false if the call ends here, with the code.
func (r *runner) prepare() (code int, ready bool) {
	var asked []question
	for _, t := range r.Plan.Tasks {
		questions, err := r.tasks[t].prelude()
		if errors.Is(err, errInterrupted) {
			return r.StoppedBy().Code, false
		}
		if f := asFailure(err); f != nil {
			r.Screen.Error(f.text())
			return f.problem.Code, false
		}
		asked = append(asked, questions...)
	}
	if len(asked) == 0 {
		return 0, true
	}
	if r.Confirmed {
		for _, q := range asked {
			r.Screen.Note(diagnostic.Say("confirmed by --confirm: <task>, <question>", diagnostic.FromFile(q.task), q.raw.Quoted()))
		}
		return 0, true
	}
	return r.ask(asked)
}

// question is a confirm. raw is its text without the escapes, for a line that puts it in quotes.
type question struct {
	task      string
	text, raw diagnostic.Text
}

func (r *runner) ask(asked []question) (code int, ready bool) {
	ctx := untilClosed(r.Interrupted)
	answer, err := r.Screen.Ask(ctx, diagnostic.Say("Plan\n<plan>\n\n<questions>\nContinue? [y/N] ", r.Plan.Text(), questionText(asked)))
	if errors.Is(err, terminal.ErrNoTerminal) {
		d := r.needsPerson(asked)
		r.Screen.Error(d.Shown(""))
		return d.Code, false
	}
	if r.interrupted() {
		return r.StoppedBy().Code, false
	}
	if answer == "y" || answer == "Y" || answer == "yes" {
		return 0, true
	}
	d := diagnostic.New(diagnostic.SaidNo, diagnostic.Place{})
	r.Screen.Error(d.Shown(""))
	return d.Code, false
}

func questionText(asked []question) diagnostic.Text {
	if len(asked) == 1 {
		return asked[0].text
	}
	lines := make([]diagnostic.Text, len(asked))
	for i, q := range asked {
		lines[i] = diagnostic.Say("<task>: <question>", diagnostic.FromFile(q.task), q.text)
	}
	return diagnostic.Join(lines, "\n")
}

func (r *runner) needsPerson(asked []question) diagnostic.Problem {
	d := diagnostic.New(diagnostic.NeedsPerson, diagnostic.Place{}, r.Plan.Tasks[len(r.Plan.Tasks)-1].Name())
	for _, q := range asked {
		line := diagnostic.Say("Question: <question>", q.text)
		if len(asked) > 1 {
			line = diagnostic.Say("Question of <task>: <question>", diagnostic.FromFile(q.task), q.text)
		}
		d = d.WithQuestion(line)
	}
	return d.WithNext(r.Next)
}

// schedule gives the screen the names, and each task its place in the queue.
func (r *runner) schedule() {
	count, same, nth := map[string]int{}, map[string]int{}, map[string]int{}
	for _, t := range r.Plan.Tasks {
		count[t.Name()]++
		same[t.Label().String()]++
	}
	names := make([]string, len(r.Plan.Tasks))
	for i, t := range r.Plan.Tasks {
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
		names[i] = k.view.Name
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
		<-k.ended
		return k.worked
	}
	defer close(k.ended)
	k.worked = k.perform(arrived)
	return k.worked
}

func (r *runner) requireAll(groups []plan.Group, arrived func()) bool {
	for _, group := range groups {
		if !r.requireGroup(group, arrived) {
			return false
		}
	}
	return true
}

// requireGroup waits for every task of a parallel group, also after a failure, so that the person sees
// all the failures and the free memory does not choose which ones.
func (r *runner) requireGroup(group plan.Group, arrived func()) bool {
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
// needs in the order of requireAll, because a task that is ready can have nothing on the screen yet.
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
		continues = continues || works[t] && len(t.Check.Decl.Body.Steps) > 0
		return works[t]
	}
	visit(r.Plan.Tasks[len(r.Plan.Tasks)-1])
	return continues
}

func (k *task) request() schedule.Request {
	return schedule.Request{
		ID: schedule.RequestID(k.plan.Number), Task: k.plan.Name(), Memory: k.forecast.Memory, CPU: k.forecast.CPU,
		Known: k.forecast.Known, Usual: k.forecast.Duration, Rest: k.rest, Order: k.plan.Number, Since: k.r.Now(),
	}
}
