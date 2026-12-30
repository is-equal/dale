package run

import (
	"errors"
	"slices"
	"time"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/engine/plan"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/language/value"
	"github.com/is-equal/dale/internal/system"
	"github.com/is-equal/dale/internal/terminal"
)

// scope is the task or the function whose steps run now.
type scope struct {
	task  *task
	frame *eval.Frame
	name  string
	// calls has the lines that led to this function, the nearest first.
	calls []caller
	quiet bool
	// secret tells whether the result of this function is a secret, so its programs show no output.
	secret bool
	// tries keeps the output of each try of a check, because only the last one appears.
	tries   *lastOutput
	limit   *limit
	cleanup bool
	// cause is the failure that an on error handles.
	cause diagnostic.Text
	// handling tells whether an on error called this function.
	handling bool
	exits    []exit
}

// exit is an on exit that the steps passed, with the folder of the in around it.
type exit struct {
	steps  []syntax.Step
	folder eval.Folder
}

type caller struct {
	name string
	at   diagnostic.Place
}

// limit is the timeout of one step.
type limit struct {
	at time.Time
	// around is the limit of the steps that have this one, or nil.
	around *limit
}

func (s *scope) steps(steps []syntax.Step) error {
	for i, step := range steps {
		if err := s.over(); err != nil {
			return err
		}
		if err := s.step(step); err != nil {
			return leavesOut(err, i < len(steps)-1)
		}
	}
	return s.over() // the last step can be one that nothing stops
}

// isHandling tells whether a failure is still open, here or in the lines that led here.
func (s *scope) isHandling() bool { return s.handling || s.cause != (diagnostic.Text{}) }

func (s *scope) step(step syntax.Step) error {
	// A forgotten step gives the error below.
	//exhaustive:ignore
	switch step := step.(type) {
	case *syntax.Run:
		return s.run(step)
	case *syntax.Assign:
		return s.give(step, step.Value, func(v value.Value) error { return s.frame.Assign(step, v) })
	case *syntax.EnvSet:
		return s.give(step, step.Value, func(v value.Value) error { return s.frame.SetEnv(step, v) })
	case *syntax.EnvDecl:
		if s.task.r.Plan.World.Project.ReadsInIf(step) {
			return s.declare(step, step.At)
		}
	case *syntax.If:
		return s.choose(step)
	case *syntax.For:
		return s.repeat(step)
	case *syntax.In:
		return s.in(step)
	case *syntax.Check:
		return s.check(step)
	case *syntax.Print:
		return s.print(step)
	case *syntax.Confirm:
		return s.confirm(step)
	case *syntax.Fail:
		text, err := s.frame.Join(step.Text.Parts)
		if err != nil {
			return err
		}
		message := text.Text()
		// An error without a text looks like a defect of dale. A secret keeps its name, because to say that it is empty tells
		// something about its value.
		if text.Reveal() == "" && !text.HasSecret() {
			message = diagnostic.Say("fail has an empty text")
		}
		return &failure{problem: s.withCallers(diagnostic.Make(diagnostic.OwnMessage, step.At, message).WithCause(s.cause))}
	case *syntax.OnExit:
		s.exits = append(s.exits, exit{step.Body.Steps, s.frame.Here()})
		return nil
	case *syntax.Return:
		return s.giveBack(step)
	case *syntax.Action:
		if step.Form == syntax.ListAdd {
			return s.frame.Add(step, s.over)
		}
	}
	return &failure{problem: plan.UnknownStep(step)}
}

// give calls set with the value of a line. If a run fails there, the steps of its on error give the name another value.
func (s *scope) give(step syntax.Step, e syntax.Expr, set func(value.Value) error) error {
	capture, isRun := e.(*syntax.Capture)
	if !isRun {
		v, err := s.value(e)
		if err != nil {
			return err
		}
		return set(v)
	}
	name, waiting := syntax.Changed(step), s.waiting()
	isSecret := s.frame.IsSecret(name)
	output, err := s.command(invocation{
		command: &capture.Command, at: step.Place(), timeout: capture.Timeout, keep: true, capture: true, secret: isSecret,
		handled: s.task.r.Plan.World.Project.OutputUse(step).Handled,
	})
	if err == nil {
		return set(output)
	}
	if capture.OnError == nil {
		return err
	}
	if isSecret { // the program can write a part of the secret before it fails
		s.frame.Hide(name)
		output = concealed(output, name.Name)
	}
	defer s.frame.WithOutput(s.outputOfFailure(output))()
	return s.handle(err, &capture.Command, capture.OnError, waiting)
}

// outputOfFailure is the @output of an on error. In a function that gives a secret it can be a part of the secret, so dale
// hides it, as it does not show it by itself.
func (s *scope) outputOfFailure(output value.Value) value.Value {
	if s.secret && !output.HasSecret() {
		return concealed(output, "@output")
	}
	return output
}

// concealed leaves a command without an output as it is.
func concealed(v value.Value, name string) value.Value {
	if v.Kind() == value.Nil {
		return v
	}
	return v.Conceal(name)
}

func (s *scope) value(e syntax.Expr) (value.Value, error) {
	if check.IsPipe(e) {
		return s.pipeText(e.Place())
	}
	return s.frame.Expr(e, s.over)
}

func (s *scope) giveBack(step *syntax.Return) error {
	if step.Value == nil {
		return &returned{line: step.At.Line}
	}
	v, err := s.frame.Expr(step.Value, s.over)
	if err != nil {
		return err
	}
	return &returned{value: v, isGiven: true, line: step.At.Line}
}

// side gives the number of the branch that runs, len(Branches) for else, and -1 for none.
func (s *scope) side(step *syntax.If) (int, error) {
	for i, branch := range step.Branches {
		yes, err := s.frame.Question(branch.Question, s.over)
		if err != nil {
			return 0, err
		}
		if yes {
			return i, nil
		}
	}
	if step.Else == nil {
		return -1, nil
	}
	return len(step.Branches), nil
}

func stepsOf(step *syntax.If, side int) []syntax.Step {
	if side < 0 {
		return nil
	}
	if side == len(step.Branches) {
		return step.Else.Steps
	}
	return step.Branches[side].Body.Steps
}

func (s *scope) choose(step *syntax.If) error {
	side, err := s.side(step)
	if err != nil {
		return err
	}
	if side < 0 {
		s.noteSkipped(step)
	}
	return s.steps(stepsOf(step, side))
}

// noteSkipped keeps, for the result line, why an if did no work. An on error and an on exit ask what
// happened, so a no there is no surprise.
func (s *scope) noteSkipped(step *syntax.If) {
	if s.cleanup || s.isHandling() {
		return
	}
	for _, branch := range step.Branches {
		if !check.DoesWork(&branch.Body) {
			continue
		}
		if why, found := s.frame.Difference(branch.Question, s.over); found {
			s.task.skipped.Add(why.Name, why.Got.Text(), why.Wanted.Text())
			return
		}
	}
}

func (s *scope) repeat(step *syntax.For) error {
	list, err := s.frame.Expr(step.Items, s.over)
	if err != nil {
		return err
	}
	k := s.task
	before, around := k.view.Item, (*terminal.Item)(nil)
	if before.Total > 0 {
		around = &before
	}
	defer func() { k.setItem(before) }()
	items := list.Items()
	if search := list.Search(); search != (diagnostic.Text{}) && len(items) == 0 && !s.quiet {
		s.showPrinting()
		k.r.Screen.NoFiles(s.label(), search.Clear())
	}
	for i, item := range items {
		s.frame.Set(step.Name.Name, item)
		k.turns++
		k.setItem(terminal.Item{Text: item.Text().Clear(), Number: i + 1, Total: len(items), Turn: k.turns, Around: around})
		if err := s.steps(step.Body.Steps); err != nil {
			return leavesOut(err, i < len(items)-1)
		}
	}
	return nil
}

// show tells the screen what the task does now. A check is one step of the task, so the screen
// hears nothing from inside its tries.
func (s *scope) show(change func(*terminal.Task)) {
	if s.tries == nil {
		s.task.update(change)
	}
}

func (s *scope) showStep(step terminal.Step) {
	s.show(func(v *terminal.Task) { v.State, v.Step = terminal.Running, step })
}

// setItem waits for the first output, program or check of the item to appear, because an item without them
// needs no line.
func (k *task) setItem(item terminal.Item) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.view.Item = item
}

func (s *scope) in(step *syntax.In) error {
	where, err := s.open(step.Folder)
	if err != nil {
		return err
	}
	defer s.frame.In(where)()
	return s.steps(step.Body.Steps)
}

func (s *scope) open(e syntax.Expr) (eval.Folder, error) {
	where, err := s.frame.Open(e, s.over)
	if err != nil {
		return eval.Folder{}, err
	}
	return where, s.reach(where)
}

// reach gives an error if the folder of an in is not there.
func (s *scope) reach(where eval.Folder) error {
	if where.IsRoot() {
		return nil
	}
	defer s.frame.In(*where.Outer)() // for the names of the error, because the path starts there
	found, err := system.FolderExists(where.Path)
	if err != nil {
		return &failure{problem: s.frame.ExplainPath(err, where.Written.Text(), where.At), firm: true}
	}
	if found {
		return nil
	}
	near := diagnostic.Outside(s.frame.NearestFolder(where.Written.Text()))
	return &failure{problem: s.frame.NoFolder(where, near), firm: true}
}

func (s *scope) print(step *syntax.Print) error {
	v, err := s.frame.Expr(step.Value, s.over)
	if err != nil || s.quiet {
		return err
	}
	items := []value.Value{v}
	if v.Kind() == value.List {
		items = v.Items()
	}
	if len(items) == 0 {
		return nil
	}
	s.showPrinting()
	for _, item := range items {
		for _, line := range item.Text().Split('\n') {
			s.task.r.Screen.PrintText(terminal.Stdout, s.label(), line)
		}
	}
	return nil
}

// showPrinting puts the lines of the task and of its item before what the task writes itself.
func (s *scope) showPrinting() {
	s.showStep(terminal.Step{Kind: terminal.Printing, Start: s.task.r.Now()})
}

// label is the name in front of a line, because the lines of parallel tasks mix.
func (s *scope) label() string {
	if s.task.plan.Parallel {
		return s.task.view.Name
	}
	return ""
}

func (s *scope) run(step *syntax.Run) error {
	use, waiting := s.task.r.Plan.World.Project.OutputUse(step), s.waiting()
	output, err := s.command(invocation{
		command: &step.Command, at: step.At, quiet: step.Quiet, stdin: step.Stdin, timeout: step.Timeout,
		keep: use.Kept, handled: use.Handled, secret: use.Secret,
	})
	if err == nil && step.Then == nil {
		return nil
	}
	if err != nil {
		output = s.outputOfFailure(output)
	}
	if use.Kept {
		defer s.frame.WithOutput(output)()
	}
	if err == nil {
		return s.steps(step.Then.Steps)
	}
	return s.handle(err, &step.Command, step.OnError, waiting)
}

func (s *scope) waiting() int { return s.task.r.Screen.Waiting(s.task.view.Name) }

// handle runs an on error. After it, the task goes on. waiting is what the screen held before the command.
func (s *scope) handle(err error, command *syntax.Command, block *syntax.Block, waiting int) error {
	f := asFailure(err)
	if f == nil || f.firm || f.final || block == nil {
		return err
	}
	s.task.r.Screen.Handling(s.task.view.Name, waiting)
	failure := s.shown(command, f) // before the block, which can change the values of the command
	shown, before := s.waiting(), s.cause
	s.cause = f.problem.MessageText()
	defer func() { s.cause = before }()
	err = s.steps(block.Steps)
	if errors.Is(err, errInterrupted) {
		// The task is stopped, and not failed. What came after the failure, such as the error of an on exit, stays.
		s.task.r.Screen.Handled(s.task.view.Name, waiting, shown)
		return err
	}
	_, isReturn := errors.AsType[*returned](err)
	if err != nil && !isReturn {
		return withFirst(err, s.cause)
	}
	s.task.r.Screen.Handled(s.task.view.Name, waiting, s.waiting())
	if check.IgnoresFailure(block) {
		s.task.unsolved.ignored = append(s.task.unsolved.ignored, failure)
	} else {
		s.task.unsolved.handled = append(s.task.unsolved.handled, failure)
	}
	return err // nil, or the return
}

// withFirst adds the failure that an on error handled to the cause of the one of its step. A fail already has it.
func withFirst(err error, first diagnostic.Text) error {
	f := asFailure(err)
	if f == nil || f.says(first.String()) {
		return err
	}
	lines := []diagnostic.Text{first}
	if f.problem.Cause != "" {
		lines = []diagnostic.Text{f.problem.CauseText(), first}
	}
	late := *f
	late.problem = f.problem.WithCause(diagnostic.Join(lines, "\n"))
	return &late
}

func (s *scope) shown(command *syntax.Command, f *failure) terminal.Failure {
	return terminal.Failure{Command: s.shownWords(command), Reason: reason(f.problem)}
}

// shownWords gives the words with their values, and a secret as ${name}.
func (s *scope) shownWords(command *syntax.Command) diagnostic.Text {
	words, err := s.frame.Words(command.Words)
	if err != nil {
		return diagnostic.FromFile(diagnostic.Clear(command.Written()))
	}
	shown := make([]diagnostic.Text, len(words))
	for i, word := range words {
		shown[i] = word.Text().Clear()
	}
	return diagnostic.Join(shown, " ")
}

// reason is one line, because it goes into the result line.
func reason(d diagnostic.Problem) diagnostic.Text {
	switch d.ID {
	case diagnostic.CommandFailed:
		return diagnostic.Say("exit code <code>", diagnostic.Count(d.Code))
	case diagnostic.NotInstalled:
		return diagnostic.Say("not installed")
	case diagnostic.ProgramMissing:
		return diagnostic.Say("does not exist")
	case diagnostic.RunTimeout, diagnostic.CheckTimeout:
		return diagnostic.Say("out of time")
	}
	return d.MessageText().OneLine()
}

// leave runs one on exit in the folder of the in around it. A step can have deleted this folder.
func (s *scope) leave(exit exit) error {
	if err := s.reach(exit.folder); err != nil {
		return err
	}
	defer s.frame.In(exit.folder)()
	return s.steps(exit.steps)
}

// cleanUp runs the on exit that the steps passed, the last one first, and gives the first failure.
func (s *scope) cleanUp() *failure {
	var first *failure
	if len(s.exits) > 0 {
		s.task.r.cleaning.Add(1)
		defer s.task.r.cleaning.Add(-1)
	}
	for _, exit := range slices.Backward(s.exits) {
		inside := *s
		inside.cleanup, inside.limit, inside.exits = true, nil, nil
		err := inside.leave(exit)
		if errors.Is(err, errInterrupted) {
			s.task.cleaningCut = true
			return first
		}
		if f := asFailure(err); f != nil && first == nil {
			first = f
		} else if f != nil {
			s.sayCleaning(f.text()) // the caller says only the first one
		}
	}
	return first
}
