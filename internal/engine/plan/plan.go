// Package plan says what a call will run: the tasks in order, their values, their programs and their
// questions. It starts nothing.
package plan

import (
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/language/value"
	"github.com/is-equal/dale/internal/system"
)

// Plan has the tasks in the order in which they run. The last one is the task of the call.
type Plan struct {
	World *eval.World
	Tasks []*Task
	Uses  []Use
	// MissingFile is the error of a known file of stdin that does not exist.
	MissingFile error
	// Pipe is the place that reads @pipe, or nil if no task of the call reads it.
	Pipe *PipeUse
}

// Task is a task with its values. The same task with other values is another Task.
type Task struct {
	Check  *check.Task
	Number int
	Params []Param
	// Frame is ready for the first step.
	Frame *eval.Frame
	Needs []Group
	// Parallel tells whether other tasks can run at the same time.
	Parallel bool
	asks     []string
}

type Param struct {
	Name  string
	Value value.Value
	Type  check.Type
}

// Group is one line needs.
type Group struct {
	Parallel bool
	Tasks    []*Task
}

// Goal is what the person asked for.
type Goal struct {
	Task   *check.Task
	Params map[string]value.Value
	Args   []value.Value
}

const maxTasks = 1000

type builder struct {
	plan *Plan
	top  *eval.Frame
	seen map[string]*Task
}

// Build puts the task and all that it needs in order.
func Build(world *eval.World, env system.Env, goal Goal) (*Plan, error) {
	reached := reachable(goal.Task)
	required, err := checkVariables(env, reached)
	if err != nil {
		return nil, err
	}
	top, err := world.Top(env, required)
	if err != nil {
		return nil, err
	}
	b := &builder{plan: &Plan{World: world}, top: top, seen: map[string]*Task{}}
	if _, err := b.add(goal, false); err != nil {
		return nil, err
	}
	return b.plan, b.plan.walk()
}

// reachable gives the tasks that a task needs, and then the task.
func reachable(task *check.Task) []*check.Task {
	var found []*check.Task
	var visit func(*check.Task)
	visit = func(t *check.Task) {
		if slices.Contains(found, t) {
			return
		}
		for _, need := range t.Needs {
			visit(need)
		}
		found = append(found, t)
	}
	visit(task)
	return found
}

func checkVariables(env system.Env, tasks []*check.Task) (required map[string]bool, err error) {
	required = map[string]bool{}
	for _, task := range tasks {
		for _, variable := range task.Env {
			required[variable.Name] = true
			if IsMissing(env, variable) {
				return nil, diagnostic.New(diagnostic.EnvMissing, diagnostic.Place{}, task.Decl.Name.Name, variable.Name)
			}
			if err := eval.CheckVariable(env, variable); err != nil {
				return nil, err
			}
		}
	}
	return required, nil
}

// IsMissing tells whether a variable has no value and no default.
func IsMissing(env system.Env, variable check.Variable) bool {
	text, _ := env.Lookup(variable.Name)
	return text == "" && variable.Default == nil
}

func (b *builder) add(goal Goal, parallel bool) (*Task, error) {
	frame := b.top.Enter(goal.Args)
	if err := frame.Bind(goal.Task.Params, goal.Params); err != nil {
		return nil, err
	}
	for _, declared := range goal.Task.Decl.Env {
		if err := frame.Declare(declared); err != nil {
			return nil, err
		}
	}
	task := &Task{Check: goal.Task, Frame: frame, Parallel: parallel}
	for _, p := range goal.Task.Params {
		task.Params = append(task.Params, Param{p.Name, frame.Local(p.Name), p.Type})
	}
	if known, ok := b.seen[task.key()]; ok {
		return known, nil
	}
	if len(b.plan.Tasks) >= maxTasks {
		d := diagnostic.New(diagnostic.TooBig, goal.Task.Decl.Name.At)
		d.Message = "the plan is too big"
		return nil, d.Because("a call runs up to " + strconv.Itoa(maxTasks) + " tasks, and the same task with another value is another one")
	}
	for _, needs := range goal.Task.Decl.Needs {
		group, err := b.group(frame, needs, parallel)
		if err != nil {
			return nil, err
		}
		task.Needs = append(task.Needs, group)
	}
	task.asks = questions(b.plan.World.Project, frame.Clone(), goal.Task.Decl.Body.Steps, "asks")
	b.seen[task.key()] = task
	b.plan.Tasks = append(b.plan.Tasks, task)
	task.Number = len(b.plan.Tasks)
	return task, nil
}

func (b *builder) group(frame *eval.Frame, needs *syntax.Needs, parallel bool) (Group, error) {
	group := Group{Parallel: needs.Parallel && len(needs.Calls) > 1}
	for _, call := range needs.Calls {
		task := b.plan.World.Project.Task(call.Task.Name)
		given := map[string]syntax.Word{}
		for _, argument := range call.Args {
			given[argument.Name.Name] = argument.Value
		}
		params, err := frame.Arguments(task.Params, given)
		if err != nil {
			return Group{}, err
		}
		needed, err := b.add(Goal{Task: task, Params: params}, parallel || group.Parallel)
		if err != nil {
			return Group{}, err
		}
		group.Tasks = append(group.Tasks, needed)
	}
	return group, nil
}

// key tells two calls of the same task apart by the real values, so it never goes to a message.
func (t *Task) key() string {
	parts := []string{t.Name()}
	for _, p := range t.Params {
		parts = append(parts, strconv.Quote(p.Value.Reveal()))
		for _, item := range p.Value.Items() {
			parts = append(parts, "- "+strconv.Quote(item.Reveal()))
		}
	}
	return strings.Join(parts, " ")
}

func (t *Task) Name() string { return t.Check.Decl.Name.Name }

// Values gives the params in the form of the result line. A list repeats its name.
func (t *Task) Values() [][2]string {
	var pairs [][2]string
	for _, p := range t.Params {
		if p.Value.Kind() != value.List {
			pairs = append(pairs, [2]string{p.Name, p.Value.String()})
			continue
		}
		for _, item := range p.Value.Items() {
			pairs = append(pairs, [2]string{p.Name, item.String()})
		}
	}
	return pairs
}

// Label is the task with its values, such as deploy env=production.
func (t *Task) Label() string {
	parts := []string{t.Name()}
	for _, pair := range t.Values() {
		parts = append(parts, pair[0]+"="+quoted(pair[1]))
	}
	return strings.Join(parts, " ")
}

func quoted(text string) string {
	if text == "" || strings.ContainsFunc(text, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return diagnostic.Quoted(text)
	}
	return text
}

// Text is the list that --dry-run and the question show.
func (p *Plan) Text(withQuestions bool) string {
	width := len(strconv.Itoa(len(p.Tasks)))
	var lines []string
	for _, task := range p.Tasks {
		number := strconv.Itoa(task.Number)
		line := "  " + strings.Repeat(" ", width-len(number)) + number + "  " + task.Label()
		if withQuestions && len(task.asks) > 0 {
			line += "   " + strings.Join(task.asks, ", ")
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// HasConfirm tells whether one of the steps asks the person, also inside an if.
func HasConfirm(steps []syntax.Step) bool {
	return slices.ContainsFunc(steps, func(step syntax.Step) bool {
		switch s := step.(type) {
		case *syntax.Confirm:
			return true
		case *syntax.If:
			return slices.ContainsFunc(s.Branches, func(b syntax.Branch) bool { return HasConfirm(b.Body.Steps) }) ||
				s.Else != nil && HasConfirm(s.Else.Steps)
		}
		return false
	})
}

// questions says what a task asks, without running a line. The verb is "may ask" if only a program
// knows whether the question comes.
func questions(project *check.Project, frame *eval.Frame, steps []syntax.Step, verb string) []string {
	var found []string
	for i, step := range steps {
		if !HasConfirm(steps[i:]) {
			return found
		}
		switch s := step.(type) {
		case *syntax.Assign:
			_ = preview(project, frame, s) // walk gives the error
		case *syntax.Confirm:
			found = append(found, verb+" "+diagnostic.Quoted(frame.Preview(s.Text)))
		case *syntax.If:
			body, known := chosen(project, frame, s)
			if known {
				found = append(found, questions(project, frame, body, verb)...)
				continue
			}
			for _, body := range bodies(s) {
				found = append(found, questions(project, frame.Clone(), body, "may ask")...)
			}
		}
	}
	return found
}

// preview gives the name its value, or none if the plan cannot know it.
func preview(project *check.Project, frame *eval.Frame, line *syntax.Assign) error {
	if !project.Known(line.Value) {
		frame.Forget(line.Name.Name)
		return nil
	}
	v, err := frame.Expr(line.Value)
	if err == nil {
		err = frame.Assign(line, v)
	}
	if err != nil {
		frame.Forget(line.Name.Name)
	}
	return err
}

// chosen gives the steps of the side of an if that runs. known is false if only a program can tell.
func chosen(project *check.Project, frame *eval.Frame, s *syntax.If) (steps []syntax.Step, known bool) {
	for _, branch := range s.Branches {
		if !project.Known(branch.Question) {
			return nil, false
		}
		yes, err := frame.Question(branch.Question)
		if err != nil {
			return nil, false
		}
		if yes {
			return branch.Body.Steps, true
		}
	}
	if s.Else == nil {
		return nil, true
	}
	return s.Else.Steps, true
}

func bodies(s *syntax.If) [][]syntax.Step {
	var all [][]syntax.Step
	for _, branch := range s.Branches {
		all = append(all, branch.Body.Steps)
	}
	if s.Else != nil {
		all = append(all, s.Else.Steps)
	}
	return all
}
