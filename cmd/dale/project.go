package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/engine/plan"
	"github.com/is-equal/dale/internal/engine/process"
	"github.com/is-equal/dale/internal/engine/run"
	"github.com/is-equal/dale/internal/engine/schedule"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/system"
	"github.com/is-equal/dale/internal/terminal"
)

const (
	fileName = "tasks.dale"
	maxFile  = 1 << 20
)

// project is the file of the folder, read and checked.
type project struct {
	root string
	// check is nil if the text has an error that makes the whole file uncertain.
	check    *check.Project
	problems []diagnostic.Problem
	warnings []diagnostic.Problem
	sources  map[string]diagnostic.Source
}

func load() (*project, error) {
	folder, err := realFolder()
	if errors.Is(err, fs.ErrNotExist) {
		return nil, diagnostic.New(diagnostic.FolderMissing, diagnostic.Place{}).WithMessage(diagnostic.Say("this folder does not exist any more")).
			WithCause(diagnostic.Say("something deleted it after the terminal opened it. Go to another folder and call dale again"))
	}
	if errors.Is(err, fs.ErrPermission) {
		return nil, closedAbove(err)
	}
	if err != nil {
		return nil, err
	}
	folder = filepath.ToSlash(folder)
	search, err := system.FindRoot(folder)
	if err != nil {
		return nil, fileProblem(err, folder)
	}
	if search.Root == "" {
		return nil, noFile(search, folder)
	}
	root := search.Root
	if root != folder {
		sayFile(fileIn(root))
	}
	data, err := readFile(fileIn(root))
	if err != nil {
		return nil, fileProblem(err, folder)
	}
	if len(data) > maxFile {
		return nil, diagnostic.New(diagnostic.TooBig, diagnostic.Place{}).WithMessage(diagnostic.Say(fileName + " is too big")).
			WithCause(diagnostic.Say("a file goes up to 1 MB"))
	}
	if !utf8.Valid(data) {
		return nil, diagnostic.Make(diagnostic.NotUTF8, diagnostic.Place{}, diagnostic.Say(fileName))
	}
	file, problems := syntax.Parse(fileName, string(data))
	p := &project{root: root, sources: map[string]diagnostic.Source{fileName: file.Excerpt()}}
	isUncertain := slices.ContainsFunc(problems, func(d diagnostic.Problem) bool { return !d.StopsOnlyItsTask() })
	isBrokenAtOnce := isUncertain && problems[0].Place.Line <= firstLine(string(data))
	hasWork := len(file.Tasks)+len(file.Functions)+len(file.Includes) > 0 // a private file, such as a .env, can begin as dale does
	if target := outsideTarget(root); target != "" && (isBrokenAtOnce || !hasWork) {
		return nil, diagnostic.New(diagnostic.NotExpected, diagnostic.Place{}).WithMessage(diagnostic.Say(fileName + " is not a dale file")).
			WithCause(diagnostic.Say("it is a link to <path>", shown(target)))
	}
	p.problems = file.WithSecrets(problems)
	if isUncertain {
		return p, nil
	}
	checked, found := check.Check(file)
	p.check = checked
	for _, d := range found {
		if d.Severity == diagnostic.Error {
			p.problems = append(p.problems, d)
			continue
		}
		p.warnings = append(p.warnings, d.OfFile())
	}
	// The check can find a second error in the statement of a written secret. WithSecrets also puts the errors in order. A
	// file with an error shows no warning, so the warnings of that statement never appear.
	p.problems = file.WithSecrets(p.problems)
	return p, nil
}

// problemsOf gives the errors of the file that stop the call of a task. The name is empty for a call without one.
func (p *project) problemsOf(task string) []diagnostic.Problem {
	if p.check == nil {
		return p.problems
	}
	called := p.check.Task(task)
	return slices.DeleteFunc(slices.Clone(p.problems), func(d diagnostic.Problem) bool { return !p.check.Stops(d, called) })
}

// realFolder gives the working folder without links, as git does. os.Getwd gives the PWD of the shell, and then the same
// folder can find another project, after a cd through a link. On macOS, only the second step fails in a deleted folder.
func realFolder() (string, error) {
	folder, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(folder)
}

// closedAbove is the error of a working folder below one that the user cannot enter. The search of a path stops at the
// first part that it cannot see, so the folder that refuses is the one above that part.
func closedAbove(err error) diagnostic.Problem {
	closed := diagnostic.Say("a folder above this one")
	if refused, ok := errors.AsType[*fs.PathError](err); ok {
		closed = shown(filepath.ToSlash(filepath.Dir(refused.Path)))
	}
	return diagnostic.Make(diagnostic.SystemRefused, diagnostic.Place{}, closed, diagnostic.Say("entered"),
		diagnostic.Say("dale needs it to find the real path of the folder where it runs")).
		WithNext(diagnostic.Say("give the permission back, or call dale from a folder outside it"))
}

func fileIn(folder string) string { return filepath.ToSlash(filepath.Join(folder, fileName)) }

// sayFile names a file of a folder above, before all else. The line goes to the error output, because the standard
// output has only what the tasks write. In a dale that another one started, the tasks chose the folder and no person did.
func sayFile(file string) {
	if os.Getenv(run.ParentVar) == "" {
		fmt.Fprintln(os.Stderr, fileName+": "+shown(system.FromHere(file)).String())
	}
}

func noFile(search system.Search, folder string) diagnostic.Problem {
	where := diagnostic.Say("dale looked in this folder and in the ones above, up to <folder>", shown(search.Last))
	if search.Last == folder {
		where = diagnostic.Say("dale looked only in this folder")
	}
	if search.OtherOwner {
		where = diagnostic.Say("<place>, because the folder above it belongs to another user", where)
	}
	return diagnostic.New(diagnostic.NoFile, diagnostic.Place{}).WithCause(where)
}

// fileProblem is the error of a tasks.dale that dale found and cannot use, or of a folder on the way to it.
func fileProblem(err error, folder string) diagnostic.Problem {
	cannotRead := func(path diagnostic.Text, why error) diagnostic.Problem {
		return diagnostic.Make(diagnostic.SystemRefused, diagnostic.Place{}, path, diagnostic.Say("read"), diagnostic.Reason(why))
	}
	refused, ok := errors.AsType[*system.Error](err)
	if !ok {
		return cannotRead(diagnostic.Say(fileName), err)
	}
	path := shown(refused.Path)
	if refused.Path == fileIn(folder) {
		path = diagnostic.Say(fileName)
	}
	if owners, ok := errors.AsType[*system.OtherOwnerError](err); ok {
		return diagnostic.Make(diagnostic.SystemRefused, diagnostic.Place{}, path, diagnostic.Say("used"),
			diagnostic.Say("it belongs to <user>, and its folder belongs to <other>", diagnostic.Outside(owners.File), diagnostic.Outside(owners.Folder))).
			WithNext(diagnostic.Say("if you trust the file, call dale in its folder, or give the file to the owner of the folder"))
	}
	if refused.ID == diagnostic.IsFolder {
		return diagnostic.Make(refused.ID, diagnostic.Place{}, path).WithCause(diagnostic.Say("dale needs a file with this name"))
	}
	if refused.Err == nil {
		return diagnostic.Make(refused.ID, diagnostic.Place{}, path)
	}
	return cannotRead(path, refused.Err)
}

// outsideTarget gives the file of a link that leaves the project, or nothing. dale does not show the text
// of such a file if it is not dale, because a stranger can link to a private file of the person.
func outsideTarget(root string) string {
	folder, err := filepath.EvalSymlinks(root)
	if err != nil {
		return ""
	}
	target, err := filepath.EvalSymlinks(filepath.Join(root, fileName))
	if err != nil {
		return ""
	}
	if inside, err := filepath.Rel(folder, target); err == nil && filepath.IsLocal(inside) {
		return ""
	}
	return target
}

// firstLine is the number of the first line that is not empty and not a comment.
func firstLine(source string) int {
	number := 0
	for line := range strings.Lines(source) {
		number++
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			break
		}
	}
	return number
}

// readFile reads at most one byte more than maxFile, because the file can come from a stranger.
func readFile(path string) ([]byte, error) {
	file, err := system.OpenToRead(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, maxFile+1))
}

func (p *project) showProblems(view terminal.Screen, problems []diagnostic.Problem) int {
	ofFile := make([]diagnostic.Problem, len(problems))
	for i, d := range problems {
		ofFile[i] = d.OfFile()
	}
	for _, text := range diagnostic.Texts(ofFile, p.sources) {
		view.Error(text)
	}
	return 2
}

// nothingRan is the error of a call without a task. Its task is only an example, the first of the list,
// because dale does not know which one is safe.
func (p *project) nothingRan() diagnostic.Problem {
	d := diagnostic.New(diagnostic.NothingRan, diagnostic.Place{})
	if len(p.check.Tasks) == 0 {
		return d.WithNext(diagnostic.Say("write a task in " + fileName))
	}
	return d.WithNext(diagnostic.Say("choose a task of the list and put its name after dale, as in \"dale <task>\".\nTo see only the list, run \"dale --help\"",
		taskText(p.check.Tasks[0])))
}

func (p *project) world(view terminal.Screen) *eval.World {
	world := eval.NewWorld(p.check, p.root, system.Detect(), time.Now, view.Hide)
	world.HasSecret = view.HasSecret
	return world
}

// machineMaker is a function because only a call that runs a task reads the machine.
type machineMaker func(now func() time.Time) schedule.Machine

func (p *project) runTask(view terminal.Screen, c call, newMachine machineMaker) int {
	world, env := p.world(view), system.NewEnv(runtime.GOOS, os.Environ())
	if task := p.check.Task(c.task); task != nil {
		plan.TellSecrets(world, env, task)
	}
	goal, err := goalOf(p.check, c, view.HasSecret)
	if err != nil {
		world.TellSecretsOfTheTop(env)
		return show(view, err, nil)
	}
	// An error of a variable comes before a param gets its value, and can have the same text.
	for _, given := range goal.Params {
		view.Hide(given.Secrets()...)
	}
	resources := os.Getenv("DALE_RESOURCES")
	if resources != "" && resources != "off" {
		return show(view, diagnostic.New(diagnostic.ResourcesValue, diagnostic.Place{}), nil)
	}
	goal.DryRun = c.dryRun
	planned, err := plan.Build(world, env, goal)
	if err != nil {
		return show(view, err, p.sources)
	}
	var tasks []*check.Task
	for _, task := range planned.Tasks {
		if !slices.Contains(tasks, task.Check) {
			tasks = append(tasks, task.Check)
		}
	}
	if err := p.warnLateQuestions(world, env, tasks); err != nil {
		return show(view, err, p.sources)
	}
	if err := plan.NoTaskAsProgram(p.check, planned.Uses); err != nil {
		return show(view, err, p.sources)
	}
	if c.dryRun {
		text, err := planned.TextWithSteps()
		if err != nil {
			return show(view, err, p.sources)
		}
		noteMoved(view, planned)
		p.noteWarnings(view, planned)
		if names := planned.MissingSecrets; len(names) > 0 {
			text = diagnostic.Say("<plan>\n\n<missing>", text, missingSecrets(names))
		}
		view.Note(diagnostic.Say("<plan>\n\nNothing was run.", text))
		return 0
	}
	if missing := plan.Require(p.check, planned.Uses); missing != nil {
		return show(view, missing, p.sources)
	}
	if planned.MissingFile != nil {
		return show(view, planned.MissingFile, nil)
	}
	pipe := system.Pipe{File: os.Stdin}
	if use := planned.Pipe; use != nil && use.Certain && !pipe.Exists() {
		return show(view, planned.PipeMissing(use.Task.Name(), diagnostic.Place{}), nil)
	}
	noteMoved(view, planned)
	p.noteWarnings(view, planned)
	code := p.start(view, planned, c, resources == "off", newMachine(time.Now))
	if planned.Pipe == nil && pipe.HasLeft() && !isGitHook() {
		view.Note(diagnostic.New(diagnostic.WarnPipe, diagnostic.Place{}, c.task).Shown())
	}
	return code
}

func missingSecrets(names []string) diagnostic.Text {
	shown := make([]diagnostic.Text, len(names))
	for i, name := range names {
		shown[i] = diagnostic.FromFile(name)
	}
	list := diagnostic.Join(shown, ", ")
	if len(names) == 1 {
		return diagnostic.Say("The real run needs a secret that is missing or empty: <name>", list)
	}
	return diagnostic.Say("The real run needs secrets that are missing or empty: <names>", list)
}

// isGitHook tells whether git started dale, because git always writes to the input of some hooks, such
// as pre-push. git gives GIT_PREFIX or GIT_DIR to the programs that it starts.
func isGitHook() bool {
	_, prefix := os.LookupEnv("GIT_PREFIX")
	_, folder := os.LookupEnv("GIT_DIR")
	return prefix || folder
}

func (p *project) start(view terminal.Screen, planned *plan.Plan, c call, off bool, machine schedule.Machine) int {
	programs := process.New(process.Options{})
	if startsProgram(planned) {
		programs.Prepare()
	}
	signals := watchSignals(programs, view)
	defer signals.stop()

	gate := &run.Gate{
		Machine: machine, Now: time.Now, Blind: func() { view.Note(diagnostic.New(diagnostic.WarnMeasure, diagnostic.Place{}).Shown()) },
		Policy: schedule.Policy{Off: off, Nested: os.Getenv(run.ParentVar) != ""},
	}
	o := run.Options{
		Plan: planned, Screen: view, Programs: programs, Gate: gate, Interrupted: signals.interrupted, StoppedBy: signals.stoppedBy, Pressed: signals.again, Settle: signals.settle, Now: time.Now,
		Confirmed: c.confirm, Next: nextStep(runtime.GOOS, p.check.Task(c.task), c, planned.Pipe != nil, view.HasSecret), Sources: p.sources, Out: os.Stdout, Err: os.Stderr,
		Pipe: system.Pipe{File: os.Stdin},
	}
	gate.Alone = func(err error) {
		// In the other calls nothing changes for the person, and on a read-only disk the line comes each time.
		if !off && (planned.HasParallel() || errors.Is(err, schedule.ErrBusy)) {
			view.Note(diagnostic.Make(diagnostic.WarnCache, diagnostic.Place{}, cacheReason(err)).Shown())
		}
	}
	store, err := openStore(signals.interrupted)
	if err == nil {
		ledger := store.Ledger()
		defer func() { _ = ledger.Close() }() // the next dale removes the claims that a dead one left
		gate.Ledger = ledger
		if size, err := machine.Read(); err == nil {
			sum := sha256.Sum256([]byte(p.sources[fileName].Text))
			history := store.History(
				schedule.Project{Folder: p.root, Source: hex.EncodeToString(sum[:])},
				schedule.MachineSize{Cores: size.Cores, Memory: size.Total}, time.Now,
			)
			defer func() { _ = history.Write() }() // without it, only the next forecast is worse
			o.History = history
		}
	} else {
		gate.Alone(err)
	}
	defer gate.Close() // before the ledger, which it uses
	code := run.Run(o)
	*c.byCtrlC = code == ctrlC.Code && signals.gotCtrlC()
	return withLeft(view, code, programs.Close())
}

// withLeft gives the code of a call that left a program alive, or not. That is never a success.
func withLeft(view terminal.Screen, code int, left error) int {
	if left == nil {
		return code
	}
	view.Error(diagnostic.Say("error: <cause>", diagnostic.Reason(left)))
	return max(code, 1)
}

// startsProgram is false if only an answer of the person or an if can tell it.
func startsProgram(planned *plan.Plan) bool {
	return len(planned.Questions) == 0 && slices.ContainsFunc(planned.Uses, func(u plan.Use) bool { return u.Need == plan.Always })
}

// openStore gives the folder with the memory of other runs and the claims of all the dales of the user.
func openStore(stop <-chan struct{}) (*schedule.Store, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	return schedule.OpenStore(filepath.Join(cache, "dale"), stop)
}

func cacheReason(err error) diagnostic.Text {
	if errors.Is(err, schedule.ErrBusy) {
		return diagnostic.FromFile(schedule.ErrBusy.Error())
	}
	file, ok := errors.AsType[*fs.PathError](err)
	if !ok {
		return diagnostic.Reason(err)
	}
	if errors.Is(err, fs.ErrExist) { // a file, or a link to nothing
		return diagnostic.Say("<path> is not a folder", shown(file.Path))
	}
	cause := diagnostic.Say("<step> <path>: <cause>", diagnostic.FromFile(file.Op), shown(file.Path), diagnostic.Reason(file.Err))
	if !errors.Is(err, fs.ErrPermission) {
		return cause
	}
	part, owner := system.OtherOwner(file.Path)
	if owner == "" {
		return cause
	}
	return diagnostic.Say("<cause>, and <part> belongs to <owner>", cause, shown(part), diagnostic.Outside(owner))
}
