package plan

import (
	"errors"
	"slices"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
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
	// Sure tells whether the line runs, unless something fails before it and ends the call.
	Sure bool
	// Handled tells whether the task goes on after a failure of an earlier line, because of an on error around a call. A step
	// that can fail then makes the lines below it unsure.
	Handled bool
	// waits tells whether no call can bring the line to the start, whatever its values are.
	waits bool
}

// below changes the moment for the lines below a step.
func (m *moment) below(step outcome) { m.Sure = m.Sure && !(m.Handled && step.fails) }

// asker reads the lines in the order in which they run. Besides the questions, it finds the tasks and the needs that the
// call never reaches. A mistake there leaves a task out of --dry-run, or asks for its programs too late.
type asker struct {
	plan *Plan
	// seen has only the tasks that the call can reach. A line that surely ends its task can come before a needs.
	seen  map[*Task]moment
	found map[*Task][]Question
	// lacks has the variables that a line of the task surely needs.
	lacks map[*Task][]lacking
	// visits counts the steps of all the tasks.
	visits int
	// shown is the one of follower.
	shown int
}

func newAsker(p *Plan) *asker {
	return &asker{plan: p, seen: map[*Task]moment{}, found: map[*Task][]Question{}, lacks: map[*Task][]lacking{}}
}

// look follows the call once before the run. Its error is a variable that a line surely needs, because an error before the
// first step costs less. If only the run knows whether the line runs, the task stops there.
func (p *Plan) look(headers map[*check.Task][]lacking, dryRun bool) error {
	a := newAsker(p)
	a.visit(p.Tasks[len(p.Tasks)-1], moment{AtStart: true, Sure: true})
	for _, task := range p.Tasks {
		_, reached := a.seen[task]
		task.unreached = !reached
	}
	p.sort()
	for _, task := range p.Tasks {
		p.Questions = append(p.Questions, a.found[task]...)
		if task.unreached {
			continue
		}
		for _, one := range slices.Concat(headers[task.Check], a.lacks[task]) {
			if err := p.demand(task, one, dryRun); err != nil {
				return err
			}
		}
		if task.wrong != nil {
			return task.wrong
		}
	}
	return nil
}

// demand gives no error for a missing secret in a dry run, which only names it.
func (p *Plan) demand(task *Task, one lacking, dryRun bool) error {
	switch {
	case one.err != nil:
		return one.err
	case !dryRun || !one.Type.Secret:
		return MissingVariable(diagnostic.Place{}, task.Name(), one.Name)
	case !slices.Contains(p.MissingSecrets, one.Name):
		p.MissingSecrets = append(p.MissingSecrets, one.Name)
	}
	return nil
}

// visit joins the moments of a task that several others need. Any of them can be the one that starts it, so the plan must
// know everything above each of them, and one that runs for sure is enough.
func (a *asker) visit(task *Task, now moment) {
	if before, seen := a.seen[task]; seen {
		now = moment{AtStart: now.AtStart && before.AtStart, Sure: now.Sure || before.Sure, waits: now.waits || before.waits}
		if now == before {
			return
		}
	}
	a.seen[task], task.start, task.failsAfter = now, now, nil
	a.found[task], a.lacks[task] = nil, nil
	task.visitsBefore = a.visits
	f := newFollower(a.plan.World, task, &a.shown)
	f.silent, f.reached = true, a.plan.reached
	counted := f.visits
	count := func() { a.visits, counted = a.visits+f.visits-counted, f.visits }
	f.asks = func(frame *eval.Frame, step *syntax.Confirm, now moment) {
		a.found[task] = append(a.found[task], Question{Task: task, Step: step, moment: now, Frame: frame.Clone()})
	}
	f.needs = func(step *syntax.Needs, now moment) {
		group := task.Group(step)
		group.Reached = true
		count()
		for _, needed := range group.Tasks {
			a.visit(needed, now)
		}
	}
	f.lacks = func(one lack, now moment) {
		if now.Sure && !eval.IsGiven(one.err) {
			variable := lacking{Variable: check.Variable{Name: one.decl.Name.Name, Type: a.plan.World.Project.MeaningOf(&one.decl.Name).Type}, err: one.err}
			if eval.IsMissing(one.err) {
				variable.err = nil
			} else if d, ok := errors.AsType[diagnostic.Problem](one.err); ok && d.Place == (diagnostic.Place{}) {
				d.Place = one.at
				variable.err = d
			}
			a.lacks[task] = append(a.lacks[task], variable)
		}
	}
	result := f.follow(now)
	task.fails = result.ends && !result.returns
	count()
}

// callCanTell tells whether the values of a call can be enough to know all that a line does. The check of the file has no
// call, so there such a line is unknown too.
func callCanTell(project *check.Project, step syntax.Step) bool {
	// Every other line shows or changes something in each call.
	//exhaustive:ignore
	switch s := step.(type) {
	case *syntax.Assign:
		return project.Known(s.Value)
	case *syntax.EnvSet:
		return project.Known(s.Value)
	case *syntax.If:
		return callCanAnswer(project, s.Branches[0].Question)
	}
	return false
}

// callCanAnswer is true if one part of the question is known, because one part can decide an and or an or.
func callCanAnswer(project *check.Project, q syntax.Question) bool {
	// The last line answers for a question that has no other inside.
	//exhaustive:ignore
	switch q := q.(type) {
	case *syntax.Not:
		return callCanAnswer(project, q.Question)
	case *syntax.Logic:
		return slices.ContainsFunc(q.Parts, func(part syntax.Question) bool { return callCanAnswer(project, part) })
	}
	return project.Known(q)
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
