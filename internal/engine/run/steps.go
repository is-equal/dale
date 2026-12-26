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
	exits    []*syntax.OnExit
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
	for _, step := range steps {
		if s.task.ran[step] {
			continue
		}
		if isClosed(s.stop()) {
			return errInterrupted
		}
		if s.limit != nil && !s.task.r.Now().Before(s.limit.at) {
			return &expired{s.limit}
		}
		if err := s.step(step); err != nil {
			return err
		}
	}
	return nil
}

// stop closes when no new step starts. Only three quick Ctrl-C stop an on exit.
func (s *scope) stop() <-chan struct{} {
	if s.cleanup {
		return s.task.r.Programs.Forced()
	}
	return s.task.r.Interrupted
}

// isHandling tells whether a failure is still open, here or in the lines that led here.
func (s *scope) isHandling() bool { return s.handling || s.cause != (diagnostic.Text{}) }

func (s *scope) step(step syntax.Step) error {
	switch step := step.(type) {
	case *syntax.Run:
		return s.run(step)
	case *syntax.Assign:
		v, err := s.value(step.Value, step.At, s.frame.IsSecret(&step.Name))
		if err != nil {
			return err
		}
		if err := s.frame.Assign(step, v); err != nil {
			return err
		}
		return s.hideValue(&step.Name)
	case *syntax.EnvSet:
		v, err := s.value(step.Value, step.At, s.frame.IsSecret(&step.Name))
		if err != nil {
			return err
		}
		s.frame.SetEnv(step, v)
		return s.hideValue(&step.Name)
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
	case *syntax.Fail:
		text, err := s.frame.Join(step.Text.Parts)
		if err != nil {
			return err
		}
		return &failure{problem: diagnostic.Make(diagnostic.OwnMessage, step.At, text.Text()).WithCause(s.cause)}
	case *syntax.OnExit:
		s.exits = append(s.exits, step)
		return nil
	case *syntax.Return:
		return s.giveBack(step)
	case *syntax.Action:
		if step.Form == syntax.ListAdd {
			item, err := s.frame.Add(step)
			s.task.r.hide(item.Secrets())
			return err
		}
	}
	return &failure{problem: plan.UnknownStep(step)}
}

// hideValue tells the screen the secrets of a new value before a program can write them.
func (s *scope) hideValue(name *syntax.Name) error {
	v, err := s.frame.Name(name)
	if err == nil {
		s.task.r.hide(v.Secrets())
	}
	return err
}

func (s *scope) value(e syntax.Expr, at diagnostic.Place, secret bool) (value.Value, error) {
	if check.IsPipe(e) {
		return s.pipeText(e.Place())
	}
	capture, ok := e.(*syntax.Capture)
	if !ok {
		return s.frame.Expr(e)
	}
	return s.command(invocation{command: &capture.Command, at: at, timeout: capture.Timeout, keep: true, capture: true, secret: secret})
}

func (s *scope) giveBack(step *syntax.Return) error {
	if step.Value == nil {
		return &returned{}
	}
	v, err := s.frame.Expr(step.Value)
	if err != nil {
		return err
	}
	return &returned{v}
}

// side gives the number of the branch that runs, len(Branches) for else, and -1 for none.
func (s *scope) side(step *syntax.If) (int, error) {
	for i, branch := range step.Branches {
		yes, err := s.frame.Question(branch.Question)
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
	side, known := s.task.chosen[step]
	if !known {
		var err error
		if side, err = s.side(step); err != nil {
			return err
		}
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
		if why, found := s.frame.Difference(branch.Question); found {
			s.task.skipped.Add(why.Name, why.Got.Text(), why.Wanted.Text())
			return
		}
	}
}

func (s *scope) repeat(step *syntax.For) error {
	list, err := s.frame.Expr(step.Items)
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
		k.r.hide(item.Secrets())
		s.frame.Set(step.Name.Name, item)
		k.setItem(terminal.Item{Text: item.Text().Clear(), Number: i + 1, Total: len(items)})
		if err := s.steps(step.Body.Steps); err != nil {
			return err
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
	v, err := s.frame.Expr(e)
	if err != nil {
		return folder{}, err
	}
	where := folder{path: s.frame.Path(v), shown: v.Text(), hasSecret: len(v.Secrets()) > 0, from: e}
	found, err := system.FolderExists(where.path)
	if err != nil {
		return folder{}, &failure{problem: s.frame.ExplainPath(err, where.shown, e.Place()), firm: true}
	}
	if found {
		return where, nil
	}
	d := diagnostic.Make(diagnostic.FolderMissing, e.Place(), where.shown).Suggest(s.frame.Nearest(where.shown))
	return folder{}, &failure{problem: d, firm: true}
}

func (s *scope) print(step *syntax.Print) error {
	v, err := s.frame.Expr(step.Value)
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
	if s.task.isParallel() {
		return s.task.view.Name
	}
	return ""
}

func (s *scope) run(step *syntax.Run) error {
	keep := s.task.r.Plan.World.Project.UsesOutput(step)
	output, err := s.command(invocation{
		command: &step.Command, at: step.At, quiet: step.Quiet, stdin: step.Stdin, timeout: step.Timeout, keep: keep,
	})
	if err == nil && step.Then == nil {
		return nil
	}
	if keep {
		defer s.frame.WithOutput(output)()
	}
	if err == nil {
		return s.steps(step.Then.Steps)
	}
	return s.handle(err, &step.Command, step.OnError)
}

// handle runs an on error. After it, the task goes on.
func (s *scope) handle(err error, command *syntax.Command, block *syntax.Block) error {
	f := asFailure(err)
	if f == nil || f.firm || block == nil {
		return err
	}
	before, isInside := s.cause, s.isHandling()
	s.cause = f.problem.MessageText()
	defer func() { s.cause = before }()
	err = s.steps(block.Steps)
	_, isReturn := errors.AsType[*returned](err)
	if err != nil && !isReturn {
		return err
	}
	// An on error inside another one, or in an on exit, runs while the first failure is still open.
	if !isInside && !s.cleanup {
		s.task.r.Screen.Handled(s.task.view.Name)
	}
	if isReturn {
		return err
	}
	if check.IgnoresFailure(block) {
		s.task.ignored = append(s.task.ignored, s.shown(command, f))
	}
	return nil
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

func reason(d diagnostic.Problem) diagnostic.Text {
	switch d.ID {
	case diagnostic.NotInstalled:
		return diagnostic.Say("not installed")
	case diagnostic.RunTimeout, diagnostic.CheckTimeout:
		return diagnostic.Say("out of time")
	}
	return diagnostic.Say("exit code <code>", diagnostic.Count(d.Code))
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
		inside.cleanup, inside.limit, inside.folder, inside.exits = true, nil, folder{}, nil
		err := inside.steps(exit.Body.Steps)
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
