package plan

import (
	"errors"
	"slices"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/language/value"
)

// Question is a confirm that the call can reach. The run asks at its line each one that is not here, so a mistake of the
// plan can only ask too much.
type Question struct {
	Task *Task
	Step *syntax.Confirm
	moment
	// Frame has the values for the text. A name that only the run knows is not in it.
	Frame *eval.Frame
}

// moment is what the plan knows about a line.
type moment struct {
	// AtStart tells whether the plan knows everything above the line, so that dale can ask before the first task.
	AtStart bool
	// Sure tells whether the line runs, unless something fails before it.
	Sure bool
}

// asker reads the lines in the order in which they run. Besides the questions, it finds the tasks and the needs that the
// call never reaches. A mistake there leaves a task out of --dry-run, or asks for its programs too late.
type asker struct {
	plan *Plan
	// seen has only the tasks that the call can reach. A line that surely ends its task can come before a needs.
	seen  map[*Task]moment
	found map[*Task][]Question
	task  *Task
}

func (p *Plan) findQuestions() {
	a := &asker{plan: p, seen: map[*Task]moment{}, found: map[*Task][]Question{}}
	a.visit(p.Tasks[len(p.Tasks)-1], moment{AtStart: true, Sure: true})
	for _, task := range p.Tasks {
		p.Questions = append(p.Questions, a.found[task]...)
		_, reached := a.seen[task]
		task.unreached = !reached
	}
}

// visit joins the moments of a task that several others need. Any of them can be the one that starts it, so the plan must
// know everything above each of them, and one that runs for sure is enough.
func (a *asker) visit(task *Task, now moment) {
	if before, seen := a.seen[task]; seen {
		now = moment{now.AtStart && before.AtStart, now.Sure || before.Sure}
		if now == before {
			return
		}
	}
	a.seen[task], a.found[task] = now, nil
	caller := a.task
	a.task = task
	a.steps(task.Frame.Clone(), task.Check.Decl.Body.Steps, &now)
	a.task = caller
}

// steps tells whether the task ends in one of the steps. It changes now after each line that only the run knows.
func (a *asker) steps(frame *eval.Frame, steps []syntax.Step, now *moment) (ends bool) {
	return slices.ContainsFunc(steps, func(step syntax.Step) bool { return a.step(frame, step, now) })
}

func (a *asker) step(frame *eval.Frame, step syntax.Step, now *moment) (ends bool) {
	project := a.plan.World.Project
	// Every other line can show or change something, so a question below it waits for its turn.
	//exhaustive:ignore
	switch s := step.(type) {
	case *syntax.Needs:
		group := a.task.Group(s)
		group.reached = true
		for _, needed := range group.Tasks {
			a.visit(needed, *now)
		}
		return false
	case *syntax.Confirm:
		a.found[a.task] = append(a.found[a.task], Question{Task: a.task, Step: s, moment: *now, Frame: frame.Clone()})
		return false
	case *syntax.Assign:
		if err := preview(project, frame, s); err == nil && project.Known(s.Value) {
			return false
		}
	case *syntax.EnvSet:
		if err := previewEnv(project, frame, s); err == nil && project.Known(s.Value) {
			return false
		}
	case *syntax.If:
		if side, known := chosen(project, frame, s); known {
			return a.steps(frame, side, now)
		}
	case *syntax.Fail, *syntax.Return:
		return true
	}
	now.AtStart = false
	a.blocks(frame, step, *now)
	now.Sure = now.Sure && !canReturn([]syntax.Step{step})
	forgetChanges(frame, []syntax.Step{step})
	return false
}

// blocks looks for the questions inside a line that only the run knows.
func (a *asker) blocks(frame *eval.Frame, step syntax.Step, now moment) {
	// The blocks of the other steps may not run.
	//exhaustive:ignore
	switch s := step.(type) {
	case *syntax.In:
	case *syntax.Run:
		now.Sure = now.Sure && s.OnError == nil
	case *syntax.For:
		items, err := a.known(frame, s.Items)
		now.Sure = now.Sure && err == nil && len(items.Items()) > 0
	default:
		now.Sure = false
	}
	for _, block := range syntax.Blocks(step) {
		inside, here := frame.Clone(), now
		forgetChanges(inside, []syntax.Step{step})
		a.steps(inside, block.Steps, &here)
	}
}

var errUnknown = errors.New("only the run knows the value")

func (a *asker) known(frame *eval.Frame, e syntax.Expr) (value.Value, error) {
	if !a.plan.World.Project.Known(e) {
		return value.Value{}, errUnknown
	}
	return frame.Expr(e, eval.NeverOver)
}

// QuestionText is the text of a question, with ${name} for a value that only the run gives.
func (p *Plan) QuestionText(q Question) diagnostic.Text {
	s := &shower{world: p.World}
	return s.text(q.Frame, q.Step.Text.Parts).OneLine()
}

// Group gives the tasks of one line needs.
func (t *Task) Group(line *syntax.Needs) *Group {
	return &t.Needs[slices.IndexFunc(t.Needs, func(g Group) bool { return g.Line == line })]
}
