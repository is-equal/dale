package plan

import (
	"errors"
	"reflect"
	"runtime"
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/language/value"
	"github.com/is-equal/dale/internal/system"
)

// Need says how much a task needs a program.
type Need int

const (
	Always    Need = iota
	MayNotRun      // only the run knows whether the step runs
	CanBeMade      // a program before this step can create its file
	InIf
	WithOnError
	Asked  // the task asks with program … exists
	Choice // it is one of the options of a value
)

// Use is one place that calls a program.
type Use struct {
	Program string
	Shown   diagnostic.Text // the program as a message writes it
	Need    Need
	Task    string
	Place   diagnostic.Place
	Choice  string // the value of a Choice
	Found   bool
	literal bool
	File    ProgramFile
}

// FileUse is one place that gives a program a known file of stdin that no program can read.
type FileUse struct {
	Path    string // the absolute one
	Task    string
	Problem diagnostic.Problem
	written string
}

// ProgramFile is the file of a program that dale cannot run. Its path is empty if dale found none.
type ProgramFile struct {
	Path   string
	System string // the value of @system
	// HasSecret tells whether a secret is in the path, so that no message shows it.
	HasSecret bool
	// NoFolder is the folder of the in, if it does not exist. It is empty for any other reason.
	NoFolder diagnostic.Text
}

// walk finds the programs of the plan and the known files of stdin that are missing. Its error is a
// known value that a line of the plan does not take.
func (p *Plan) walk() error {
	w := newWalker(p.World)
	w.plan = p
	w.visit(p.Tasks[len(p.Tasks)-1], situation{})
	p.Uses = w.settled()
	if len(w.files) > 0 {
		p.MissingFile = w.files[0].Problem
	}
	return w.wrongValue
}

// AllUses finds the programs of all the tasks of the files, whatever the values are, and the files of stdin that no
// program can read. It leaves out a file that a task asks about or that an earlier step can make.
func AllUses(world *eval.World, env system.Env) ([]Use, []FileUse, error) {
	top, err := world.Top(env, nil)
	if err != nil {
		return nil, nil, err
	}
	w := newWalker(world)
	w.onlyChecks = true
	for _, task := range world.Project.Tasks {
		w.walking, w.began = begin(nil, task.Decl.Name.Name), false
		frame := top.Enter(nil)
		frame.SetArgs(value.Value{})
		w.body(frame, task.Decl.Body.Steps, situation{})
	}
	files := slices.DeleteFunc(w.files, func(f FileUse) bool { return slices.Contains(w.askedFiles, f.Task+" "+f.written) })
	return w.settled(), files, w.wrongValue
}

// Require gives the error of the first program that must exist and does not. The name of a task is wrong in the file
// itself, so it is an error also in a step that may not run.
func Require(project *check.Project, uses []Use) error {
	for _, use := range uses {
		if use.Found {
			continue
		}
		if (use.Need == Always || use.Need == MayNotRun) && use.literal && use.Program != use.Task && project.Task(use.Program) != nil {
			return taskAsProgram(project, use)
		}
		if use.Need == Always {
			return NotInstalled(project, use, uses)
		}
	}
	return nil
}

// visit looks at a task once, at the first line needs that the call reaches, because that is when the task runs.
func (w *walker) visit(task *Task, now situation) {
	if w.visited[task] {
		return
	}
	if w.visited == nil {
		w.visited = map[*Task]bool{}
	}
	w.visited[task] = true
	if task.unreached {
		now = situation{need: InIf, unsure: true, chance: neverRuns}
	}
	caller := w.walking
	w.walking = begin(task, task.Name())
	w.body(task.Frame.Clone(), task.Check.Decl.Body.Steps, now)
	if err := w.plan.readPipe(task, w.pipes); err != nil && w.wrongValue == nil {
		w.wrongValue = err
	}
	w.walking = caller
}

// needs looks at the tasks that a line asks for, where the call reaches them. The check of the file looks at each task by
// itself, so there the line is only a program that can make a file.
func (w *walker) needs(line *syntax.Needs, now situation) {
	if w.current == nil {
		w.began = true
		return
	}
	group := w.current.Group(line)
	for _, task := range group.Tasks {
		if group.reached || task.unreached { // if not, another line starts this task
			w.visit(task, now)
		}
	}
}

// taskAsProgram says how to get what the other task does. A step can become a needs only if all the lines above it can come
// before a needs, and if the check then accepts the file.
func taskAsProgram(project *check.Project, use Use) diagnostic.Problem {
	d := diagnostic.New(diagnostic.TaskAsProgram, use.Place, use.Program)
	caller, called := project.Task(use.Task), project.Task(use.Program)
	args, ok := argumentsOfNeeds(caller.Decl.Body.Steps, use.Place)
	if isCycle := slices.Contains(reachable(called), caller); ok && !isCycle && called.Takes(args) {
		words := []string{"needs", use.Program}
		for _, arg := range args {
			words = append(words, arg.Name.Name+"="+arg.Value.Raw)
		}
		return d.WithSuggestion(diagnostic.FromFile(strings.Join(words, " ")))
	}
	return d.WithSuggestion(diagnostic.Text{}).
		WithCause(diagnostic.Say("needs asks for a task, but only before the steps. A step runs a program or a function")).
		WithNext(diagnostic.Say("put the steps of <task> in a function, and call the function here and in <task>", diagnostic.FromFile(use.Program)))
}

// argumentsOfNeeds gives the name=value of the first step that a needs cannot follow, if this step is at the place and a
// needs can take all that it has.
func argumentsOfNeeds(steps []syntax.Step, at diagnostic.Place) (args []syntax.Argument, ok bool) {
	first := slices.IndexFunc(steps, func(step syntax.Step) bool { return !syntax.Prepares(step) })
	if first < 0 {
		return nil, false
	}
	run, isRun := steps[first].(*syntax.Run)
	if !isRun || run.Words[0].At != at {
		return nil, false
	}
	// A comparison of all of it, because a needs would lose a setting in silence, also one that run gets later.
	if onlyWords := (syntax.Run{Node: run.Node, Command: syntax.Command{Words: run.Words}}); !reflect.DeepEqual(*run, onlyWords) {
		return nil, false
	}
	for _, word := range run.Words[1:] {
		argument, isArgument := word.Argument()
		if !isArgument || readsAny(argument.Value, steps[:first]) {
			return nil, false
		}
		args = append(args, argument)
	}
	return args, true
}

// readsAny tells whether a word reads a name that one of the steps gives.
func readsAny(word syntax.Word, steps []syntax.Step) bool {
	reads := func(name *syntax.Name) bool {
		return name != nil && has(steps, func(step syntax.Step) bool {
			changed := syntax.Changed(step)
			return changed != nil && changed.Name == name.Name
		})
	}
	return reads(word.Spread) || slices.ContainsFunc(word.Parts, func(part syntax.Part) bool { return reads(part.Name) })
}

// NotInstalled names the tasks that need a program.
func NotInstalled(project *check.Project, missing Use, uses []Use) diagnostic.Problem {
	var tasks []diagnostic.Text
	var file ProgramFile
	for _, use := range uses {
		if use.Program != missing.Program || use.Need != Always {
			continue
		}
		if !use.Found && file.Path == "" {
			file = use.File
		}
		if task := diagnostic.FromFile(use.Task); !slices.Contains(tasks, task) {
			tasks = append(tasks, task)
		}
	}
	d := CannotRun(project, missing.Shown, file, diagnostic.Place{})
	if project.Function(missing.Program) != nil {
		return d
	}
	return d.WithCause(Together(tasks, diagnostic.Say("uses it"), diagnostic.Say("use it")))
}

// CannotRun is the error of a program that LookPath did not find. LookPath still gives the file of a
// name with /, which is a file of the project and not something to install. If it exists, Windows does not start its
// extension, and another system needs the permission.
func CannotRun(project *check.Project, program diagnostic.Text, file ProgramFile, at diagnostic.Place) diagnostic.Problem {
	d := diagnostic.Make(diagnostic.NotInstalled, at, program).WithCause(diagnostic.Text{})
	if project.Function(program.String()) != nil {
		return d.WithCause(diagnostic.Say("<name> is a function, and a name in quotes or in ${ } is always a program", program)).
			WithSuggestion(diagnostic.Say("run <name>", program))
	}
	if file.NoFolder != (diagnostic.Text{}) {
		return diagnostic.Make(diagnostic.FolderMissing, at, file.NoFolder).WithCause(diagnostic.Text{}).WithSuggestion(diagnostic.Text{})
	}
	if file.Path == "" {
		return d
	}
	exists, err := system.Exists(file.Path)
	if err == nil && !exists {
		return diagnostic.Make(diagnostic.ProgramMissing, at, program).WithCause(diagnostic.Text{})
	}
	d.ID = diagnostic.CannotStart
	if err != nil {
		return d.WithMessage(diagnostic.Say("<program> cannot be read: <cause>", program, diagnostic.Reason(errors.Unwrap(err))))
	}
	if isFile, _ := system.FileExists(file.Path); !isFile {
		return d.WithMessage(diagnostic.Say("<program> is not a file", program))
	}
	if file.System == "windows" {
		return d.WithMessage(diagnostic.Say("<program> exists, but Windows cannot start this type of file", program)).
			WithNext(diagnostic.Say("write the program that reads the file before its path, as in run PROGRAM FILE"))
	}
	d = d.WithMessage(diagnostic.Say("<program> has no permission to run", program))
	word, ok := system.ShellWord(runtime.GOOS, system.FromHere(file.Path))
	if file.HasSecret || !ok {
		return d
	}
	return d.WithSuggestion(diagnostic.Say("chmod +x <file>", shownFile(word, program)))
}

// shownFile keeps the name that tasks.dale has in the path that dale found, because only the folder is from outside.
func shownFile(path string, program diagnostic.Text) diagnostic.Text {
	name := strings.TrimPrefix(program.Raw(), "./")
	folder, found := strings.CutSuffix(path, name)
	if !found {
		return diagnostic.InCommand(path)
	}
	end := len(program.Raw())
	return diagnostic.Concat(diagnostic.InCommand(folder), program.Slice(end-len(name), end))
}

// situation is what is around a step.
type situation struct {
	need   Need
	folder syntax.Expr
	frame  *eval.Frame // of the folder
	unsure bool        // an earlier step can end the function or the task
	chance chance
}

// maybe is the situation of a block that may not run.
func (now situation) maybe() situation {
	now.chance = max(now.chance, canRun)
	return now.within(MayNotRun)
}

// within gives the reason why a program can be missing, unless the situation has a more exact one than MayNotRun.
func (now situation) within(need Need) situation {
	if now.need == Always || now.need == MayNotRun {
		now.need = need
	}
	return now
}

// demands tells whether dale needs the files and the values of the step before the start. A program by its name needs
// only Always, because to stop in the middle of a task costs more than to ask for a program that it normally uses.
func (now situation) demands() bool { return now.need == Always && !now.unsure }

// place is where dale searches a program. Most tasks call the same few ones, so the walker searches each once.
type place struct{ folder, name, path, extensions string }

type located struct {
	file  string
	found bool
}

func (w *walker) lookPath(env system.Env, folder, name string) (string, bool) {
	at := place{folder: folder, name: name}
	at.path, _ = env.Lookup("PATH")
	at.extensions, _ = env.Lookup("PATHEXT")
	known, ok := w.programs[at]
	if !ok {
		known.file, known.found = env.LookPath(folder, name)
		if w.programs == nil {
			w.programs = map[place]located{}
		}
		w.programs[at] = known
	}
	return known.file, known.found
}

type walker struct {
	world *eval.World
	plan  *Plan // nil in the check of the file
	walking
	visited    map[*Task]bool
	programs   map[place]located
	uses       []Use
	asked      []string
	files      []FileUse
	askedFiles []string // each one as the file writes it
	began      bool     // a program runs before this step, and it can make a file
	wrongValue error    // the first one
	seen       map[Use]bool
	fails      map[*check.Function]bool // the answers of functionCanFail
	// onlyChecks is for --check. It runs nothing, so it looks at each value and file also in a block that may not run.
	onlyChecks bool
}

// walking is the task that the walker looks at now.
type walking struct {
	current *Task // nil in the check of the file
	task    string
	// visits counts the steps of the task. After maxVisits, the walker looks at each function and at
	// each for only once more, without its values, because functions that call others twice double it.
	visits int
	brief  map[*check.Function]bool
	pipes  []PipeUse
	exits  []func(all []syntax.Step) // the on exit of the task or of the function, which takes all its steps
}

func begin(task *Task, name string) walking {
	return walking{current: task, task: name, brief: map[*check.Function]bool{}}
}

const maxVisits = 20_000

func newWalker(world *eval.World) *walker {
	return &walker{world: world, fails: map[*check.Function]bool{}}
}

func (w *walker) isTired() bool { return w.visits > maxVisits }

func (w *walker) add(use Use) {
	if w.seen[use] {
		return
	}
	if w.seen == nil {
		w.seen = map[Use]bool{}
	}
	w.seen[use] = true
	w.uses = append(w.uses, use)
}

// settled marks the programs that a task asks about, because the question can come after the call.
func (w *walker) settled() []Use {
	for i, use := range w.uses {
		if slices.Contains(w.asked, use.Task+" "+use.Program) {
			w.uses[i].Need = Asked
		}
	}
	return w.uses
}

// body looks at the steps of a task or of a function. It looks at each on exit after the other steps, from the last to
// the first, because that is when they run.
func (w *walker) body(frame *eval.Frame, steps []syntax.Step, now situation) {
	around := w.exits
	w.exits = nil
	w.steps(frame, steps, now)
	for _, exit := range slices.Backward(w.exits) {
		exit(steps)
	}
	w.exits = around
}

func (w *walker) steps(frame *eval.Frame, steps []syntax.Step, now situation) {
	for _, step := range steps {
		if exit, ok := step.(*syntax.OnExit); ok {
			atExit := frame.Clone()
			w.exits = append(w.exits, func(all []syntax.Step) {
				forgetChanges(atExit, all) // a line below it can change them before it runs
				w.steps(atExit, exit.Body.Steps, now)
			})
			continue
		}
		w.step(frame, step, now)
		now.unsure = now.unsure || canReturn([]syntax.Step{step}) || w.canFail([]syntax.Step{step})
		if now.chance == runs && canReturn([]syntax.Step{step}) {
			now.chance = canRun
		}
	}
}

// canFail tells whether one of the steps, also inside a block or a function, has a fail that no on error handles.
func (w *walker) canFail(steps []syntax.Step) bool {
	return has(steps, func(step syntax.Step) bool {
		return syntax.Ends(step) == syntax.EndOfTask || slices.ContainsFunc(unhandled(step), func(c *syntax.Command) bool {
			call := w.world.Project.CallOf(c)
			return call != nil && w.functionCanFail(call.Function)
		})
	})
}

// functionCanFail looks at each function once, because functions that call others twice double the work.
func (w *walker) functionCanFail(f *check.Function) bool {
	fails, known := w.fails[f]
	if !known {
		fails = w.canFail(f.Decl.Body.Steps)
		w.fails[f] = fails
	}
	return fails
}

// unhandled gives the commands of a step without an on error.
func unhandled(step syntax.Step) []*syntax.Command {
	// Only these steps can have an on error.
	//exhaustive:ignore
	switch s := step.(type) {
	case *syntax.Run:
		if s.OnError != nil {
			return nil
		}
	case *syntax.Check:
		if s.OnError != nil {
			return nil
		}
	}
	return check.CommandsOf(step)
}

func canReturn(steps []syntax.Step) bool {
	return has(steps, func(step syntax.Step) bool { return syntax.Ends(step) == syntax.EndOfFunction })
}

// has looks for a step, also inside the blocks. It leaves out an on exit, because it runs at the end and does not
// stop or change the steps below it.
func has(steps []syntax.Step, wanted func(syntax.Step) bool) bool {
	return slices.ContainsFunc(steps, func(step syntax.Step) bool {
		if _, atEnd := step.(*syntax.OnExit); atEnd {
			return false
		}
		inside := func(block *syntax.Block) bool { return has(block.Steps, wanted) }
		return wanted(step) || slices.ContainsFunc(syntax.Blocks(step), inside)
	})
}

func (w *walker) refuse(err error, now situation) {
	refuses := now.demands() || w.onlyChecks && now.need == MayNotRun && !now.unsure
	if err != nil && w.wrongValue == nil && refuses && !eval.IsMissing(err) {
		w.wrongValue = err
	}
}

func (w *walker) step(frame *eval.Frame, step syntax.Step, now situation) {
	w.visits++
	w.pipe(step, now)
	project := w.world.Project
	switch s := step.(type) {
	case *syntax.Assign:
		w.value(frame, s.Value, now)
		w.refuse(preview(project, frame, s), now)
	case *syntax.EnvSet:
		w.value(frame, s.Value, now)
		w.refuse(previewEnv(project, frame, s), now)
	case *syntax.Run:
		w.attempt(frame, &s.Command, s.Stdin, s.OnError, now)
		if s.OnError == nil {
			w.block(frame, s.Then, now)
			return
		}
		w.block(frame, s.Then, now.maybe())
		if s.Then != nil && !endsAll(s.OnError.Steps) {
			forgetChanges(frame, s.Then.Steps)
		}
		forgetSides(frame, [][]syntax.Step{s.OnError.Steps})
	case *syntax.Check:
		w.attempt(frame, &s.Command, s.Stdin, s.OnError, now)
		if s.OnError != nil {
			forgetSides(frame, [][]syntax.Step{s.OnError.Steps})
		}
	case *syntax.In:
		now.folder, now.frame = s.Folder, frame.Clone()
		w.steps(frame, s.Body.Steps, now)
	case *syntax.If:
		w.choose(frame, s, now)
	case *syntax.For:
		w.repeat(frame, s, now)
	case *syntax.Return:
		w.value(frame, s.Value, now)
	case *syntax.Action:
		w.action(frame, s)
	case *syntax.Needs:
		w.needs(s, now)
	case *syntax.Print, *syntax.Confirm, *syntax.Fail:
	default:
		w.meetUnknown(step)
	}
}

func (w *walker) action(frame *eval.Frame, a *syntax.Action) {
	if a.Form != syntax.ListAdd {
		w.meetUnknown(a)
		return
	}
	// A list without one of its items would look shorter than it is.
	if !w.world.Project.Known(a.Argument) || frame.Add(a, eval.NeverOver) != nil {
		frame.Forget(a.Subject.(*syntax.Name).Name)
	}
}

// meetUnknown refuses the plan also if the step is in an if or after a return, unlike refuse.
func (w *walker) meetUnknown(step syntax.Step) {
	if w.wrongValue == nil {
		w.wrongValue = UnknownStep(step)
	}
}

// UnknownStep is the error of a step that a part of dale forgot. The person approves the plan, so a step
// never stays out of it in silence.
func UnknownStep(step syntax.Step) diagnostic.Problem {
	if decl, ok := step.(*syntax.EnvDecl); ok {
		return check.EnvInBlock(decl)
	}
	return diagnostic.New(diagnostic.UnknownStep, step.Place())
}

// attempt looks at a command and at what runs if it fails.
func (w *walker) attempt(frame *eval.Frame, c *syntax.Command, in *syntax.Stdin, onError *syntax.Block, now situation) {
	inside := now
	if onError != nil {
		inside = now.within(WithOnError)
	}
	w.stdin(frame, in, inside)
	w.command(frame, c, inside)
	if onError != nil {
		w.steps(frame.Clone(), onError.Steps, now.maybe())
	}
}

func (w *walker) block(frame *eval.Frame, block *syntax.Block, now situation) {
	if block != nil {
		w.steps(frame, block.Steps, now)
	}
}

// choose looks at every side of an if. Only the side that runs can change the names after it.
func (w *walker) choose(frame *eval.Frame, s *syntax.If, now situation) {
	for _, branch := range s.Branches {
		w.question(branch.Question)
	}
	running, known := chosen(w.world.Project, frame, s)
	inside := now.within(InIf)
	other := inside.maybe()
	if known {
		other.chance = neverRuns
	}
	for _, body := range bodies(s) {
		if known && sameSteps(body, running) {
			w.steps(frame, body, inside)
			continue
		}
		w.steps(frame.Clone(), body, other)
	}
	if !known {
		forgetSides(frame, bodies(s))
	}
}

// forgetSides takes the value out of each name that a block changes, because the plan does not know whether it runs. The
// frame, and not only the check, has to know it: a function gets the variables of the frame, and --check has no answer for
// an if about a param. A block that ends the steps changes nothing below it.
func forgetSides(frame *eval.Frame, sides [][]syntax.Step) {
	for _, side := range sides {
		if !endsAll(side) {
			forgetChanges(frame, side)
		}
	}
}

// endsAll tells whether the steps surely end the task or the function.
func endsAll(steps []syntax.Step) bool {
	if len(steps) == 0 {
		return false
	}
	end := syntax.Ends(steps[len(steps)-1])
	return end == syntax.EndOfTask || end == syntax.EndOfFunction
}

func sameSteps(a, b []syntax.Step) bool { return len(a) > 0 && len(b) > 0 && a[0] == b[0] }

func (w *walker) repeat(frame *eval.Frame, s *syntax.For, now situation) {
	var items value.Value
	var err error
	known := w.world.Project.Known(s.Items)
	if known {
		items, err = frame.Expr(s.Items, eval.NeverOver)
	}
	if !known || err != nil {
		forgetChanges(frame, s.Body.Steps) // an earlier item can have changed them
		frame.Forget(s.Name.Name)
		w.steps(frame, s.Body.Steps, now.maybe())
		forgetChanges(frame, s.Body.Steps)
		return
	}
	for _, item := range items.Items() {
		if w.isTired() {
			frame.Forget(s.Name.Name)
			w.steps(frame, s.Body.Steps, now)
			return
		}
		frame.Set(s.Name.Name, item)
		w.steps(frame, s.Body.Steps, now)
	}
}

// value looks for a run and for program … exists in the right side of a line.
func (w *walker) value(frame *eval.Frame, e syntax.Expr, now situation) {
	// No other value names a program.
	//exhaustive:ignore
	switch e := e.(type) {
	case *syntax.Capture:
		w.command(frame, &e.Command, now)
	case *syntax.Action:
		w.ask(e)
	case *syntax.Conditional:
		w.question(e.Question)
	}
}

func (w *walker) question(q syntax.Question) {
	// A comparison, such as program … exists is yes, does not count as asking.
	//exhaustive:ignore
	switch q := q.(type) {
	case *syntax.Logic:
		for _, part := range q.Parts {
			w.question(part)
		}
	case *syntax.Not:
		w.question(q.Question)
	case *syntax.Asked:
		if action, ok := q.Value.(*syntax.Action); ok {
			w.ask(action)
		}
	}
}

func (w *walker) ask(a *syntax.Action) {
	if a.Form == syntax.FileExists {
		w.askedFiles = append(w.askedFiles, w.task+" "+w.world.Project.Written(a.Subject))
		return
	}
	name, ok := a.Subject.(*syntax.Text)
	if !ok || a.Form != syntax.ProgramExists && a.Form != syntax.ProgramPath || len(name.Parts) != 1 {
		return
	}
	w.asked = append(w.asked, w.task+" "+name.Parts[0].Text)
}

func (w *walker) command(frame *eval.Frame, c *syntax.Command, now situation) {
	project := w.world.Project
	if call := project.CallOf(c); call != nil {
		if w.isTired() && w.brief[call.Function] {
			return
		}
		w.brief[call.Function] = w.isTired()
		w.body(w.enter(frame, call, now), call.Function.Decl.Body.Steps, situation{need: now.need, unsure: now.unsure, chance: now.chance})
		return
	}
	canBeMade := w.began
	w.began = true
	first := c.Words[0]
	if !project.KnownWord(first) {
		return
	}
	words, err := frame.Words([]syntax.Word{first})
	if eval.IsMissing(err) {
		w.choices(frame, first)
		return
	}
	if err != nil || len(words) == 0 {
		return
	}
	if w.wrongValue == nil && now.chance != neverRuns && check.ShellHides(w.texts(frame, c.Words)) {
		w.wrongValue = diagnostic.New(diagnostic.ShellCommand, first.At)
	}
	folder, written, known := w.folder(frame, c, now)
	isPath := strings.Contains(words[0].Reveal(), "/")
	if !known && isPath {
		return
	}
	// A program with a path is a file of the project, so the task can ask about it or make it.
	if isPath && now.unsure {
		now = now.within(MayNotRun)
	}
	if isPath && canBeMade {
		now = now.within(CanBeMade)
	}
	file, found := w.lookPath(frame.Env, folder, words[0].Reveal())
	literal := len(first.Parts) == 1 && first.Parts[0].Name == nil
	noFolder := diagnostic.Text{}
	if isPath && !found {
		if exists, err := system.FolderExists(folder); err == nil && !exists {
			noFolder = written.Text()
		}
	}
	w.add(Use{
		Program: words[0].String(), Shown: words[0].Text(), Need: now.need, Task: w.task, Place: first.At, Found: found, literal: literal,
		File: ProgramFile{Path: file, System: w.world.System.Name, HasSecret: written.HasSecret() || words[0].HasSecret(), NoFolder: noFolder},
	})
}

// texts gives the words of a command as far as the plan knows them.
func (w *walker) texts(frame *eval.Frame, words []syntax.Word) []string {
	var texts []string
	for _, word := range words {
		values, err := frame.Words([]syntax.Word{word})
		if err != nil || !w.world.Project.KnownWord(word) {
			texts = append(texts, check.ShellText(word))
			continue
		}
		for _, v := range values {
			texts = append(texts, v.Reveal())
		}
	}
	return texts
}

// enter gives the frame of a function. A param that gets an unknown value has none, and so has @args.
func (w *walker) enter(frame *eval.Frame, call *check.Call, now situation) *eval.Frame {
	inside := frame.Enter(nil)
	inside.SetArgs(w.args(frame, call.Rest))
	given := map[string]value.Value{}
	unknown := []string{}
	for _, p := range call.Function.Params {
		word, ok := call.Args[p.Name]
		if !ok {
			continue
		}
		values, err := frame.Arguments([]check.Variable{p}, map[string]syntax.Word{p.Name: word})
		known := w.world.Project.KnownWord(word)
		if known {
			w.refuse(err, now)
		}
		if err != nil || w.isTired() || !known {
			unknown = append(unknown, p.Name)
			continue
		}
		given[p.Name] = values[p.Name]
	}
	for _, line := range check.Header(call.Function.Params, call.Function.Decl.Env) {
		if line.Env != nil {
			// A wrong default stops only the call: a step above it can change what the default reads, also one in an if.
			_ = inside.Declare(line.Env)
			continue
		}
		_ = inside.Bind([]check.Variable{*line.Param}, given)
		if slices.Contains(unknown, line.Param.Name) {
			inside.Forget(line.Param.Name)
		}
	}
	return inside
}

// args gives no value if the plan does not know one of the words.
func (w *walker) args(frame *eval.Frame, rest []syntax.Word) value.Value {
	if w.isTired() || !allKnown(w.world.Project, rest) {
		return value.Value{}
	}
	words, err := frame.Words(rest)
	if err != nil {
		return value.Value{}
	}
	return value.NewList(words...)
}

func allKnown(project *check.Project, words []syntax.Word) bool {
	return !slices.ContainsFunc(words, func(word syntax.Word) bool { return !project.KnownWord(word) })
}

// choices is for run ${tool} when only the options of tool are known, as in --check.
func (w *walker) choices(frame *eval.Frame, word syntax.Word) {
	if len(word.Parts) != 1 || word.Parts[0].Name == nil {
		return
	}
	name := word.Parts[0].Name
	for _, option := range w.world.Project.MeaningOf(name).Type.Options {
		_, found := w.lookPath(frame.Env, w.world.Root, option)
		w.add(Use{
			Program: option, Shown: diagnostic.FromFile(option), Need: Choice, Task: w.task, Place: word.At, Choice: name.Name, Found: found,
		})
	}
}

// folder gives where a command runs, and the value of its in. Without an in, it is the root and an empty value.
func (w *walker) folder(frame *eval.Frame, c *syntax.Command, now situation) (path string, written value.Value, known bool) {
	folder := c.Folder
	if folder == nil {
		folder, frame = now.folder, now.frame
	}
	if folder == nil {
		return w.world.Root, value.Value{}, true
	}
	if !w.world.Project.Known(folder) {
		return w.world.Root, value.Value{}, false
	}
	v, err := frame.Expr(folder, eval.NeverOver)
	if err != nil || v.Reveal() == "" {
		return w.world.Root, value.Value{}, false
	}
	return frame.Path(v), v, true
}

func (w *walker) stdin(frame *eval.Frame, in *syntax.Stdin, now situation) {
	if in == nil || !in.File || w.began || !w.world.Project.Known(in.Value) {
		return
	}
	if !w.onlyChecks && !now.demands() {
		return
	}
	v, err := frame.Expr(in.Value, eval.NeverOver)
	if err != nil {
		return
	}
	path := frame.Path(v)
	file, err := system.OpenToRead(path)
	if err != nil {
		w.files = append(w.files, FileUse{
			Path: path, Task: w.task, Problem: frame.ExplainPath(err, v.Text(), in.Value.Place()), written: w.world.Project.Written(in.Value),
		})
		return
	}
	file.Close()
}
