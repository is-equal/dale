// Package plan says what a call will run: the tasks in order, their values, their programs and their
// questions. It starts nothing.
package plan

import (
	"slices"
	"strconv"
	"strings"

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
	// Questions has each confirm that this call can reach, in the order of the tasks.
	Questions []Question
	// MissingFile is the error of a known file of stdin that no program can read.
	MissingFile error
	// Pipe is the place that reads @pipe, or nil if no task of the call reads it.
	Pipe *PipeUse
	// MissingSecrets has the names of the secrets that are missing, only in a dry run. The names that depend on them have
	// no value, so nobody can run this plan.
	MissingSecrets []string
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
	// unreached tells whether a line above each needs that leads here surely ends its task.
	unreached bool
}

type Param struct {
	Name string
	// Value is only a stand-in if the param depends on a missing secret. Then the frame has no value for the name.
	Value value.Value
	Type  check.Type
}

// Group is one line needs.
type Group struct {
	Line     *syntax.Needs
	Parallel bool
	Tasks    []*Task
	// reached is false if a line above it surely ends its task, or if nothing reaches its task.
	reached bool
}

// Goal is what the person asked for.
type Goal struct {
	Task   *check.Task
	Params map[string]value.Value
	Args   []value.Value
	// DryRun asks for a plan that only a person reads, so a missing secret is no error.
	DryRun bool
	// standIns has the params that depend on a missing secret.
	standIns map[string]value.Value
}

const maxTasks = 1000

type builder struct {
	plan *Plan
	top  *eval.Frame
	seen map[string]*Task
}

// TellSecrets gives the screen each secret of the environment that a call of the task reaches.
func TellSecrets(world *eval.World, env system.Env, task *check.Task) {
	for _, one := range reachable(task) {
		world.TellSecrets(env, Needed(env, one))
	}
}

// Build puts the task and all that it needs in order.
func Build(world *eval.World, env system.Env, goal Goal) (*Plan, error) {
	reached := reachable(goal.Task)
	required, missingSecrets, err := checkVariables(env, reached, goal.DryRun)
	if err != nil {
		return nil, err
	}
	top, err := world.Top(env, required)
	if err != nil {
		return nil, err
	}
	b := &builder{plan: &Plan{World: world, MissingSecrets: missingSecrets}, top: top, seen: map[string]*Task{}}
	if _, err := b.add(goal, false); err != nil {
		return nil, err
	}
	b.plan.findQuestions()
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

// checkVariables also gives the secrets that are missing, if the plan is for a dry run. Otherwise they are an error.
func checkVariables(env system.Env, tasks []*check.Task, dryRun bool) (required map[string]bool, missingSecrets []string, err error) {
	required = map[string]bool{}
	for _, task := range tasks {
		for _, variable := range Needed(env, task) {
			required[variable.Name] = true
			isMissing := IsMissing(env, variable)
			if isMissing && dryRun && variable.Type.Secret {
				if !slices.Contains(missingSecrets, variable.Name) {
					missingSecrets = append(missingSecrets, variable.Name)
				}
				continue
			}
			if isMissing {
				return nil, nil, diagnostic.New(diagnostic.EnvMissing, diagnostic.Place{}, task.Decl.Name.Name, variable.Name)
			}
			if err := eval.CheckVariable(env, variable); err != nil {
				return nil, nil, err
			}
		}
	}
	return required, missingSecrets, nil
}

// Needed gives the variables that a task uses, and the ones that the default of a missing one reads.
func Needed(env system.Env, task *check.Task) []check.Variable {
	var needed []check.Variable
	seen := map[diagnostic.Place]bool{}
	var add func([]check.Variable)
	add = func(variables []check.Variable) {
		for _, variable := range variables {
			if seen[variable.Place] {
				continue
			}
			seen[variable.Place] = true
			needed = append(needed, variable)
			if isEmpty(env, variable) {
				add(variable.Reads)
			}
		}
	}
	add(task.Env)
	return needed
}

// IsMissing tells whether a variable has no value and no default.
func IsMissing(env system.Env, variable check.Variable) bool {
	return isEmpty(env, variable) && variable.Default == nil
}

func isEmpty(env system.Env, variable check.Variable) bool {
	text, _ := env.Lookup(variable.Name)
	return text == ""
}

func (b *builder) add(goal Goal, parallel bool) (*Task, error) {
	frame := b.top.Enter(goal.Args)
	task := &Task{Check: goal.Task, Frame: frame, Parallel: parallel}
	for _, line := range check.Header(goal.Task.Params, goal.Task.Decl.Env) {
		if line.Env != nil {
			if err := frame.Declare(line.Env); err != nil && !b.lacksSecret(err) {
				return nil, err
			}
			continue
		}
		v, err := b.bind(frame, *line.Param, goal)
		if err != nil {
			return nil, err
		}
		task.Params = append(task.Params, Param{line.Param.Name, v, line.Param.Type})
	}
	if known, ok := b.seen[task.key()]; ok {
		return known, nil
	}
	if len(b.seen) >= maxTasks {
		return nil, diagnostic.Make(diagnostic.TooBig, goal.Task.Decl.Name.At).WithMessage(diagnostic.Say("the plan is too big")).
			WithCause(diagnostic.Say("a call runs up to <count> tasks, and the same task with another value is another one", diagnostic.Count(maxTasks)))
	}
	b.seen[task.key()] = task // before its needs, so that the limit counts it
	for _, needs := range syntax.NeedsOf(goal.Task.Decl.Body.Steps) {
		group, err := b.group(task, needs, parallel)
		if err != nil {
			return nil, err
		}
		task.Needs = append(task.Needs, group)
	}
	b.plan.Tasks = append(b.plan.Tasks, task)
	task.Number = len(b.plan.Tasks)
	return task, nil
}

// lacksSecret tells whether a name has no value because of a missing secret. In a plan that runs, no secret is missing.
func (b *builder) lacksSecret(err error) bool {
	return len(b.plan.MissingSecrets) > 0 && eval.IsMissing(err)
}

// bind gives a param its value in the frame, or only a stand-in to the plan.
func (b *builder) bind(frame *eval.Frame, p check.Variable, goal Goal) (value.Value, error) {
	if standIn, ok := goal.standIns[p.Name]; ok {
		return standIn, nil
	}
	err := frame.Bind([]check.Variable{p}, goal.Params)
	if b.lacksSecret(err) {
		return value.NewSecret(p.Name, "${"+b.plan.World.Project.Written(p.Default)+"}"), nil
	}
	return frame.Local(p.Name), err
}

// standIn is for a param whose word depends on a missing secret. Its text says where the value comes from, so that the
// plan still puts two equal calls of a task together and keeps two different ones apart.
func standIn(caller *Task, p check.Variable, word syntax.Word) value.Value {
	parts := word.Parts
	if word.Spread != nil {
		parts = []syntax.Part{{Name: word.Spread}}
	}
	var sources []string
	for _, part := range parts {
		if v, err := caller.Frame.Join([]syntax.Part{part}); err == nil {
			sources = append(sources, strconv.Quote(v.Reveal()))
			continue
		}
		source := "${" + part.Name.Name + "}"
		if i := slices.IndexFunc(caller.Params, func(p Param) bool { return p.Name == part.Name.Name }); i >= 0 {
			source = caller.Params[i].Value.Reveal()
		}
		sources = append(sources, source)
	}
	return value.NewSecret(p.Name, strings.Join(sources, " "))
}

func (b *builder) group(caller *Task, needs *syntax.Needs, parallel bool) (Group, error) {
	group := Group{Line: needs, Parallel: needs.Parallel && len(needs.Calls) > 1}
	for _, call := range needs.Calls {
		task := b.plan.World.Project.Task(call.Task.Name)
		goal, err := b.goalOf(caller, task, call)
		if err != nil {
			return Group{}, err
		}
		needed, err := b.add(goal, parallel || group.Parallel)
		if err != nil {
			return Group{}, err
		}
		group.Tasks = append(group.Tasks, needed)
	}
	return group, nil
}

// goalOf reads what a line needs gives to the params of a task.
func (b *builder) goalOf(caller *Task, task *check.Task, call *syntax.Call) (Goal, error) {
	goal := Goal{Task: task, Params: map[string]value.Value{}, standIns: map[string]value.Value{}}
	for _, p := range task.Params {
		i := slices.IndexFunc(call.Args, func(a syntax.Argument) bool { return a.Name.Name == p.Name })
		if i < 0 {
			continue
		}
		word := call.Args[i].Value
		read, err := caller.Frame.Arguments([]check.Variable{p}, map[string]syntax.Word{p.Name: word})
		if b.lacksSecret(err) {
			goal.standIns[p.Name] = standIn(caller, p, word)
			continue
		}
		if err != nil {
			return Goal{}, err
		}
		goal.Params[p.Name] = read[p.Name]
	}
	return goal, nil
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

// Shown is a param as a line of dale writes it.
type Shown struct {
	Name  string
	Value diagnostic.Text
}

// Values gives the params in the form of the result line. A list repeats its name.
func (t *Task) Values() []Shown {
	var pairs []Shown
	for _, p := range t.Params {
		items := []value.Value{p.Value}
		if p.Value.Kind() == value.List {
			items = p.Value.Items()
		}
		for _, item := range items {
			pairs = append(pairs, Shown{p.Name, item.Text().Clear()})
		}
	}
	return pairs
}

// Label is the task with its values, such as deploy env=production.
func (t *Task) Label() diagnostic.Text {
	parts := []diagnostic.Text{diagnostic.FromFile(t.Name())}
	for _, pair := range t.Values() {
		parts = append(parts, diagnostic.Say("<name>=<value>", diagnostic.FromFile(pair.Name), pair.Value))
	}
	return diagnostic.Join(parts, " ")
}

// HasParallel tells whether two tasks can run at the same time.
func (p *Plan) HasParallel() bool {
	return slices.ContainsFunc(p.Tasks, func(t *Task) bool { return t.Parallel })
}

// preview gives the name its value, or none if the plan cannot know it.
func preview(project *check.Project, frame *eval.Frame, line *syntax.Assign) error {
	if !project.Known(line.Value) {
		frame.Forget(line.Name.Name)
		return nil
	}
	v, err := frame.Expr(line.Value, eval.NeverOver)
	if err == nil {
		err = frame.Assign(line, v)
	}
	if err != nil {
		frame.Forget(line.Name.Name)
	}
	return err
}

// previewEnv is preview for a line "env NAME = value".
func previewEnv(project *check.Project, frame *eval.Frame, line *syntax.EnvSet) error {
	if !project.Known(line.Value) {
		frame.Forget(line.Name.Name)
		return nil
	}
	v, err := frame.Expr(line.Value, eval.NeverOver)
	if err == nil {
		err = frame.SetEnv(line, v)
	}
	if err != nil {
		frame.Forget(line.Name.Name)
	}
	return err
}

// chosen gives the steps of the side of an if that runs. known is false if only a program can tell.
func chosen(project *check.Project, frame *eval.Frame, s *syntax.If) (steps []syntax.Step, known bool) {
	for _, branch := range s.Branches {
		yes, known := answer(project, frame, branch.Question)
		if !known {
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

// answer looks at Known first, because a question about a file reads the disk. One known part can decide an
// and or an or.
func answer(project *check.Project, frame *eval.Frame, q syntax.Question) (yes, known bool) {
	// The lines below answer a question that has no other inside.
	//exhaustive:ignore
	switch q := q.(type) {
	case *syntax.Not:
		yes, known = answer(project, frame, q.Question)
		return !yes, known
	case *syntax.Logic:
		decisive, all := q.Op == "or", true
		for _, part := range q.Parts {
			yes, known = answer(project, frame, part)
			if known && yes == decisive {
				return yes, true
			}
			all = all && known
		}
		return !decisive, all
	}
	if !project.Known(q) {
		return false, false
	}
	yes, err := frame.Question(q, eval.NeverOver)
	return yes, err == nil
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
