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
	// cut tells whether a Ctrl-C came before all of the task ended, also its on exit, or a mild stop before all its steps.
	cut      bool
	forecast schedule.Forecast
	// cleaningBegan tells whether an on exit started a program, and cleaningCut whether one did not end.
	cleaningBegan, cleaningCut bool
	rest                       time.Duration
	ignored                    []terminal.Failure
	skipped                    terminal.SkippedSteps

	// ran and chosen have the values and the sides of if that the question needed, so that no program
	// runs again and no side changes.
	ran    map[syntax.Step]bool
	chosen map[*syntax.If]int

	mu      sync.Mutex
	view    terminal.Task
	current process.Running
	cpu     time.Duration // of the programs that ended
	peak    uint64
}

func newTask(r *runner, t *plan.Task) *task {
	k := &task{r: r, plan: t, ended: make(chan struct{}), ran: map[syntax.Step]bool{}, chosen: map[*syntax.If]int{}}
	t.Frame.Env.Set(ParentVar, t.Name())
	k.scope = &scope{task: k, frame: t.Frame, name: t.Name()}
	return k
}

// update sends the new state of the task to the screen. Before the question, no task is on it.
func (k *task) update(change func(*terminal.Task)) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if !k.isOnScreen() {
		return
	}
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

func (k *task) isOnScreen() bool { return k.view.Name != "" }

// isParallel is false before the question, because those lines run one at a time.
func (k *task) isParallel() bool { return k.plan.Parallel && k.isOnScreen() }

// skip is for a task that never started.
func (k *task) skip() {
	if k.view.State == terminal.Waiting && !k.worked {
		k.update(func(v *terminal.Task) { v.State, v.Wait = terminal.Skipped, terminal.Wait{} })
	}
}

func (k *task) perform(arrived func()) bool {
	if !k.r.requireAll(k.plan.Needs, arrived) {
		return false
	}
	steps := k.plan.Check.Decl.Body.Steps
	if len(steps) == 0 {
		k.update(func(v *terminal.Task) { v.State = terminal.Done })
		return true
	}
	if k.cut = k.r.interrupted() || !k.enter(arrived); k.cut {
		return false
	}
	defer k.r.Gate.Leave(schedule.RequestID(k.plan.Number))
	return k.run(steps)
}

func (k *task) enter(arrived func()) bool {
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
		k.update(func(v *terminal.Task) { v.Wait = terminal.Wait{Since: began, Reason: why} })
	}
	low, ok := k.r.Gate.Enter(k.request(), k.usage, tell, arrived, k.r.Interrupted)
	if !ok {
		return false
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.view.Start, k.view.Low, k.view.Wait = k.r.Now(), low, terminal.Wait{}
	k.view.Waited, k.view.WaitedFor = k.view.Start.Sub(began), waitedFor
	return true
}

func (k *task) run(steps []syntax.Step) bool {
	err := k.scope.steps(steps)
	if err == nil {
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
	k.cut = stopped || k.r.interrupted() && !k.r.StoppedBy().Mild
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
		k.say(diagnostic.Say("error: <cause>", diagnostic.Reason(left)))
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
			v.State, v.Ignored, v.SkippedSteps = terminal.Done, k.ignored, k.skipped
		}
	})
	k.mu.Lock()
	ran := schedule.PastRun{Memory: int64(k.peak), CPUTime: k.cpu, Duration: end.Sub(k.view.Start), Failed: failed}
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

// prelude runs the lines before the last confirm that this run reaches, and gives the questions.
func (k *task) prelude() ([]question, error) {
	var asked []question
	err := k.scope.prelude(k.plan.Check.Decl.Body.Steps, false, &asked)
	return asked, err
}

func (s *scope) prelude(steps []syntax.Step, all bool, asked *[]question) error {
	k := s.task
	for i, step := range steps {
		if !all && !plan.HasConfirm(steps[i:]) {
			return nil
		}
		// The check refuses a confirm below any other step, see isAct.
		//exhaustive:ignore
		switch step := step.(type) {
		case *syntax.Confirm:
			text, err := s.frame.OneLine(step.Text)
			if err != nil {
				return err
			}
			*asked = append(*asked, question{k.plan.Name(), text, s.frame.Preview(step.Text)})
			k.ran[step] = true
		case *syntax.If:
			side, err := s.side(step)
			if err != nil {
				return err
			}
			k.chosen[step] = side
			if err := s.prelude(stepsOf(step, side), all || plan.HasConfirm(steps[i+1:]), asked); err != nil {
				return err
			}
		case *syntax.Assign:
			if err := s.step(step); err != nil {
				return err
			}
			k.ran[step] = true
		}
	}
	return nil
}

func notUTF8(what diagnostic.Text, at diagnostic.Place) *failure {
	return &failure{problem: diagnostic.Make(diagnostic.NotUTF8, at, what)}
}
