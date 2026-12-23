package run

import (
	"errors"
	"sync"
	"time"

	"github.com/is-equal/dale/internal/diag"
	"github.com/is-equal/dale/internal/plan"
	"github.com/is-equal/dale/internal/proc"
	"github.com/is-equal/dale/internal/sched"
	"github.com/is-equal/dale/internal/screen"
	"github.com/is-equal/dale/internal/state"
	"github.com/is-equal/dale/internal/syntax"
)

// ParentVar tells a dale which task started it.
const ParentVar = "DALE_TASK"

// task is one task of the plan while it runs.
type task struct {
	r     *runner
	plan  *plan.Task
	scope *scope

	begun    bool // the lock of the runner guards it
	ended    chan struct{}
	worked   bool
	forecast state.Forecast
	// cleaningBegan tells whether an on exit started a program, and cleaningCut whether one did not end.
	cleaningBegan, cleaningCut bool
	rest                       time.Duration
	ignored                    []screen.Failure

	// ran and chosen have the values and the sides of if that the question needed, so that no program
	// runs again and no side changes.
	ran    map[syntax.Step]bool
	chosen map[*syntax.If]int

	mu      sync.Mutex
	view    screen.Task
	current proc.Running
	cpu     time.Duration // of the programs that ended
	peak    uint64
}

func newTask(r *runner, t *plan.Task) *task {
	k := &task{r: r, plan: t, ended: make(chan struct{}), ran: map[syntax.Step]bool{}, chosen: map[*syntax.If]int{}}
	t.Frame.Env.Set(ParentVar, t.Name())
	k.scope = &scope{task: k, frame: t.Frame, name: t.Name()}
	r.hide(t.Frame.Secrets())
	return k
}

// update sends the new state of the task to the screen. Before the question, no task is on it.
func (k *task) update(change func(*screen.Task)) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if !k.isOnScreen() {
		return
	}
	change(&k.view)
	k.r.Screen.Update(k.view)
}

func (k *task) isOnScreen() bool { return k.view.Name != "" }

// isParallel is false before the question, because those lines run one at a time.
func (k *task) isParallel() bool { return k.plan.Parallel && k.isOnScreen() }

// skip is for a task that never started.
func (k *task) skip() {
	if k.view.State == screen.Waiting && !k.worked {
		k.update(func(v *screen.Task) { v.State, v.Wait = screen.Skipped, screen.Wait{} })
	}
}

func (k *task) perform(arrived func()) bool {
	if !k.r.requireAll(k.plan.Needs, arrived) || k.r.isHalted() {
		return false
	}
	steps := k.plan.Check.Decl.Body.Steps
	if len(steps) == 0 {
		k.update(func(v *screen.Task) { v.State = screen.Done })
		return true
	}
	if !k.enter(arrived) {
		return false
	}
	defer k.r.Gate.Leave(sched.RequestID(k.plan.Number))
	return k.run(steps)
}

func (k *task) enter(arrived func()) bool {
	began := k.r.Now()
	waitedFor := ""
	tell := func(why sched.Reason) {
		waitedFor = "memory"
		if why.Kind == sched.WaitCPU {
			waitedFor = "cpu"
		}
		k.update(func(v *screen.Task) { v.Wait = screen.Wait{Since: began, Reason: why} })
	}
	low, ok := k.r.Gate.Enter(k.request(), k.usage, tell, arrived, k.r.halted)
	if !ok {
		return false
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.view.Start, k.view.Low, k.view.Wait = k.r.Now(), low, screen.Wait{}
	k.view.Waited, k.view.WaitedFor = k.view.Start.Sub(began), waitedFor
	return true
}

func (k *task) run(steps []syntax.Step) bool {
	err := k.scope.steps(steps)
	f := asFailure(err)
	if f != nil {
		k.r.halt(f.diag.Code)
		k.update(func(v *screen.Task) { v.State, v.Failing = screen.Running, true })
		k.r.Screen.Error(f.text())
	}
	stopped := errors.Is(err, errInterrupted)
	cleaning := k.scope.cleanUp()
	if cleaning != nil {
		k.r.Screen.Error(cleaning.text())
		if f == nil && !stopped {
			f = cleaning
			k.r.halt(f.diag.Code)
		}
	}
	switch {
	case k.cleaningCut && k.cleaningBegan:
		k.r.Screen.Error("On exit: stopped")
	case k.cleaningCut:
		k.r.Screen.Error("On exit: not run")
	case cleaning == nil && (f != nil || stopped) && len(k.scope.exits) > 0:
		k.r.Screen.Error("On exit: done")
	}
	if left := k.r.Programs.End(proc.UnitID(k.plan.Number), endGrace); left != nil {
		k.r.Screen.Error("error: " + left.Error())
	}
	k.finish(f != nil, stopped)
	return f == nil && !stopped
}

func (k *task) finish(failed, stopped bool) {
	end := k.r.Now()
	k.update(func(v *screen.Task) {
		v.End, v.Failing, v.Item, v.Step = end, false, screen.Item{}, screen.Step{}
		switch {
		case stopped:
			v.State, v.Cause = screen.Stopped, "by "+k.r.StoppedBy().Name
		case failed:
			v.State = screen.Failed
		default:
			v.State, v.Ignored = screen.Done, k.ignored
		}
	})
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.r.History == nil || k.peak == 0 || stopped {
		return
	}
	// A history that cannot be written only makes the next forecast worse.
	_ = k.r.History.Record(k.key(), state.Run{
		Memory: int64(k.peak), CPUTime: k.cpu, Duration: end.Sub(k.view.Start), Failed: failed,
	})
}

// key has only the choices of the params, because a text can be private.
func (k *task) key() state.Key {
	key := k.r.Key
	key.Task, key.Choices = k.plan.Name(), map[string]string{}
	for _, p := range k.plan.Params {
		closed := p.Type.Kind == syntax.ChoiceType || p.Type.Kind == syntax.YesNoType
		if closed && !p.Type.List && !p.Type.Secret {
			key.Choices[p.Name] = p.Value.Reveal()
		}
	}
	return key
}

// usage is what the program of the task uses now, and the CPU time of all of them.
func (k *task) usage() proc.Usage {
	k.mu.Lock()
	running, cpu := k.current, k.cpu
	k.mu.Unlock()
	if running == nil {
		return proc.Usage{CPU: cpu}
	}
	now := running.Sample()
	now.CPU += cpu
	return now
}

func (k *task) begin(r proc.Running) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.current = r
}

func (k *task) end(used proc.Usage) {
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
		switch step := step.(type) {
		case *syntax.Confirm:
			text, err := s.frame.OneLine(step.Text)
			if err != nil {
				return err
			}
			*asked = append(*asked, question{k.plan.Name(), text})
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

func notUTF8(what string, at diag.Place) *failure {
	return &failure{diag: diag.New(diag.NotUTF8, at, what)}
}
