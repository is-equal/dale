package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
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
	root     string
	check    *check.Project
	problems []diagnostic.Problem
	warnings []diagnostic.Problem
	sources  map[string]string
}

func load() (*project, error) {
	folder, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	root, ok := system.FindRoot(folder)
	if !ok {
		return nil, diagnostic.New(diagnostic.NoFile, diagnostic.Place{})
	}
	data, err := readFile(filepath.Join(root, fileName))
	if err != nil {
		return nil, diagnostic.New(diagnostic.SystemRefused, diagnostic.Place{}, fileName, "read", "the system refused it")
	}
	if len(data) > maxFile {
		d := diagnostic.New(diagnostic.TooBig, diagnostic.Place{})
		d.Message = fileName + " is too big"
		return nil, d.Because("a file goes up to 1 MB")
	}
	if !utf8.Valid(data) {
		return nil, diagnostic.New(diagnostic.NotUTF8, diagnostic.Place{}, fileName)
	}
	p := &project{root: root, sources: map[string]string{fileName: string(data)}}
	file, problems := syntax.Parse(fileName, string(data))
	if target := outsideTarget(root); target != "" && len(problems) > 0 && problems[0].Place.Line <= firstLine(string(data)) {
		d := diagnostic.New(diagnostic.NotExpected, diagnostic.Place{})
		d.Message = fileName + " is not a dale file"
		return nil, d.Because("it is a link to " + shown(target))
	}
	if len(problems) > 0 {
		p.problems = problems
		return p, nil
	}
	checked, found := check.Check(file)
	p.check = checked
	for _, d := range found {
		if d.Severity == diagnostic.Error {
			p.problems = append(p.problems, d)
			continue
		}
		p.warnings = append(p.warnings, d)
	}
	return p, nil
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
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, maxFile+1))
}

func (p *project) showProblems(view terminal.Screen) int {
	lines := map[string][]string{}
	for path, source := range p.sources {
		lines[path] = strings.Split(source, "\n")
	}
	for _, d := range p.problems {
		view.Error(d.TextIn(lines[d.Place.File]))
	}
	return 2
}

// firstHelp is the help of a folder without a file, for a person who just installed dale.
const firstHelp = `Usage
  dale TASK [--name=value]... [OPTIONS] [-- WORDS]

Options after a task
  --dry-run   Shows what the task would do, and runs nothing
  --confirm   Approves every question of the call when there is no person
  --plain     Writes only plain text, without color or animation
  -- WORDS    Passes the words after -- on to a program

Options that go alone
  --help      Lists the tasks
  --check     Checks the file and the computer, and runs nothing
  --version   Shows the version of dale

There is no tasks.dale in this folder or in the ones above.
To start, create the file tasks.dale with this task, and run "dale hello":

  task hello {
    help "Says hello"
    print "Hello"
  }`

func isNoFile(err error) bool {
	var d diagnostic.Problem
	return errors.As(err, &d) && d.ID == diagnostic.NoFile
}

func (p *project) help() []string {
	names, width := []string{}, 0
	for _, task := range p.check.Tasks {
		name := task.Decl.Name.Name
		if task.UsesArgs {
			name += " [-- args]"
		}
		names = append(names, name)
		width = max(width, len(name))
	}
	if len(names) == 0 {
		return []string{fileName + " has no task"}
	}
	lines := []string{"Tasks"}
	for i, task := range p.check.Tasks {
		text := ""
		if task.Decl.Help != nil {
			for _, part := range task.Decl.Help.Parts {
				text += part.Text
			}
		}
		lines = append(lines, strings.TrimRight(fmt.Sprintf("  %-*s   %s", width, names[i], text), " "))
	}
	return append(lines, "",
		"To see what a task does without running it: dale TASK --dry-run",
		"To check the file and the computer: dale --check")
}

// nothingRan is the error of a call without a task. Its task is only an example, the first of the list,
// because dale does not know which one is safe.
func (p *project) nothingRan() diagnostic.Problem {
	d := diagnostic.New(diagnostic.NothingRan, diagnostic.Place{})
	if len(p.check.Tasks) == 0 {
		d.Next = "write a task in " + fileName
		return d
	}
	d.Next = "choose a task of the list and put its name after dale, as in \"dale " + p.check.Tasks[0].Decl.Name.Name +
		"\".\nTo see only the list, run \"dale --help\""
	return d
}

func (p *project) world() *eval.World {
	return &eval.World{Project: p.check, Root: p.root, System: system.Detect(), Now: time.Now}
}

func (p *project) runTask(view terminal.Screen, c call) int {
	goal, err := goalOf(p.check, c)
	if err != nil {
		return show(view, err, nil)
	}
	resources := os.Getenv("DALE_RESOURCES")
	if resources != "" && resources != "off" {
		return show(view, diagnostic.New(diagnostic.ResourcesValue, diagnostic.Place{}), nil)
	}
	planned, err := plan.Build(p.world(), system.NewEnv(runtime.GOOS, os.Environ()), goal)
	if err != nil {
		return show(view, err, p.sources)
	}
	for _, task := range planned.Tasks {
		view.Hide(task.Frame.Secrets()...)
	}
	if c.dryRun {
		p.noteWarnings(view, planned)
		view.Note(planned.Text(true) + "\n\nNothing was run.")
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
	p.noteWarnings(view, planned)
	code := p.start(view, planned, c, resources == "off")
	if planned.Pipe == nil && pipe.HasLeft() && !isGitHook() {
		view.Note(diagnostic.New(diagnostic.WarnPipe, diagnostic.Place{}, c.task).Text(""))
	}
	return code
}

// isGitHook tells whether git started dale, because git always writes to the input of some hooks, such
// as pre-push. git gives GIT_PREFIX or GIT_DIR to the programs that it starts.
func isGitHook() bool {
	_, prefix := os.LookupEnv("GIT_PREFIX")
	_, folder := os.LookupEnv("GIT_DIR")
	return prefix || folder
}

var newMachine = schedule.NewMachine

func (p *project) start(view terminal.Screen, planned *plan.Plan, c call, off bool) int {
	programs := process.New(process.Options{})
	signals := watchSignals(programs, view)
	defer signals.stop()

	machine := newMachine(time.Now)
	gate := &run.Gate{
		Machine: machine, Now: time.Now, Blind: func() { view.Note(diagnostic.New(diagnostic.WarnMeasure, diagnostic.Place{}).Text("")) },
		Policy: schedule.Policy{Off: off, Nested: os.Getenv(run.ParentVar) != ""},
	}
	defer gate.Close()
	o := run.Options{
		Plan: planned, Screen: view, Programs: programs, Gate: gate, Interrupted: signals.interrupted, StoppedBy: signals.stoppedBy, Pressed: signals.again, Settle: signals.settle, Now: time.Now,
		Confirmed: c.confirm, Next: nextStep(runtime.GOOS, p.check.Task(c.task), c, planned.Pipe != nil), Sources: p.sources, Out: os.Stdout, Err: os.Stderr,
		Pipe: system.Pipe{File: os.Stdin},
	}
	sum := sha256.Sum256([]byte(p.sources[fileName]))
	o.Key = schedule.TaskKey{Project: p.root, Source: hex.EncodeToString(sum[:])}

	// Without its folder, dale still runs, and only knows less about other runs.
	if store, err := openStore(); err == nil {
		if size, err := machine.Read(); err == nil {
			o.History = store.History(schedule.MachineSize{Cores: size.Cores, Memory: size.Total}, time.Now)
		}
		if ledger, err := store.Ledger(); err == nil {
			gate.Ledger = ledger
			defer ledger.Close()
		}
	}
	code := run.Run(o)
	if err := programs.Close(); err != nil {
		view.Error("error: " + err.Error())
	}
	return code
}

func openStore() (*schedule.Store, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}
	return schedule.OpenStore(filepath.Join(cache, "dale"))
}
