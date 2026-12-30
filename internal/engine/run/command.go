package run

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/engine/plan"
	"github.com/is-equal/dale/internal/engine/process"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/language/value"
	"github.com/is-equal/dale/internal/system"
	"github.com/is-equal/dale/internal/terminal"
)

const (
	cannotRunCode   = 126 // of a file that is there and cannot run, as a shell gives (POSIX)
	notFoundCode    = 127
	noReaderCode    = 141 // of a program that SIGPIPE ended, also from a shell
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
	handled bool // the on error uses the output, so dale does not show it too
}

// command runs a program or a function, and gives its output or what it returns.
func (s *scope) command(i invocation) (value.Value, error) {
	if i.command.Folder != nil {
		where, err := s.open(i.command.Folder)
		if err != nil {
			return value.Value{}, err
		}
		defer s.frame.In(where)()
	}
	if i.timeout == nil {
		return s.start(i)
	}
	inside := *s
	mine := &limit{s.task.r.Now().Add(i.timeout.Value), s.limit}
	inside.limit = nearest(s.limit, mine)
	output, err := inside.start(i)
	if late := expiredBy(err, mine); late != nil {
		d := diagnostic.New(diagnostic.RunTimeout, i.at, i.command.Written(), i.timeout.Raw).WithCause(late.lastTry)
		return output, s.commandFailure(i, d)
	}
	return output, err
}

func nearest(a, b *limit) *limit {
	if a != nil && a.at.Before(b.at) {
		return a
	}
	return b
}

// expiredBy gives nil if something else than this limit ended the steps.
func expiredBy(err error, l *limit) *expired {
	if late, ok := errors.AsType[*expired](err); ok && late.limit == l {
		return late
	}
	return nil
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
	// A function gets all that is around its call, except what is of the steps of its caller.
	inside := *s
	inside.exits, inside.cause = nil, diagnostic.Text{}
	inside.frame, inside.name = s.frame.Enter(rest), call.Function.Decl.Name.Name
	inside.calls = append([]caller{{s.name, i.at}}, s.calls...)
	inside.quiet, inside.secret, inside.handling = s.quiet || i.quiet, s.secret || i.secret, s.isHandling()
	for _, line := range check.Header(call.Function.Params, call.Function.Decl.Env) {
		if err := inside.header(line, given, i.at); err != nil {
			return value.Value{}, err
		}
	}
	v, isGiven, err := inside.body(call.Function.Decl.Body.Steps)
	if err == nil && i.capture && !isGiven {
		// The check refuses it too. An empty text in the place of the value could name another folder.
		return value.Value{}, diagnostic.New(diagnostic.NoReturn, call.Function.Decl.Name.At, inside.name)
	}
	return v, err
}

// header gives a param or a variable of a function its value. at is the line of the call.
func (s *scope) header(line check.HeaderLine, given map[string]value.Value, at diagnostic.Place) error {
	if line.Param != nil {
		return s.frame.Bind([]check.Variable{*line.Param}, given)
	}
	return s.declare(line.Env, at)
}

// declare reads a variable of the environment. at is the line that needs it. No on error handles its failure, because the
// plan refuses the whole call for the same mistake if it knows that the line runs.
func (s *scope) declare(decl *syntax.EnvDecl, at diagnostic.Place) error {
	err := s.frame.Declare(decl)
	if eval.IsMissing(err) {
		err = plan.MissingVariable(at, s.task.plan.Name(), decl.Name.Name)
	}
	f := asFailure(err)
	if f == nil {
		return nil
	}
	if f.problem.Place == (diagnostic.Place{}) {
		f.problem.Place = at
	}
	f.problem = s.withCallers(f.problem)
	f.final = true
	return f
}

// body runs a function to its end, with its on exit. isGiven tells whether a return gave a value.
func (s *scope) body(steps []syntax.Step) (v value.Value, isGiven bool, err error) {
	err = s.steps(steps)
	cleaning := s.cleanUp()
	var back *returned
	worked := err == nil || errors.As(err, &back)
	if worked && cleaning != nil {
		return value.Value{}, false, cleaning
	}
	if cleaning != nil {
		s.sayCleaning(cleaning.text())
	}
	if back != nil {
		//lint:ignore nilerr the error is the return of the function, and not a failure
		return back.value, back.isGiven, nil
	}
	if f := asFailure(err); f != nil && f.firm {
		// For the line that called the function, every failure inside it is the same.
		loose := *f
		loose.firm = false
		return value.Value{}, false, &loose
	}
	return value.Value{}, false, err
}

func (s *scope) program(i invocation) (value.Value, error) {
	s.task.arrived()
	if !i.capture || !s.task.opening {
		s.task.r.worked.Store(true)
	}
	words, err := s.frame.Words(i.command.Words)
	if err != nil {
		return value.Value{}, err
	}
	start, err := s.frame.Start()
	if err != nil {
		return value.Value{}, err
	}
	if len(words) == 0 || words[0].Reveal() == "" {
		d := diagnostic.Make(diagnostic.NotInstalled, i.at, diagnostic.Say("an empty name")).WithCause(diagnostic.Say("the list has no program"))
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
	name := words[0].Text()
	shortName := s.task.r.Plan.World.Shortened(name, lastName(name))
	file, found := s.frame.Env.LookPath(start, texts[0])
	if !found {
		world := s.task.r.Plan.World
		missing := plan.ProgramFile{
			Path: file, System: world.System.Name, HasSecret: s.frame.Here().HasSecret() || words[0].HasSecret(),
			Moved: s.task.r.Plan.MovedProgram(i.command.Words[0].At, file),
		}
		if here := s.frame.Here(); !here.IsRoot() && !s.isLong(i) { // the long form already names the folder
			missing.Folder = s.frame.Shown(here)
		}
		d := plan.CannotRun(world.Project, name, missing, i.at)
		d.Code = notFoundCode
		if d.ID == diagnostic.CannotStart {
			d.Code = cannotRunCode
		}
		return value.Value{}, s.commandFailure(i, d)
	}
	if slices.ContainsFunc(texts[1:], func(text string) bool { return strings.Contains(text, "\x00") }) {
		return value.Value{}, s.commandFailure(i, diagnostic.Make(diagnostic.NullByte, i.at, shortName))
	}
	input, err := s.input(i.stdin)
	if err != nil {
		return value.Value{}, err
	}
	if file, ok := input.(*os.File); ok && i.stdin.File {
		defer file.Close()
	}
	return s.launch(i, shortName, input, process.Command{Path: file, Args: texts[1:], Dir: start})
}

// lastName gives the name of a program without its folders.
func lastName(program diagnostic.Text) diagnostic.Text {
	path := program.Raw()
	return program.Slice(strings.LastIndexAny(path, `/\`)+1, len(path))
}

func (s *scope) input(in *syntax.Stdin) (io.Reader, error) {
	if in == nil {
		return nil, nil
	}
	if check.IsPipe(in.Value) {
		return s.pipe(in.Value.Place())
	}
	v, err := s.frame.Expr(in.Value, s.over)
	if err != nil {
		return nil, err
	}
	if in.File {
		path, err := s.frame.Path(v)
		if err != nil {
			return nil, err
		}
		file, err := system.OpenToRead(path)
		if err != nil {
			return nil, &failure{problem: s.frame.ExplainPath(err, v.Text(), in.Value.Place())}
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
func (s *scope) launch(i invocation, name diagnostic.Text, input io.Reader, c process.Command) (value.Value, error) {
	k := s.task
	w := s.wires(i, name)
	c.Env, c.Cleanup, c.Name = s.frame.Env.EnvironIn(c.Dir), s.cleanup, name.String()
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
	s.showStep(terminal.Step{Kind: w.kind, Start: k.r.Now()})
	resume := func() {}
	if w.isDirect {
		k.r.Screen.Suspend()
		resume = sync.OnceFunc(k.r.Screen.Resume)
	}
	defer resume()
	if err := s.written(); err != nil {
		w.close(false)
		return value.Value{}, err
	}
	running, err := k.r.Programs.Start(c, process.UnitID(k.plan.Number))
	if errors.Is(err, process.ErrInterrupted) {
		w.close(false)
		return value.Value{}, errInterrupted
	}
	if err != nil {
		w.close(false)
		return value.Value{}, s.commandFailure(i, startProblem(err, name, s.folderOfProgram(), i.at, c))
	}
	k.begin(running)
	k.cleaningBegan = k.cleaningBegan || s.cleanup
	exit, used := waitProgram(running, w.refused)
	k.end(used)

	interrupted := s.wasInterrupted(exit, w.isDirect)
	failed := exit.Code != 0 && !interrupted && !w.tooBig
	if failed && s.owesOutput(i, exit) {
		resume() // it ends the line that the program left without an end
		s.showKept(w, name, exit.Cut)
	}
	if exit.Cut && w.screen != nil {
		w.screen.Cut()
	}
	// A program that the time cut in silence says nothing, so in a check the output of the try before it stays. What a
	// function that gives a secret kept can have the secret, as in owesOutput.
	w.close(failed && !s.secret && (!exit.TimedOut || w.wrote.Load()))
	if interrupted {
		return value.Value{}, errInterrupted
	}
	output := w.output(s, i)
	// Before the timeout and the code, which can be 0, because a part of the program can still be alive.
	if exit.Err != nil {
		d := diagnostic.Make(diagnostic.CannotStart, i.at, name).WithCause(diagnostic.Reason(exit.Err))
		return output, s.commandFailure(i, d.WithMessage(diagnostic.Say("<program> did not end well", name)))
	}
	if exit.TimedOut {
		return value.Value{}, &expired{limit: s.limit}
	}
	if w.tooBig {
		advice := syntax.Advice("a name keeps up to 16 MB, and stdout file takes any size", syntax.FormStdoutFile)
		d := diagnostic.Make(diagnostic.TooBig, i.at).WithMessage(diagnostic.Say("the output of <program> is too big", name))
		return value.Value{}, s.commandFailure(i, d.WithCause(diagnostic.FromFile(advice)))
	}
	if exit.Code != 0 {
		return output, s.commandFailure(i, exitDiagnostic(i.at, name, exit))
	}
	if i.keep && !utf8.Valid(w.kept.Bytes()) {
		return value.Value{}, notUTF8(diagnostic.Say("the output of <program>", name), i.at)
	}
	return output, nil
}

// owesOutput tells whether the person must see the kept output of a program that failed. After a timeout, @output is
// empty, so an on error that uses it cannot show it.
func (s *scope) owesOutput(i invocation, exit process.Exit) bool {
	isHandled := i.handled && !exit.TimedOut
	return i.keep && !isHandled && !i.secret && !s.secret
}

// showKept gives the kept output to the screen, which hides the secrets in it. It comes before w.close.
func (s *scope) showKept(w *wires, name diagnostic.Text, isCut bool) {
	o := w.screen
	if w.kind != terminal.Hidden {
		o = s.task.r.Screen.Program(terminal.Program{Task: s.task.view.Name, Name: name, Kind: terminal.Hidden})
		defer o.Close(true)
	}
	o.Write(terminal.Stdout, w.kept.Bytes())
	if w.kept.Len() > 0 {
		w.wrote.Store(true)
	}
	if isCut {
		o.Cut()
	}
}

func (s *scope) folderOfProgram() diagnostic.Text {
	if here := s.frame.Here(); !here.IsRoot() {
		return s.frame.Shown(here)
	}
	return diagnostic.Say("of the project")
}

// startProblem says why the system did not start a program.
func startProblem(err error, name, folder diagnostic.Text, at diagnostic.Place, c process.Command) diagnostic.Problem {
	cause := diagnostic.Reason(process.Cause(err))
	switch {
	case errors.Is(err, fs.ErrPermission) && !system.CanEnter(c.Dir):
		return diagnostic.Make(diagnostic.SystemRefused, at, folder, diagnostic.Say("entered"), cause)
	case nullVariable(c.Env) != "":
		return diagnostic.Make(diagnostic.NullByte, at, name).
			WithCause(diagnostic.Say("the variable <name> has a null byte (\\x00), and no system can give one to a program", diagnostic.Outside(nullVariable(c.Env))))
	case errors.Is(err, syscall.E2BIG):
		d := diagnostic.Make(diagnostic.TooManyArguments, at, name)
		d.Code = cannotRunCode // as Bash gives, because the file is there
		return d
	case errors.Is(err, syscall.ENOEXEC):
		return cannotRun(at, name, notAProgram(c.Path))
	case errors.Is(err, fs.ErrNotExist) && isGone(c.Dir):
		return eval.MissingFolder(at, folder, false, diagnostic.Text{})
	case errors.Is(err, fs.ErrNotExist):
		if why := missingInterpreter(c); why != (diagnostic.Text{}) {
			return cannotRun(at, name, why)
		}
		d := diagnostic.Make(diagnostic.CannotStart, at, name).WithCause(cause)
		d.Code = notFoundCode // the file went away after the search
		return d
	case errors.Is(err, fs.ErrPermission): // no right to run or read it, a folder, or a noexec disk
		return cannotRun(at, name, cause)
	}
	if why, ok := refusedFile(err, cause); ok {
		return cannotRun(at, name, why)
	}
	// The environment refused, such as with too many open files, and the file may run in a second try.
	return diagnostic.Make(diagnostic.CannotStart, at, name).WithCause(cause)
}

// cannotRun is for a file that is there and that the system refuses to start, such as a binary of another CPU, a script
// whose first line asks for a missing program, or a file on a noexec disk. Bash gives 126 for each of them.
func cannotRun(at diagnostic.Place, name, why diagnostic.Text) diagnostic.Problem {
	d := diagnostic.Make(diagnostic.CannotStart, at, name).WithCause(why)
	d.Code = cannotRunCode
	return d
}

// refusal is an error of one system about a file that is there and that the system does not start. Each system has its
// table, refusals, in a file of its own.
type refusal struct {
	err error
	// The words of the system have a mark in the place of the file, as "%1 is not a valid Win32 application." of
	// Windows, so dale gives its own.
	isForeign bool
}

// refusedFile gives why the system did not start a file that is there, and false for any other error. cause is the
// reason in the words of the system.
func refusedFile(err error, cause diagnostic.Text) (diagnostic.Text, bool) {
	for _, r := range refusals {
		if !errors.Is(err, r.err) {
			continue
		}
		if r.isForeign {
			return diagnostic.Say("the file cannot run on this system"), true
		}
		return cause, true
	}
	return diagnostic.Text{}, false
}

// isGone tells whether a step of the task deleted the folder of the program, because the in saw it before.
func isGone(folder string) bool {
	isThere, err := system.FolderExists(folder)
	return err == nil && !isThere
}

// notAProgram says why the system does not know the type of a file.
func notAProgram(path string) diagnostic.Text {
	switch isText, isEmpty := system.IsText(path); {
	case isEmpty:
		return diagnostic.Say("the file is empty")
	case isText:
		return diagnostic.Say("the file has no first line that says what runs it, such as #!/bin/sh")
	}
	return diagnostic.Say("the file cannot run on this system")
}

func nullVariable(env []string) string {
	i := slices.IndexFunc(env, func(line string) bool { return strings.Contains(line, "\x00") })
	if i < 0 {
		return ""
	}
	name, _, _ := strings.Cut(env[i], "=")
	return name
}

// missingInterpreter is for the "no such file" of the system about a script that is there. It is empty if the program of
// the first line is not the reason.
func missingInterpreter(c process.Command) diagnostic.Text {
	program := system.Interpreter(c.Path)
	if program == "" {
		return diagnostic.Text{}
	}
	if strings.HasSuffix(program, "\r") {
		return diagnostic.Say("the first line of the file asks for <program>, because its lines end in CRLF. Save the file with LF", diagnostic.Value(program))
	}
	if found, err := system.FileExists(system.Resolve(c.Dir, program)); found || err != nil {
		return diagnostic.Text{}
	}
	return diagnostic.Say("the first line of the file asks for <program>, which does not exist", diagnostic.Value(program))
}

// wasInterrupted waits for the Ctrl-C of the terminal, because a program can get it, and end, before
// dale reads its own. An on error or the next step would then start after it. A program also sees before dale that the
// output has no reader any more.
func (s *scope) wasInterrupted(exit process.Exit, isDirect bool) bool {
	if !isDirect || isClosed(s.stop()) {
		return isClosed(s.stop())
	}
	s.task.r.Settle()
	var late time.Duration
	switch {
	case exit.Interrupted || exit.Code == ctrlCCode || exit.Code == noReaderCode && s.task.r.Screen.ReaderGone():
		late = time.Second
	case exit.Code != 0:
		late = 50 * time.Millisecond
	}
	_, err := wait(s, time.After(late))
	return errors.Is(err, errInterrupted)
}

func exitDiagnostic(at diagnostic.Place, name diagnostic.Text, exit process.Exit) diagnostic.Problem {
	d := diagnostic.Make(diagnostic.CommandFailed, at, name, diagnostic.Count(exit.Code))
	if exit.Signal != 0 {
		d = d.WithMessage(diagnostic.Say("<program> stopped by signal <signal>", name, diagnostic.Count(exit.Signal)))
	}
	d.Code = exit.Code
	return d
}

// commandFailure adds what a person cannot see in the line: who called it, the values and the folder.
func (s *scope) commandFailure(i invocation, d diagnostic.Problem) *failure {
	var lines []diagnostic.Text
	if d.Cause != "" {
		lines = append(lines, d.CauseText())
	}
	if s.task.r.Plan.World.Project.LooksLikeATask(i.command, s.task.plan.Name()) {
		lines = append(lines, diagnostic.Say("<name> is also a task, and run starts a program", diagnostic.FromFile(i.command.Words[0].Raw)))
		d = d.WithCause(diagnostic.Join(lines, "\n"))
	}
	lines = append(lines, s.callers()...)
	from, here := s.from(i), s.frame.Here()
	names := namesOf(from, i.command.Words)
	if !s.isLong(i) {
		return &failure{problem: d}
	}
	for _, name := range names {
		// A secret of its own name would show only that name again: TOKEN is "${TOKEN}".
		if v, err := s.frame.Name(name); err == nil && v.Text() != value.Mark(name.Name) {
			lines = append(lines, diagnostic.Say("<name> is <value>", diagnostic.FromFile(name.Name), eval.Shown(v)))
		}
	}
	if !here.IsRoot() {
		lines = append(lines, diagnostic.Say("folder: <path>", s.frame.Shown(here)))
	}
	source := s.task.r.Sources[i.at.File]
	source.Text = withoutBlock(source.Text, i.at.Line)
	return &failure{problem: d.WithCause(diagnostic.Join(lines, "\n")), source: source}
}

// from gives the folder of the command as the file writes it.
func (s *scope) from(i invocation) syntax.Expr {
	if i.command.Folder != nil {
		return i.command.Folder
	}
	return s.frame.Here().From
}

// isLong tells whether the line of the command does not say all to the person.
func (s *scope) isLong(i invocation) bool {
	return len(s.calls)+len(namesOf(s.from(i), i.command.Words)) > 0
}

// callers has a line for each call that led to this function, the nearest first.
func (s *scope) callers() []diagnostic.Text {
	var lines []diagnostic.Text
	for _, c := range s.calls {
		lines = append(lines, diagnostic.Say("called from <name>, at <file>:<line>:<column>",
			diagnostic.FromFile(c.name), diagnostic.FromFile(c.at.File), diagnostic.Count(c.at.Line), diagnostic.Count(c.at.Column)))
	}
	return lines
}

// withCallers adds the calls that led to this function to the cause. A call at the place of the problem says nothing
// more, as for a variable of the environment that a function needs at its call.
func (s *scope) withCallers(d diagnostic.Problem) diagnostic.Problem {
	lines := s.callers()
	if len(s.calls) > 0 && s.calls[0].at == d.Place {
		lines = lines[1:]
	}
	if len(lines) == 0 {
		return d
	}
	if d.Cause != "" {
		lines = append([]diagnostic.Text{d.CauseText()}, lines...)
	}
	return d.WithCause(diagnostic.Join(lines, "\n"))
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
	// The parser takes only a text or a name as a folder.
	//exhaustive:ignore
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

// wires is where the output of one program goes.
type wires struct {
	out, err *process.Sink
	isDirect bool // the program writes to the terminal of dale
	kind     terminal.StepKind
	kept     *bytes.Buffer
	screen   *terminal.Output
	wrote    atomic.Bool // tells whether screen got something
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
//
// The end of the reader of these outputs stops a program, but not one of an on exit, whose output then goes nowhere. So
// dale also writes the standard output of an on exit, because one that writes it itself ends or waits with the reader.
// What the program leaves behind then loses its output when dale ends. A file or /dev/null has no reader, so there the
// program writes itself, but not if both outputs are the same file.
func (w *wires) direct(r *runner, cleanup bool) {
	w.out, w.err = process.Direct(r.Out), process.Direct(r.Err)
	if raw := r.Screen.Raw(terminal.Stdout, true); raw != nil && cleanup && hasReader(r.Out) {
		w.out = process.Collect(func(b []byte) { _ = raw(b) }) // the screen keeps the error for the end of dale
	}
	raw := r.Screen.Raw(terminal.Stderr, r.oneOutput || !cleanup)
	if raw == nil {
		return
	}
	w.err = process.Collect(func(b []byte) {
		if raw(b) != nil && !cleanup {
			w.refuse()
		}
	})
	if r.oneOutput {
		w.out = w.err
	}
}

func (s *scope) wires(i invocation, name diagnostic.Text) *wires {
	r, k := s.task.r, s.task
	w := &wires{kept: &bytes.Buffer{}, kind: terminal.Direct, tries: s.tries, refused: make(chan struct{})}
	w.refuse = sync.OnceFunc(func() { close(w.refused) })
	keep := process.Collect(w.keep)
	hidden := i.quiet || s.quiet
	if !hidden && !k.plan.Parallel {
		w.isDirect = true
		w.direct(r, s.cleanup)
		if i.keep {
			w.out = keep
		}
		return w
	}
	w.kind = terminal.Hidden
	if !hidden {
		w.kind = terminal.Named
	}
	w.screen = r.Screen.Program(terminal.Program{Task: k.view.Name, Name: name, Kind: w.kind})
	to := func(stream terminal.Stream) *process.Sink {
		return process.Collect(func(b []byte) {
			w.wrote.Store(true)
			w.screen.Write(stream, b)
		})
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
