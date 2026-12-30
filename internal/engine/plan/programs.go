package plan

import (
	"errors"
	"path/filepath"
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
	// From is the folder where a program with a path starts, as a message writes it. It is empty in the project folder and
	// for a name that the PATH finds.
	From diagnostic.Text
	from string // the real one, because two ins can write one folder in two ways, as "." and "web/.."
}

// Same tells whether two uses run the same program. A path starts from the folder of its in, so ./tool in two folders is two
// programs.
func (u Use) Same(other Use) bool { return u.Program == other.Program && u.from == other.from }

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
	// isFile tells whether NoFolder is a file.
	isFile bool
	// Folder is the folder of the in, for a program with a path that is not there. It is empty in the project folder.
	Folder diagnostic.Text
	// in is the place of that in.
	in diagnostic.Place
	// Moved is the word that finds the program, or the folder of the in, if it is only where dale 0.1.1 looked for it.
	Moved diagnostic.Text
}

// walk finds the programs of the plan and the known files of stdin that are missing. Its error is a
// known value that a line of the plan does not take.
func (p *Plan) walk() error {
	w := newWalker(p.World)
	w.plan = p
	w.visit(p.Tasks[len(p.Tasks)-1], situation{})
	p.Uses, p.Moved = w.settled(), w.moved
	if len(w.files) > 0 {
		p.MissingFile = w.files[0].Problem
	}
	return w.wrongValue
}

// Found is what the check of the file finds on this computer.
type Found struct {
	Uses []Use
	// Files has the files of stdin that no program can read. It leaves out a file that a task asks about or that an earlier
	// step can make.
	// The folder of an in is here too.
	Files []FileUse
	// Paths has a warning for each path that exists as the other kind, or that starts in another folder than before.
	Paths []diagnostic.Problem
}

// AllUses looks at all the tasks of the files, whatever the values are.
func AllUses(world *eval.World, env system.Env) (Found, error) {
	top, _, err := world.Top(env)
	if err != nil {
		return Found{}, err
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
	uses := w.settled()
	// All the tasks that use a folder stay, because the warning names them.
	folders := slices.DeleteFunc(w.folders, func(f FileUse) bool { return isSaid(f.Problem.Place, uses, files) })
	files = append(files, folders...)
	return Found{uses, files, append(w.kinds.warnings(), w.notSaid(uses, files)...)}, w.wrongValue
}

// Require gives the error of the first program that must exist and does not. A task in the place of a program comes first,
// because it is wrong in the file itself.
func Require(project *check.Project, uses []Use) error {
	if err := NoTaskAsProgram(project, uses); err != nil {
		return err
	}
	for _, use := range uses {
		if !use.Found && use.Need == Always {
			return NotInstalled(project, use, uses)
		}
	}
	return nil
}

// NoTaskAsProgram gives the error of the first step that runs a task as a program. The name is wrong in the file itself, so
// it is an error also in a step that may not run and in a dry run, which a missing program does not stop.
func NoTaskAsProgram(project *check.Project, uses []Use) error {
	for _, use := range uses {
		if !use.Found && (use.Need == Always || use.Need == MayNotRun) && use.literal && use.Program != use.Task && project.Task(use.Program) != nil {
			return taskAsProgram(project, use)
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
		if group.Reached || task.unreached { // if not, another line starts this task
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
		if !use.Same(missing) || use.Need != Always {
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
	cause := Together(tasks, diagnostic.Say("uses it"), diagnostic.Say("use it"))
	if d.Cause != "" {
		cause = diagnostic.Join([]diagnostic.Text{d.CauseText(), cause}, "\n")
	}
	return d.WithCause(cause)
}

// MovedProgram gives the word that finds the missing program of a line, if it is only where dale 0.1.1 looked for it.
func (p *Plan) MovedProgram(at diagnostic.Place, path string) diagnostic.Text {
	i := slices.IndexFunc(p.Uses, func(use Use) bool {
		return use.Place == at && use.File.Path == path && use.File.NoFolder == (diagnostic.Text{})
	})
	if i < 0 {
		return diagnostic.Text{}
	}
	return p.Uses[i].File.Moved
}

// shellWords has the words of a shell that people take for programs, with what dale has in their place. cd has its own error.
var shellWords = map[string]string{
	"exit":   "fail stops the task with an error, and return ends it",
	"export": "env NAME = \"…\" gives a variable to the programs below it",
	"source": "env NAME: text reads a variable that dale got from outside",
	"set":    "a task already stops at the first command that fails",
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
		return eval.MissingFolder(at, file.NoFolder, file.isFile, file.Moved)
	}
	if program.String() == "" {
		return d.WithMessage(diagnostic.Say("the name of the program is empty"))
	}
	if file.Path == "" {
		if advice, isShell := shellWords[program.String()]; isShell {
			return d.WithCause(diagnostic.Say("<word> is a word of the shell and no program. <advice>", program, diagnostic.FromFile(advice)))
		}
		return d
	}
	exists, err := system.Exists(file.Path)
	if err == nil && !exists {
		missing := diagnostic.Make(diagnostic.ProgramMissing, at, program).WithCause(diagnostic.Text{}).WithSuggestion(file.Moved)
		if file.Folder != (diagnostic.Text{}) && !filepath.IsAbs(program.String()) {
			return missing.WithCause(diagnostic.Say("it starts from the folder <folder>", file.Folder))
		}
		return missing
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
	unsure bool // an earlier step can end the function or the task
	chance chance
}

// after gives the situation of the line below a block that surely runs. last is the one below its last line.
func (now situation) after(last situation) situation {
	now.unsure, now.chance = last.unsure, last.chance
	return now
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
func (now situation) demands() bool {
	return now.need == Always && !now.unsure && now.chance != neverRuns
}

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
	folders    []FileUse
	kinds      kinds
	moved      []diagnostic.Problem
	began      bool  // a program runs before this step, and it can make a file
	wrongValue error // the first one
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

// steps gives the situation of the line below the steps.
func (w *walker) steps(frame *eval.Frame, steps []syntax.Step, now situation) situation {
	for _, step := range steps {
		if exit, ok := step.(*syntax.OnExit); ok {
			atExit, here := frame.Clone(), now
			w.exits = append(w.exits, func(all []syntax.Step) {
				forgetBefore(atExit, exit, all)
				w.steps(atExit, exit.Body.Steps, here)
			})
			continue
		}
		now = now.after(w.step(frame, step, now))
	}
	return now
}

// below gives the situation of the line below a step, when only the run knows which of its blocks run.
func (w *walker) below(step syntax.Step, now situation) situation {
	one := []syntax.Step{step}
	if canReturn(one) {
		now.chance = max(now.chance, canRun)
	}
	now.unsure = now.unsure || canReturn(one) || w.canFail(one)
	return now
}

// canFail tells whether one of the steps, also inside a block or a function, has a fail that no on error handles.
func (w *walker) canFail(steps []syntax.Step) bool {
	return has(steps, func(step syntax.Step) bool { return syntax.Ends(step) == syntax.EndOfTask || w.callCanFail(step) })
}

// callCanFail is canFail for the functions that a step itself calls, without its blocks.
func (w *walker) callCanFail(step syntax.Step) bool {
	return slices.ContainsFunc(unhandled(step), func(c *syntax.Command) bool {
		call := w.world.Project.CallOf(c)
		return call != nil && w.functionCanFail(call.Function)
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
	// Only these steps can have an on error. In the ones of name = run …, it is the only block.
	//exhaustive:ignore
	switch s := step.(type) {
	case *syntax.Assign, *syntax.EnvSet:
		if len(syntax.Blocks(s)) > 0 {
			return nil
		}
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

// step gives the situation of the line below. The walker looks itself into a block that surely runs.
func (w *walker) step(frame *eval.Frame, step syntax.Step, now situation) (after situation) {
	w.visits++
	if w.plan != nil && !w.plan.reached[step] {
		now.chance = neverRuns
	}
	w.pipe(step, now)
	project := w.world.Project
	switch s := step.(type) {
	case *syntax.Assign:
		frame.HideNext(s)
		w.value(frame, s.Value, now)
		w.refuse(preview(project, frame, s), now)
		forgetAfter(frame, s)
	case *syntax.EnvSet:
		frame.HideNext(s)
		w.value(frame, s.Value, now)
		w.refuse(previewEnv(project, frame, s), now)
		forgetAfter(frame, s)
	case *syntax.EnvDecl:
		if !project.ReadsInIf(s) {
			w.meetUnknown(s)
			break
		}
		_ = frame.Declare(s) // look already refused the call if the line surely runs
	case *syntax.Run:
		w.attempt(frame, &s.Command, s.Stdin, s.OnError, now)
		if s.OnError == nil {
			after = w.block(frame, s.Then, now)
			after.unsure = after.unsure || w.callCanFail(s)
			return after
		}
		w.block(frame, s.Then, now.maybe())
		forgetAfter(frame, s)
	case *syntax.Check:
		w.attempt(frame, &s.Command, s.Stdin, s.OnError, now)
		forgetAfter(frame, s)
	case *syntax.In:
		defer frame.In(w.open(frame, s.Folder, now))()
		return w.steps(frame, s.Body.Steps, now)
	case *syntax.If:
		return w.choose(frame, s, now)
	case *syntax.For:
		return w.repeat(frame, s, now)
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
	return w.below(step, now)
}

func (w *walker) action(frame *eval.Frame, a *syntax.Action) {
	if a.Form != syntax.ListAdd {
		w.meetUnknown(a)
		return
	}
	// A list without one of its items would look shorter than it is.
	if !w.world.Project.Known(a.Argument) || frame.Add(a, eval.NeverOver) != nil {
		frame.Forget(a.Subject.(*syntax.Name))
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
	back := w.enterFolder(frame, c, inside)
	w.stdin(frame, in, inside)
	back()
	w.command(frame, c, inside)
	if onError != nil {
		w.steps(frame.Clone(), onError.Steps, now.maybe())
	}
}

func (w *walker) block(frame *eval.Frame, block *syntax.Block, now situation) (after situation) {
	if block == nil {
		return now
	}
	return w.steps(frame, block.Steps, now)
}

// choose looks at every side of an if. Only the side that runs can change the names after it, or end the task.
func (w *walker) choose(frame *eval.Frame, s *syntax.If, now situation) (after situation) {
	asks := now
	for _, branch := range s.Branches {
		w.question(frame, branch.Question, asks)
		if yes, known := answer(w.world.Project, frame, branch.Question); known && yes {
			asks.chance = neverRuns
		}
	}
	running, known := chosen(w.world.Project, frame, s)
	inside := now.within(InIf)
	other := inside.maybe()
	after = w.below(s, now)
	if known {
		other.chance, after = neverRuns, now
	}
	for _, body := range bodies(s) {
		if known && sameSteps(body, running) {
			after = w.steps(frame, body, inside)
			continue
		}
		w.steps(frame.Clone(), body, other)
	}
	if !known {
		forgetAfter(frame, s)
	}
	return after
}

func sameSteps(a, b []syntax.Step) bool { return len(a) > 0 && len(b) > 0 && a[0] == b[0] }

func (w *walker) repeat(frame *eval.Frame, s *syntax.For, now situation) (after situation) {
	if action, ok := s.Items.(*syntax.Action); ok {
		w.askPath(frame, action, now)
	}
	var items value.Value
	var err error
	known := w.world.Project.Known(s.Items)
	if known {
		items, err = frame.Expr(s.Items, eval.NeverOver)
	}
	if !known || err != nil {
		forgetAfter(frame, s) // an earlier item can have changed them
		w.steps(frame, s.Body.Steps, now.maybe())
		forgetAfter(frame, s)
		return w.below(s, now)
	}
	for _, item := range items.Items() {
		if w.isTired() {
			frame.Forget(&s.Name)
			return w.steps(frame, s.Body.Steps, now)
		}
		frame.Set(s.Name.Name, item)
		now = w.steps(frame, s.Body.Steps, now)
	}
	return now
}

// value looks for a run and for program … exists in the right side of a line.
func (w *walker) value(frame *eval.Frame, e syntax.Expr, now situation) {
	// No other value names a program.
	//exhaustive:ignore
	switch e := e.(type) {
	case *syntax.Capture:
		w.attempt(frame, &e.Command, nil, e.OnError, now)
	case *syntax.Action:
		w.ask(e)
		w.askPath(frame, e, now)
	case *syntax.Conditional:
		w.question(frame, e.Question, now)
	}
}

func (w *walker) question(frame *eval.Frame, q syntax.Question, now situation) {
	//exhaustive:enforce
	switch q := q.(type) {
	case *syntax.Logic:
		for _, part := range q.Parts {
			w.question(frame, part, now)
			if yes, known := answer(w.world.Project, frame, part); known && yes == (q.Op == "or") {
				now.chance = neverRuns // this part already decides
			}
		}
	case *syntax.Not:
		w.question(frame, q.Question, now)
	case *syntax.Asked:
		if action, ok := q.Value.(*syntax.Action); ok {
			w.ask(action)
			w.askPath(frame, action, now)
		}
	case *syntax.Comparison:
		// A comparison, such as program … exists is yes, does not count as asking.
		if action, ok := q.Left.(*syntax.Action); ok {
			w.askPath(frame, action, now)
		}
	}
}

func (w *walker) askPath(frame *eval.Frame, a *syntax.Action, now situation) {
	w.askKind(frame, a, now)
	w.askMoved(frame, a, now)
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
	defer w.enterFolder(frame, c, now)()
	if call := project.CallOf(c); call != nil {
		if w.isTired() && w.brief[call.Function] {
			return
		}
		w.brief[call.Function] = w.isTired()
		w.body(w.enter(frame, call, now).frame, call.Function.Decl.Body.Steps, now)
		return
	}
	if w.plan != nil && now.chance == neverRuns {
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
	folder, err := frame.Start()
	isPath := strings.Contains(words[0].Reveal(), "/")
	if err != nil && isPath {
		return
	}
	if err != nil { // the PATH finds a program by its name, so its folder does not matter
		folder = w.world.Root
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
	here := frame.Here()
	var from string
	var fromShown diagnostic.Text
	if isPath {
		from = realFolder(folder)
		if from != realFolder(w.world.Root) {
			fromShown = frame.Shown(here)
		}
	}
	missing := ProgramFile{Path: file, System: w.world.System.Name, HasSecret: here.HasSecret() || words[0].HasSecret()}
	if isPath && !found {
		missing.Moved = w.movedCommand(frame, first, words[0], file)
		if exists, err := system.FolderExists(folder); err == nil && !exists {
			missing.NoFolder, missing.isFile, missing.in, missing.Moved = frame.Shown(here), here.IsFile(), here.At, w.folderMoved(here)
		} else {
			missing.Folder = fromShown
		}
	}
	w.add(Use{
		Program: words[0].String(), Shown: words[0].Text(), Need: now.need, Task: w.task, Place: first.At, Found: found, literal: literal,
		File: missing, From: fromShown, from: from,
	})
}

// realFolder follows each link of the path, because the system does so before a "..": "link/.." is the folder around
// the target of the link. A folder that is not there keeps its path, so that its program stays apart from the others.
func realFolder(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	return path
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

// entry is a function that a line calls.
type entry struct {
	frame *eval.Frame
	// lacks has the declared variables without a value.
	lacks []lack
	// isKnown tells whether each param and each variable has its value, and canFail whether a param can refuse one.
	isKnown, canFail bool
}

// lack is a variable that the plan cannot give a value.
type lack struct {
	decl *syntax.EnvDecl
	err  error
	// at is the call, if a line of the file gave the wrong value. A mistake of the environment has no place in the file.
	at diagnostic.Place
}

// lackOf gives the lack its place, if the file and not the environment has the mistake.
func lackOf(frame *eval.Frame, decl *syntax.EnvDecl, err error, at diagnostic.Place) lack {
	if !frame.IsFromFile(decl.Name.Name) {
		at = diagnostic.Place{}
	}
	return lack{decl, err, at}
}

// enter gives the frame of a function. A param that gets an unknown value has none, and so has @args.
func (w *walker) enter(frame *eval.Frame, call *check.Call, now situation) entry {
	inside := frame.Enter(nil)
	inside.SetArgs(w.args(frame, call.Rest))
	given := map[string]value.Value{}
	unknown, canFail := []string{}, false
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
			canFail = canFail || err != nil || p.Type.Kind != syntax.TextType || p.Type.List
			continue
		}
		given[p.Name] = values[p.Name]
	}
	result := entry{frame: inside, isKnown: len(unknown) == 0, canFail: canFail}
	for _, line := range check.Header(call.Function.Params, call.Function.Decl.Env) {
		if line.Env != nil {
			if err := inside.Declare(line.Env); err != nil {
				result.lacks, result.isKnown = append(result.lacks, lack{decl: line.Env, err: err}), false
			}
			continue
		}
		if !slices.Contains(unknown, line.Param.Name) && inside.Bind([]check.Variable{*line.Param}, given) != nil {
			result.isKnown, result.canFail = false, true
		}
	}
	return result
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

// open gives the folder of an in as far as the plan knows it.
func (w *walker) open(frame *eval.Frame, e syntax.Expr, now situation) eval.Folder {
	if !w.world.Project.Known(e) {
		return eval.Folder{Unknown: true}
	}
	folder, err := frame.Open(e, eval.NeverOver)
	if err != nil || folder.Path == "" {
		return eval.Folder{Unknown: true}
	}
	w.warnMoved(frame, e, folder.Written, system.FolderExists, e.Place(), now)
	w.findFolder(frame, folder, now)
	return folder
}

// findFolder is only for the check of the file, because the run stops at the line anyway. A program above can create the
// folder, and a task that asks about it knows that it can be missing.
func (w *walker) findFolder(frame *eval.Frame, folder eval.Folder, now situation) {
	if !w.onlyChecks || w.began || !now.demands() || w.movedAt(folder.At) != nil {
		return
	}
	if exists, err := system.FolderExists(folder.Path); err != nil || exists {
		return
	}
	near := diagnostic.Outside(frame.NearestFolder(folder.Written.Text()))
	w.folders = append(w.folders, FileUse{Path: folder.Path, Task: w.task, Problem: frame.NoFolder(folder, near)})
}

// enterFolder is for the in before a run. It has its own folder only for the command and its stdin.
func (w *walker) enterFolder(frame *eval.Frame, c *syntax.Command, now situation) (back func()) {
	if c.Folder == nil {
		return func() {}
	}
	return frame.In(w.open(frame, c.Folder, now))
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
	path, err := frame.Path(v)
	if err != nil {
		return
	}
	file, err := system.OpenToRead(path)
	if err != nil {
		problem, here := frame.ExplainPath(err, v.Text(), in.Value.Place()), frame.Here()
		if isThere, err := system.FolderExists(here.Path); !here.IsRoot() && err == nil && !isThere {
			problem = frame.NoFolder(here, w.folderMoved(here))
		} else if right, moved := w.movedPath(frame, in.Value, v, system.FileExists); moved {
			problem = problem.WithSuggestion(right)
		}
		w.files = append(w.files, FileUse{
			Path: path, Task: w.task, Problem: problem, written: w.world.Project.Written(in.Value),
		})
		return
	}
	file.Close()
}
