package run

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/engine/plan"
	"github.com/is-equal/dale/internal/engine/process"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/language/value"
	"github.com/is-equal/dale/internal/terminal"
)

const (
	notFoundCode    = 127
	defaultInterval = time.Second
	maxOutput       = 16 << 20 // of a value; stdout file has no limit
)

// invocation is a command with what its block says.
type invocation struct {
	command *syntax.Command
	at      diagnostic.Place
	quiet   bool
	stdin   *syntax.Stdin
	timeout *syntax.Duration
	keep    bool // the standard output is a value
	capture bool // name = run …
	secret  bool // the name hides the output, also when the program fails
}

// command runs a program or a function, and gives its output or what it returns.
func (s *scope) command(i invocation) (value.Value, error) {
	if i.timeout == nil {
		return s.start(i)
	}
	inside := *s
	mine := &limit{s.task.r.Now().Add(i.timeout.Value)}
	inside.limit = nearest(s.limit, mine)
	output, err := inside.start(i)
	if isExpired(err, mine) {
		return output, s.commandFailure(i, diagnostic.New(diagnostic.RunTimeout, i.at, written(i.command), i.timeout.Raw))
	}
	return output, err
}

func nearest(a, b *limit) *limit {
	if a != nil && a.at.Before(b.at) {
		return a
	}
	return b
}

func isExpired(err error, l *limit) bool {
	var late *expired
	return errors.As(err, &late) && late.limit == l
}

func written(c *syntax.Command) string {
	words := make([]string, len(c.Words))
	for i, word := range c.Words {
		words[i] = word.Raw
	}
	return strings.Join(words, " ")
}

func (s *scope) start(i invocation) (value.Value, error) {
	if call := s.task.r.Plan.World.Project.CallOf(i.command); call != nil {
		return s.call(i, call)
	}
	return s.program(i)
}

func (s *scope) call(i invocation, call *check.Call) (value.Value, error) {
	given, err := s.frame.Arguments(call.Function.Params, call.Args)
	if err != nil {
		return value.Value{}, err
	}
	rest, err := s.frame.Words(call.Rest)
	if err != nil {
		return value.Value{}, err
	}
	inside := &scope{
		task: s.task, frame: s.frame.Enter(rest), name: call.Function.Decl.Name.Name,
		calls: append([]caller{{s.name, i.at}}, s.calls...),
		quiet: s.quiet || i.quiet, secret: s.secret || i.secret, tries: s.tries, limit: s.limit, cleanup: s.cleanup,
	}
	for _, declared := range call.Function.Decl.Env {
		err := inside.frame.Declare(declared)
		if eval.IsMissing(err) {
			err = diagnostic.New(diagnostic.EnvMissing, diagnostic.Place{}, s.task.plan.Name(), declared.Name.Name)
		}
		if err != nil {
			return value.Value{}, err
		}
	}
	if err := inside.frame.Bind(call.Function.Params, given); err != nil {
		return value.Value{}, err
	}
	s.task.r.hide(inside.frame.Secrets())
	return inside.body(call.Function.Decl.Body.Steps)
}

// body runs a function to its end, with its on exit.
func (s *scope) body(steps []syntax.Step) (value.Value, error) {
	err := s.steps(steps)
	cleaning := s.cleanUp()
	var back *returned
	worked := err == nil || errors.As(err, &back)
	if worked && cleaning != nil {
		return value.Value{}, cleaning
	}
	if cleaning != nil {
		s.task.r.Screen.Error(cleaning.text())
	}
	if back != nil {
		return back.value, nil
	}
	if f := asFailure(err); f != nil && f.firm {
		// For the line that called the function, every failure inside it is the same.
		loose := *f
		loose.firm = false
		return value.Value{}, &loose
	}
	return value.Value{}, err
}

func (s *scope) program(i invocation) (value.Value, error) {
	words, err := s.frame.Words(i.command.Words)
	if err != nil {
		return value.Value{}, err
	}
	if i.command.Folder != nil {
		inside := *s
		if inside.folder, err = s.open(i.command.Folder); err != nil {
			return value.Value{}, err
		}
		s = &inside
	}
	if len(words) == 0 || words[0].Reveal() == "" {
		d := diagnostic.New(diagnostic.NotInstalled, i.at, "an empty name").Because("the list has no program")
		d.Code = notFoundCode
		return value.Value{}, &failure{problem: d}
	}
	texts := make([]string, len(words))
	for n, word := range words {
		texts[n] = word.Reveal()
	}
	if check.ShellHides(texts) {
		refused := s.commandFailure(i, diagnostic.New(diagnostic.ShellCommand, i.at))
		refused.firm = true
		return value.Value{}, refused
	}
	name := words[0].String()
	file, found := s.frame.Env.LookPath(s.where(), texts[0])
	if !found {
		missing := plan.ProgramFile{Path: file, HasSecret: s.folder.hasSecret || len(words[0].Secrets()) > 0}
		d := plan.CannotRun(s.task.r.Plan.World.Project, name, missing, i.at)
		d.Code = notFoundCode
		return value.Value{}, s.commandFailure(i, d)
	}
	input, err := s.input(i.stdin)
	if err != nil {
		return value.Value{}, err
	}
	if file, ok := input.(*os.File); ok && i.stdin.File {
		defer file.Close()
	}
	return s.launch(i, path.Base(strings.ReplaceAll(name, `\`, "/")), input, process.Command{Path: file, Args: texts[1:]})
}

func (s *scope) where() string {
	if s.folder.path == "" {
		return s.task.r.Plan.World.Root
	}
	return s.folder.path
}

func (s *scope) input(in *syntax.Stdin) (io.Reader, error) {
	if in == nil {
		return nil, nil
	}
	if check.IsPipe(in.Value) {
		return s.pipe(in.Value.Place())
	}
	v, err := s.frame.Expr(in.Value)
	if err != nil {
		return nil, err
	}
	if in.File {
		file, err := os.Open(s.frame.Path(v))
		if err != nil {
			return nil, &failure{problem: diagnostic.New(diagnostic.FileMissing, in.Value.Place(), v.String()).Suggest(s.frame.Nearest(v.String()))}
		}
		return file, nil
	}
	text := v.Reveal()
	if v.Kind() == value.List {
		text = value.Join(v, value.NewText("\n")).Reveal()
	}
	return strings.NewReader(text), nil
}

// launch starts the program and waits for it.
func (s *scope) launch(i invocation, name string, input io.Reader, c process.Command) (value.Value, error) {
	k := s.task
	w := s.wires(i, name)
	c.Dir, c.Env, c.Cleanup = s.where(), s.frame.Env.Environ(), s.cleanup
	c.Stdout, c.Stderr = w.out, w.err
	if input != nil {
		c.Stdin = input
	}
	if file, ok := input.(*os.File); ok {
		c.Stdin = file
	}
	c.Keyboard = w.isDirect && input == nil
	if s.limit != nil {
		c.Timeout = max(time.Millisecond, s.limit.at.Sub(k.r.Now()))
	}
	k.show(w.step(k.r.Now()), s.tries)
	if w.isDirect {
		k.r.Screen.Suspend()
		defer k.r.Screen.Resume()
	}
	running, err := k.r.Programs.Start(c, process.UnitID(k.plan.Number))
	if errors.Is(err, process.ErrInterrupted) {
		w.close(false)
		return value.Value{}, errInterrupted
	}
	if err != nil {
		w.close(false)
		return value.Value{}, s.commandFailure(i, diagnostic.New(diagnostic.CannotStart, i.at, name))
	}
	k.begin(running)
	k.cleaningBegan = k.cleaningBegan || s.cleanup
	ended := make(chan struct{})
	go func() {
		select {
		case <-w.refused:
			running.Stop(0)
		case <-ended:
		}
	}()
	exit, used := running.Wait()
	close(ended)
	k.end(used)

	interrupted := s.wasInterrupted(exit, w.isDirect)
	w.close(exit.Code != 0 && !interrupted && !w.tooBig)
	if interrupted {
		return value.Value{}, errInterrupted
	}
	if exit.TimedOut {
		return value.Value{}, &expired{s.limit}
	}
	if w.tooBig {
		d := diagnostic.New(diagnostic.TooBig, i.at)
		d.Message = "the output of " + name + " is too big"
		return value.Value{}, s.commandFailure(i, d.Because(syntax.Advice("a name keeps up to 16 MB, and stdout file takes any size", syntax.FormStdoutFile)))
	}
	output := w.output(s, i)
	if exit.Code != 0 {
		return output, s.commandFailure(i, exitDiagnostic(i.at, name, exit))
	}
	if exit.Err != nil {
		d := diagnostic.New(diagnostic.CannotStart, i.at, name).Because(exit.Err.Error())
		d.Message = name + " did not end well"
		return output, s.commandFailure(i, d)
	}
	if i.keep && !utf8.Valid(w.kept.Bytes()) {
		return value.Value{}, notUTF8("the output of "+name, i.at)
	}
	return output, nil
}

// wasInterrupted waits for the Ctrl-C of the terminal, because a program can get it, and end, before
// dale reads its own. An on error or the next step would then start after it.
func (s *scope) wasInterrupted(exit process.Exit, isDirect bool) bool {
	if !isDirect || isClosed(s.stop()) {
		return isClosed(s.stop())
	}
	s.task.r.Settle()
	var wait time.Duration
	switch {
	case exit.Interrupted || exit.Code == ctrlCCode:
		wait = time.Second
	case exit.Code != 0:
		wait = 50 * time.Millisecond
	}
	select {
	case <-s.stop():
		return true
	case <-time.After(wait):
		return isClosed(s.stop())
	}
}

func exitDiagnostic(at diagnostic.Place, name string, exit process.Exit) diagnostic.Problem {
	d := diagnostic.New(diagnostic.CommandFailed, at, name, strconv.Itoa(exit.Code))
	if exit.Signal != 0 {
		d.Message = name + " stopped by signal " + strconv.Itoa(exit.Signal)
	}
	d.Code = exit.Code
	return d
}

func (k *task) show(step terminal.Step, tries *lastOutput) {
	if tries != nil {
		step = tries.step
	}
	k.update(func(v *terminal.Task) { v.State, v.Step = terminal.Running, step })
}

// commandFailure adds what a person cannot see in the line: who called it, the values and the folder.
func (s *scope) commandFailure(i invocation, d diagnostic.Problem) *failure {
	var lines []string
	if d.Cause != "" {
		lines = append(lines, d.Cause)
	}
	for _, c := range s.calls {
		lines = append(lines, "called from "+c.name+", at "+c.at.File+":"+strconv.Itoa(c.at.Line)+":"+strconv.Itoa(c.at.Column))
	}
	from := i.command.Folder
	if from == nil {
		from = s.folder.from
	}
	names := namesOf(from, i.command.Words)
	if len(s.calls)+len(names) == 0 {
		return &failure{problem: d}
	}
	for _, name := range names {
		if v, err := s.frame.Name(name); err == nil {
			lines = append(lines, name.Name+" is "+shown(v))
		}
	}
	if s.folder.shown != "" {
		lines = append(lines, "folder: "+s.folder.shown)
	}
	return &failure{problem: d.Because(strings.Join(lines, "\n")), source: withoutBlock(s.task.r.Sources[i.at.File], i.at.Line)}
}

// withoutBlock takes the { of the block of a command out of its last line.
func withoutBlock(source string, line int) string {
	lines := strings.Split(source, "\n")
	if line < 1 || line > len(lines) {
		return source
	}
	last := diagnostic.LastLine(lines, line)
	lines[last-1] = strings.TrimSuffix(strings.TrimRight(lines[last-1], " \t\r"), "{")
	return strings.Join(lines, "\n")
}

// namesOf gives each value of a command and of its folder, once.
func namesOf(folder syntax.Expr, words []syntax.Word) []*syntax.Name {
	var names []*syntax.Name
	seen := map[string]bool{}
	add := func(name *syntax.Name) {
		if name != nil && !seen[name.Name] {
			seen[name.Name] = true
			names = append(names, name)
		}
	}
	switch folder := folder.(type) {
	case *syntax.Name:
		add(folder)
	case *syntax.Text:
		for _, part := range folder.Parts {
			add(part.Name)
		}
	}
	for _, word := range words {
		for _, part := range word.Parts {
			add(part.Name)
		}
		add(word.Spread)
	}
	return names
}

func shown(v value.Value) string {
	switch v.Kind() {
	case value.Text:
		return diagnostic.Quoted(v.String())
	case value.List:
		items := make([]string, len(v.Items()))
		for i, item := range v.Items() {
			items[i] = shown(item)
		}
		return "[" + strings.Join(items, ", ") + "]"
	}
	return v.String()
}

// wires is where the output of one program goes.
type wires struct {
	out, err *process.Sink
	isDirect bool // the program writes to the terminal of dale
	kind     terminal.StepKind
	kept     *bytes.Buffer
	screen   *terminal.Output
	tries    *lastOutput
	// refused closes when dale takes no more output: it is too big, or its reader is gone.
	refused chan struct{}
	refuse  func()
	tooBig  bool
}

func (w *wires) keep(b []byte) {
	if w.kept.Len()+len(b) > maxOutput {
		w.tooBig = true
		w.refuse()
	}
	if !w.tooBig {
		w.kept.Write(b)
	}
}

// direct gives the program the outputs of dale. Raw sees whether the last line has an end, so that
// an error of dale does not join it.
func (w *wires) direct(r *runner) {
	w.out, w.err = process.Direct(r.Out), process.Direct(r.Err)
	raw := r.Screen.Raw()
	if raw == nil {
		return
	}
	w.err = process.Collect(func(b []byte) {
		if raw(b) != nil {
			w.refuse()
		}
	})
	if r.oneOutput {
		w.out = w.err
	}
}

func (s *scope) wires(i invocation, name string) *wires {
	r, k := s.task.r, s.task
	w := &wires{kept: &bytes.Buffer{}, kind: terminal.Direct, tries: s.tries, refused: make(chan struct{})}
	w.refuse = sync.OnceFunc(func() { close(w.refused) })
	keep := process.Collect(w.keep)
	hidden := i.quiet || s.quiet
	if !hidden && !k.isParallel() {
		w.isDirect = true
		w.direct(r)
		if i.keep {
			w.out = keep
		}
		if i.capture && !i.secret && !s.secret {
			w.screen = r.Screen.Program(terminal.Program{Task: k.view.Name, Name: name, Kind: terminal.Hidden})
			w.out = process.Collect(func(b []byte) {
				w.keep(b)
				w.screen.Write(terminal.Stdout, b)
			})
		}
		return w
	}
	w.kind = terminal.Hidden
	if !hidden {
		w.kind = terminal.Named
	}
	w.screen = r.Screen.Program(terminal.Program{Task: k.view.Name, Name: name, Kind: w.kind})
	to := func(stream terminal.Stream) *process.Sink {
		return process.Collect(func(b []byte) { w.screen.Write(stream, b) })
	}
	w.out, w.err = to(terminal.Stdout), to(terminal.Stderr)
	if r.oneOutput {
		w.err = w.out
	}
	if i.keep {
		w.out, w.err = keep, to(terminal.Stderr)
	}
	return w
}

func (w *wires) step(now time.Time) terminal.Step { return terminal.Step{Kind: w.kind, Start: now} }

func (w *wires) close(failed bool) {
	if w.screen == nil {
		return
	}
	if w.tries != nil {
		w.tries.keep(w.screen, failed)
		return
	}
	w.screen.Close(failed)
}

// output is the text without its last line break.
func (w *wires) output(s *scope, i invocation) value.Value {
	if !i.keep {
		return value.Value{}
	}
	text, cut := strings.CutSuffix(w.kept.String(), "\n")
	if cut {
		text = strings.TrimSuffix(text, "\r")
	}
	return value.NewText(text)
}
