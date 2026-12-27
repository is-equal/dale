package run

import (
	"errors"
	"slices"
	"strings"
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
	calls  []caller
	folder folder // of the block in
	quiet  bool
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
	folder folder
}

type caller struct {
	name string
	at   diagnostic.Place
}

// folder is where programs run. The zero folder is the root.
type folder struct {
	path      string
	shown     diagnostic.Text
	hasSecret bool
	from      syntax.Expr
}

// limit is the timeout of one step.
type limit struct{ at time.Time }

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
		v, err := s.value(step.Value, step.At, s.frame.IsSecret(&step.Name))
		if err != nil {
			return err
		}
		return s.frame.Assign(step, v)
	case *syntax.EnvSet:
		v, err := s.value(step.Value, step.At, s.frame.IsSecret(&step.Name))
		if err != nil {
			return err
		}
		return s.frame.SetEnv(step, v)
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
		return &failure{problem: diagnostic.Make(diagnostic.OwnMessage, step.At, text.Text()).WithCause(s.cause)}
	case *syntax.OnExit:
		s.exits = append(s.exits, exit{step.Body.Steps, s.folder})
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

func (s *scope) value(e syntax.Expr, at diagnostic.Place, secret bool) (value.Value, error) {
	if check.IsPipe(e) {
		return s.pipeText(e.Place())
	}
	capture, ok := e.(*syntax.Capture)
	if !ok {
		return s.frame.Expr(e, s.over)
	}
	return s.command(invocation{command: &capture.Command, at: at, timeout: capture.Timeout, keep: true, capture: true, secret: secret})
}

func (s *scope) giveBack(step *syntax.Return) error {
	if step.Value == nil {
		return &returned{line: step.At.Line}
	}
	v, err := s.frame.Expr(step.Value, s.over)
	if err != nil {
		return err
	}
	return &returned{value: v, line: step.At.Line}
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
	before := k.view.Item
	defer func() { k.setItem(before) }()
	items := list.Items()
	if search := list.Search(); search != (diagnostic.Text{}) && len(items) == 0 && !s.quiet {
		s.showPrinting()
		k.r.Screen.NoFiles(s.label(), search.Clear())
	}
	for i, item := range items {
		s.frame.Set(step.Name.Name, item)
		k.setItem(terminal.Item{Text: item.Text().Clear(), Number: i + 1, Total: len(items)})
		if err := s.steps(step.Body.Steps); err != nil {
			return leavesOut(err, i < len(items)-1)
		}
	}
	return nil
}

// setItem waits for the first output or program of the item to appear, because an item without them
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
	before := s.folder
	s.folder = where
	defer func() { s.folder = before }()
	return s.steps(step.Body.Steps)
}

func (s *scope) open(e syntax.Expr) (folder, error) {
	v, err := s.frame.Expr(e, s.over)
	if err != nil {
		return folder{}, err
	}
	where := folder{path: s.frame.Path(v), shown: v.Text(), hasSecret: v.HasSecret(), from: e}
	return where, s.reach(where)
}

// reach gives an error if a folder is not there.
func (s *scope) reach(where folder) error {
	if where == (folder{}) {
		return nil
	}
	found, err := system.FolderExists(where.path)
	if err != nil {
		return &failure{problem: s.frame.ExplainPath(err, where.shown, where.from.Place()), firm: true}
	}
	if found {
		return nil
	}
	d := diagnostic.Make(diagnostic.FolderMissing, where.from.Place(), where.shown).Suggest(s.frame.Nearest(where.shown))
	return &failure{problem: d, firm: true}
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
	s.task.show(terminal.Step{Kind: terminal.Printing, Start: s.task.r.Now()}, s.tries)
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
	if f == nil || f.firm || block == nil {
		return err
	}
	s.task.r.Screen.Handling(s.task.view.Name, waiting)
	before := s.cause
	s.cause = f.problem.MessageText()
	defer func() { s.cause = before }()
	err = s.steps(block.Steps)
	_, isReturn := errors.AsType[*returned](err)
	if err != nil && !isReturn {
		return withFirst(err, s.cause)
	}
	s.task.r.Screen.Handled(s.task.view.Name, waiting)
	if check.IgnoresFailure(block) {
		s.task.ignored = append(s.task.ignored, s.shown(command, f))
	}
	return err // nil, or the return
}

// withFirst adds the failure that an on error handled to the cause of the one of its step. A fail already has it.
func withFirst(err error, first diagnostic.Text) error {
	f := asFailure(err)
	if f == nil || strings.Contains(f.problem.Cause, first.String()) {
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

// cleanUp runs the on exit that the steps passed, the last one first, and gives the first failure.
func (s *scope) cleanUp() *failure {
	var first *failure
	if len(s.exits) > 0 {
		s.task.r.cleaning.Add(1)
		defer s.task.r.cleaning.Add(-1)
	}
	for _, exit := range slices.Backward(s.exits) {
		inside := *s
		inside.cleanup, inside.limit, inside.folder, inside.exits = true, nil, exit.folder, nil
		err := inside.reach(exit.folder) // a step can have deleted it
		if err == nil {
			err = inside.steps(exit.steps)
		}
		if errors.Is(err, errInterrupted) {
			s.task.cleaningCut = true
			return first
		}
		if f := asFailure(err); f != nil && first == nil {
			first = f
		}
	}
	return first
}
