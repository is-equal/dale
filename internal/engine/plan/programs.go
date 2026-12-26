package plan

import (
	"errors"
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
	Always Need = iota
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

// ProgramFile is the file of a program that dale cannot run. Its path is empty if dale found none.
type ProgramFile struct {
	Path   string
	System string // the value of @system
	// HasSecret tells whether a secret is in the path, so that no message shows it.
	HasSecret bool
}

// walk finds the programs of the plan and the known files of stdin that are missing. Its error is a
// known value that a line of the plan does not take.
func (p *Plan) walk() error {
	w := newWalker(p.World)
	for _, task := range p.Tasks {
		w.begin(task.Name())
		w.steps(task.Frame.Clone(), task.Check.Decl.Body.Steps, situation{})
		if err := p.readPipe(task, w.pipes); err != nil && w.wrongValue == nil {
			w.wrongValue = err
		}
	}
	p.Uses, p.MissingFile = w.settled(), w.missingFile
	return w.wrongValue
}

// AllPrograms finds the programs of all the tasks of the files, whatever the values are.
func AllPrograms(world *eval.World, env system.Env) ([]Use, error) {
	top, err := world.Top(env, nil)
	if err != nil {
		return nil, err
	}
	w := newWalker(world)
	for _, task := range world.Project.Tasks {
		frame := top.Enter(nil)
		w.begin(task.Decl.Name.Name)
		w.steps(frame, task.Decl.Body.Steps, situation{})
	}
	return w.settled(), w.wrongValue
}

// Require gives the error of the first program that must exist and does not.
func Require(project *check.Project, uses []Use) error {
	for _, use := range uses {
		if use.Found || use.Need != Always {
			continue
		}
		if use.literal && project.Task(use.Program) != nil {
			return diagnostic.New(diagnostic.TaskAsProgram, use.Place, use.Program)
		}
		return NotInstalled(project, use, uses)
	}
	return nil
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
// name with /. If it exists, Windows does not start its extension, and another system needs the permission.
func CannotRun(project *check.Project, program diagnostic.Text, file ProgramFile, at diagnostic.Place) diagnostic.Problem {
	d := diagnostic.Make(diagnostic.NotInstalled, at, program).WithCause(diagnostic.Text{})
	if project.Function(program.String()) != nil {
		return d.WithCause(diagnostic.Say("<name> is a function, and a name in quotes or in ${ } is always a program", program)).
			WithSuggestion(diagnostic.Say("run <name>", program))
	}
	if file.Path == "" {
		return d
	}
	found, err := system.FileExists(file.Path)
	if err != nil {
		return d.WithMessage(diagnostic.Say("<program> cannot be read: <cause>", program, diagnostic.Reason(errors.Unwrap(err))))
	}
	if !found {
		return d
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
		return diagnostic.Outside(path)
	}
	end := len(program.Raw())
	return diagnostic.Concat(diagnostic.Outside(folder), program.Slice(end-len(name), end))
}

// situation is what is around a step.
type situation struct {
	need   Need
	folder syntax.Expr
	frame  *eval.Frame // of the folder
	unsure bool        // an earlier step can end the function or the task
	chance chance
}

func (now situation) maybe() situation {
	now.chance = max(now.chance, canRun)
	return now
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
	world       *eval.World
	programs    map[place]located
	task        string
	uses        []Use
	asked       []string
	missingFile error
	began       bool  // a program runs before this step, and it can make a file
	wrongValue  error // the first one
	seen        map[Use]bool
	// visits counts the steps of the task. After maxVisits, the walker looks at each function and at
	// each for only once more, without its values, because functions that call others twice double it.
	visits int
	brief  map[*check.Function]bool
	fails  map[*check.Function]bool // the answers of functionCanFail
	pipes  []PipeUse                // of the task
}

const maxVisits = 20_000

func newWalker(world *eval.World) *walker {
	return &walker{world: world, fails: map[*check.Function]bool{}}
}

func (w *walker) begin(task string) {
	w.task, w.visits, w.brief, w.pipes = task, 0, map[*check.Function]bool{}, nil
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

func (w *walker) steps(frame *eval.Frame, steps []syntax.Step, now situation) {
	for _, step := range steps {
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
		if _, ok := step.(*syntax.Fail); ok {
			return true
		}
		command := unhandled(step)
		if command == nil {
			return false
		}
		call := w.world.Project.CallOf(command)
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

// unhandled gives the command of a step without an on error, or nil.
func unhandled(step syntax.Step) *syntax.Command {
	var from syntax.Expr
	switch s := step.(type) {
	case *syntax.Run:
		if s.OnError == nil {
			return &s.Command
		}
	case *syntax.Check:
		if s.OnError == nil {
			return &s.Command
		}
	case *syntax.Assign:
		from = s.Value
	case *syntax.EnvSet:
		from = s.Value
	}
	if capture, ok := from.(*syntax.Capture); ok {
		return &capture.Command
	}
	return nil
}

func canReturn(steps []syntax.Step) bool {
	return has(steps, func(step syntax.Step) bool {
		_, ok := step.(*syntax.Return)
		return ok
	})
}

// has looks at each step and at the ones inside its blocks. It leaves out an on exit, which runs after the others.
func has(steps []syntax.Step, wanted func(syntax.Step) bool) bool {
	inside := func(steps []syntax.Step) bool { return has(steps, wanted) }
	return slices.ContainsFunc(steps, func(step syntax.Step) bool {
		if wanted(step) {
			return true
		}
		switch s := step.(type) {
		case *syntax.In:
			return inside(s.Body.Steps)
		case *syntax.For:
			return inside(s.Body.Steps)
		case *syntax.If:
			return slices.ContainsFunc(bodies(s), inside)
		case *syntax.Run:
			return s.OnError != nil && inside(s.OnError.Steps) || s.Then != nil && inside(s.Then.Steps)
		case *syntax.Check:
			return s.OnError != nil && inside(s.OnError.Steps)
		}
		return false
	})
}

func (w *walker) refuse(err error, now situation) {
	if err != nil && w.wrongValue == nil && now.need == Always && !now.unsure && !eval.IsMissing(err) {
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
		if !project.Known(s.Value) {
			return
		}
		if v, err := frame.Expr(s.Value, eval.NeverOver); err == nil {
			frame.SetEnv(s, v)
		}
	case *syntax.Run:
		w.attempt(frame, &s.Command, s.Stdin, s.OnError, now)
		w.block(frame, s.Then, now)
	case *syntax.Check:
		w.attempt(frame, &s.Command, s.Stdin, s.OnError, now)
	case *syntax.In:
		now.folder, now.frame = s.Folder, frame.Clone()
		w.steps(frame, s.Body.Steps, now)
	case *syntax.If:
		w.choose(frame, s, now)
	case *syntax.For:
		w.repeat(frame, s, now)
	case *syntax.OnExit:
		w.steps(frame.Clone(), s.Body.Steps, now)
	case *syntax.Return:
		w.value(frame, s.Value, now)
	case *syntax.Action:
		w.action(frame, s)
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
	if w.world.Project.Known(a.Argument) {
		_ = frame.Add(a, eval.NeverOver) // a list without a value stays without one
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
	return diagnostic.New(diagnostic.UnknownStep, step.Place())
}

// attempt looks at a command and at what runs if it fails.
func (w *walker) attempt(frame *eval.Frame, c *syntax.Command, in *syntax.Stdin, onError *syntax.Block, now situation) {
	inside := now
	if onError != nil && now.need == Always {
		inside.need = WithOnError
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
	inside := now
	if now.need == Always {
		inside.need = InIf
	}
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
}

func sameSteps(a, b []syntax.Step) bool { return len(a) > 0 && len(b) > 0 && a[0] == b[0] }

func (w *walker) repeat(frame *eval.Frame, s *syntax.For, now situation) {
	if !w.world.Project.Known(s.Items) {
		frame.Forget(s.Name.Name)
		w.steps(frame, s.Body.Steps, now)
		return
	}
	items, err := frame.Expr(s.Items, eval.NeverOver)
	if err != nil {
		frame.Forget(s.Name.Name)
		w.steps(frame, s.Body.Steps, now)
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
		w.steps(w.enter(frame, call, now), call.Function.Decl.Body.Steps, situation{need: now.need, unsure: now.unsure, chance: now.chance})
		return
	}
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
	folder, hasSecret, known := w.folder(frame, c, now)
	if !known && strings.Contains(words[0].Reveal(), "/") {
		return
	}
	file, found := w.lookPath(frame.Env, folder, words[0].Reveal())
	literal := len(first.Parts) == 1 && first.Parts[0].Name == nil
	w.add(Use{
		Program: words[0].String(), Shown: words[0].Text(), Need: now.need, Task: w.task, Place: first.At, Found: found, literal: literal,
		File: ProgramFile{Path: file, System: w.world.System.Name, HasSecret: hasSecret || words[0].HasSecret()},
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

// enter gives the frame of a function. A param that gets an unknown value has none.
func (w *walker) enter(frame *eval.Frame, call *check.Call, now situation) *eval.Frame {
	inside := frame.Enter(nil)
	for _, declared := range call.Function.Decl.Env {
		_ = inside.Declare(declared) // a missing variable has no value here
	}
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
	_ = inside.Bind(call.Function.Params, given)
	for _, name := range unknown {
		inside.Forget(name)
	}
	return inside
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

func (w *walker) folder(frame *eval.Frame, c *syntax.Command, now situation) (path string, hasSecret, known bool) {
	folder := c.Folder
	if folder == nil {
		folder, frame = now.folder, now.frame
	}
	if folder == nil {
		return w.world.Root, false, true
	}
	if !w.world.Project.Known(folder) {
		return w.world.Root, false, false
	}
	v, err := frame.Expr(folder, eval.NeverOver)
	if err != nil || v.Reveal() == "" {
		return w.world.Root, false, false
	}
	return frame.Path(v), v.HasSecret(), true
}

func (w *walker) stdin(frame *eval.Frame, in *syntax.Stdin, now situation) {
	if in == nil || !in.File || now.need != Always || now.unsure || w.missingFile != nil || w.began || !w.world.Project.Known(in.Value) {
		return
	}
	v, err := frame.Expr(in.Value, eval.NeverOver)
	if err != nil {
		return
	}
	file, err := system.OpenToRead(frame.Path(v))
	if err != nil {
		w.missingFile = frame.ExplainPath(err, v.Text(), in.Value.Place())
		return
	}
	file.Close()
}
