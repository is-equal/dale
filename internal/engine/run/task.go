package run

import (
	"cmp"
	"errors"
	"sync"
	"time"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/plan"
	"github.com/is-equal/dale/internal/engine/process"
	"github.com/is-equal/dale/internal/engine/schedule"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/terminal"
)

// ParentVar tells a dale which task started it.
const ParentVar = "DALE_TASK"

// task is one task of the plan while it runs.
type task struct {
	r     *runner
	plan  *plan.Task
	scope *scope

	begun  bool // the lock of the runner guards it
	ended  chan struct{}
	worked bool
	code   int // of its failure
	// cut tells whether a Ctrl-C came before all of the task ended, also its on exit, or a mild stop before all its steps, or
	// three Ctrl-C before the end of its on exit.
	cut      bool
	forecast schedule.Forecast
	// cleaningBegan tells whether an on exit started a program, and cleaningCut whether one did not end.
	cleaningBegan, cleaningCut bool
	rest                       time.Duration
	unsolved                   unsolved
	skipped                    terminal.SkippedSteps
	turns                      int // of the items of each for

	// approved has the questions of the start that did not come to their line yet, in order, because the lines of a function
	// can come several times, each time with other values. Any other question asks at its line.
	approved []approval
	// opening tells whether the lines before the wait for room run, see syntax.Opening.
	opening bool
	// arrived tells the group that this task works, waits or asks, so that the gate does not wait for it, see require.
	arrived func()

	mu      sync.Mutex
	view    terminal.Task
	current process.Running
	cpu     time.Duration // of the programs that ended
	peak    uint64
}

// unsolved are the failures that did not stop the task, for its result line.
type unsolved struct {
	ignored []terminal.Failure // by an on error that only prints
	handled []terminal.Failure // by an on error that does more
}

func newTask(r *runner, t *plan.Task) *task {
	k := &task{r: r, plan: t, ended: make(chan struct{})}
	t.Frame.Env.Set(ParentVar, t.Name())
	k.scope = &scope{task: k, frame: t.Frame, name: t.Name()}
	return k
}

// update sends the new state of the task to the screen.
func (k *task) update(change func(*terminal.Task)) {
	k.mu.Lock()
	defer k.mu.Unlock()
	change(&k.view)
	k.r.Screen.Update(k.view)
}

// state gives Failed also while the on exit of a task that failed runs.
func (k *task) state() terminal.State {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.view.Failing {
		return terminal.Failed
	}
	return k.view.State
}

// skip is for a task whose steps never started, also if some of its lines before needs ran.
func (k *task) skip() {
	if k.view.State == terminal.Waiting && !k.worked {
		k.update(func(v *terminal.Task) { v.State, v.Wait = terminal.Skipped, terminal.Wait{} })
	}
}

// perform runs the lines in the written order. Only a part of them needs room, see syntax.Opening.
func (k *task) perform(arrived func()) bool {
	k.arrived = arrived
	steps := k.plan.Check.Decl.Body.Steps
	k.opening = true
	opening := syntax.Opening(steps)
	for i, step := range steps[:opening] {
		if line, ok := step.(*syntax.Needs); ok {
			if !k.runNeeds(line) {
				k.failAfter(line)
				return false
			}
			continue
		}
		if !k.starts() {
			return false
		}
		if err := k.scope.steps(steps[i : i+1]); err != nil {
			return k.conclude(leavesOut(err, i < len(steps)-1))
		}
	}
	k.opening = false
	if len(steps) == len(k.plan.Needs) {
		k.update(func(v *terminal.Task) { v.State = terminal.Done })
		return true
	}
	if opening == len(steps) {
		return k.conclude(nil)
	}
	hasBegun := !k.view.Start.IsZero()
	if k.r.interrupted() || !k.enter() {
		if hasBegun {
			return k.conclude(errInterrupted)
		}
		k.cut = true
		return false
	}
	defer k.r.Gate.Leave(schedule.RequestID(k.plan.Number))
	return k.conclude(k.scope.steps(steps[opening:]))
}

// runNeeds runs the tasks of a line needs. Their time is not of this task, so its clock starts again after them.
func (k *task) runNeeds(line *syntax.Needs) bool {
	k.update(func(v *terminal.Task) { v.State, v.Step, v.Start = terminal.Waiting, terminal.Step{}, time.Time{} })
	return k.r.requireGroup(k.plan.Group(line), k.arrived)
}

// failAfter gives the task the state failed if a task of the needs failed, with the first one in the order of the file. A
// task that did not run because of a Ctrl-C stays as it is.
func (k *task) failAfter(line *syntax.Needs) {
	for _, need := range k.plan.Group(line).Tasks {
		other := k.r.tasks[need]
		if other.state() != terminal.Failed {
			continue
		}
		cause := diagnostic.Say("because <task> failed", other.title())
		k.update(func(v *terminal.Task) { v.State, v.Cause, v.Wait = terminal.Failed, cause, terminal.Wait{} })
		return
	}
}

func (k *task) title() diagnostic.Text {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.view.Title
}

// starts starts the clock before the first line, or before the first one after a needs. It is false if a Ctrl-C came
// before that, and then the task did not start.
func (k *task) starts() bool {
	if !k.view.Start.IsZero() {
		return true
	}
	if k.cut = k.r.interrupted(); k.cut {
		return false
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.view.Start = k.r.Now()
	return true
}

// leaveOut takes the time that a person thought out of the time of the task, and out of each timeout around the question.
func (s *scope) leaveOut(thought time.Duration) {
	for l := s.limit; l != nil; l = l.around {
		l.at = l.at.Add(thought)
	}
	k := s.task
	k.mu.Lock()
	defer k.mu.Unlock()
	k.view.Start = k.view.Start.Add(thought)
}

func (k *task) enter() bool {
	began := k.r.Now()
	var waitedFor diagnostic.Text
	tell := func(why schedule.Reason) {
		switch why.Kind {
		case schedule.WaitMemory, schedule.WaitPressure:
			waitedFor = diagnostic.Say("memory")
		case schedule.WaitCPU:
			waitedFor = diagnostic.Say("cpu")
		default:
			waitedFor = diagnostic.Text{}
		}
		k.update(func(v *terminal.Task) {
			v.State, v.Step, v.Wait = terminal.Waiting, terminal.Step{}, terminal.Wait{Since: began, Reason: why}
		})
	}
	low, ok := k.r.Gate.Enter(k.request(), k.usage, tell, k.arrived, k.r.Interrupted)
	if !ok {
		return false
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.view.Start, k.view.Low, k.view.Wait = k.r.Now(), low, terminal.Wait{}
	k.view.Waited, k.view.WaitedFor = k.view.Start.Sub(began), waitedFor
	return true
}

// conclude cleans up and gives the result. err is what ended the steps, or nil after the last one.
func (k *task) conclude(err error) bool {
	back, isReturn := errors.AsType[*returned](err)
	if isReturn || err == nil {
		err = k.scope.written()
	}
	f := asFailure(err)
	if f != nil {
		k.fail(f)
		k.say(f.text())
	}
	stopped := errors.Is(err, errInterrupted)
	// Only the first failure of a task counts.
	failLate := func(late *failure) {
		switch {
		case f != nil:
		case stopped:
			k.code = cmp.Or(k.code, late.problem.Code)
		default:
			f = late
			k.fail(f)
		}
	}
	cleaning := k.scope.cleanUp()
	k.cut = stopped || k.cleaningCut || k.r.interrupted() && !k.r.StoppedBy().Mild
	// After good steps, a call that stops during the cleaning did not end either, and its code says so.
	stopped = stopped || k.cut && f == nil && len(k.scope.exits) > 0
	if cleaning != nil {
		failLate(cleaning)
		k.say(cleaning.text())
	}
	switch {
	case k.cleaningCut && k.cleaningBegan:
		k.say(diagnostic.Say("On exit: stopped"))
	case k.cleaningCut:
		k.say(diagnostic.Say("On exit: not run"))
	case cleaning == nil && (f != nil || stopped) && len(k.scope.exits) > 0:
		k.say(diagnostic.Say("On exit: done"))
	}
	if left := k.r.Programs.End(process.UnitID(k.plan.Number), endGrace); left != nil {
		failLate(&failure{problem: diagnostic.Problem{Code: 1}})
		if isSaid := f != nil && f.says(left.Error()); !isSaid {
			k.say(diagnostic.Say("error: <cause>", diagnostic.Reason(left)))
		}
	}
	if isReturn && back.early {
		k.view.ReturnedAt = back.line
	}
	k.finish(f != nil, stopped)
	return f == nil && !stopped
}

// fail holds the lock of the runner, so that of two tasks that fail together only the first one can say
// that the other continues.
func (k *task) fail(f *failure) {
	k.code = f.problem.Code
	k.r.mu.Lock()
	defer k.r.mu.Unlock()
	continues := k.r.othersContinue(k)
	k.update(func(v *terminal.Task) { v.State, v.Failing, v.OthersContinue = terminal.Running, true, continues })
}

func (k *task) say(text diagnostic.Text) { k.r.Screen.TaskError(k.view.Name, text) }

func (k *task) finish(failed, stopped bool) {
	end := k.r.Now()
	k.update(func(v *terminal.Task) {
		v.End, v.Failing, v.Item, v.Step = end, false, terminal.Item{}, terminal.Step{}
		switch {
		case stopped:
			v.State, v.Cause = terminal.Stopped, diagnostic.Say("by <name>", diagnostic.FromFile(k.r.StoppedBy().Name))
		case failed:
			v.State = terminal.Failed
		default:
			v.State, v.Ignored, v.Handled, v.SkippedSteps = terminal.Done, k.unsolved.ignored, k.unsolved.handled, k.skipped
		}
	})
	k.mu.Lock()
	ran := schedule.PastRun{Memory: int64(k.peak), CPUTime: k.cpu, Failed: failed}
	if !k.view.Start.IsZero() { // after a needs, only another line starts the clock again
		ran.Duration = end.Sub(k.view.Start)
	}
	k.mu.Unlock()
	if k.r.History == nil || ran.Memory == 0 || stopped {
		return
	}
	// A history that cannot be written only makes the next forecast worse.
	_ = k.r.History.Record(k.key(), ran)
}

// key has only the choices of the params, because a text can be private.
func (k *task) key() schedule.TaskKey {
	key := schedule.TaskKey{Task: k.plan.Name(), Choices: map[string]string{}}
	for _, p := range k.plan.Params {
		closed := p.Type.Kind == syntax.ChoiceType || p.Type.Kind == syntax.YesNoType
		if closed && !p.Type.List && !p.Type.Secret {
			key.Choices[p.Name] = p.Value.Reveal()
		}
	}
	return key
}

// usage is what the program of the task uses now, and the CPU time of all of them.
func (k *task) usage() process.Usage {
	k.mu.Lock()
	running, cpu := k.current, k.cpu
	k.mu.Unlock()
	if running == nil {
		return process.Usage{CPU: cpu}
	}
	now := running.Sample()
	now.CPU += cpu
	return now
}

func (k *task) begin(r process.Running) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.current = r
}

func (k *task) end(used process.Usage) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.current = nil
	k.cpu += used.CPU
	k.peak = max(k.peak, used.Peak)
}

func notUTF8(what diagnostic.Text, at diagnostic.Place) *failure {
	return &failure{problem: diagnostic.Make(diagnostic.NotUTF8, at, what)}
}
