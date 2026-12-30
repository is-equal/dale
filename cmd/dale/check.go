package main

import (
	"cmp"
	"errors"
	"os"
	"runtime"
	"slices"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/engine/plan"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/system"
	"github.com/is-equal/dale/internal/terminal"
)

// checkAll is dale --check: the whole file, and what the computer has of it.
func (p *project) checkAll(view terminal.Screen) int {
	if len(p.problems) > 0 {
		return p.fileProblems(view)
	}
	env := system.NewEnv(runtime.GOOS, os.Environ())
	world := p.world(view)
	plan.TellAllSecrets(world, env)
	if _, _, err := world.Top(env); err != nil { // without the top, dale knows nothing about the tasks
		return show(view, err, p.sources)
	}
	found, wrong := plan.AllUses(world, env)
	tooBig, err := plan.TooBig(world, env)
	if err != nil {
		return show(view, err, p.sources)
	}
	if err := p.warnLateQuestions(world, env, p.check.Tasks); err != nil {
		return show(view, err, p.sources)
	}
	uses := found.Uses
	called, missing := missingPrograms(p.check, uses)
	inFile := inOrderOfFile(slices.Concat(called, tooBig), wrong)
	p.warnings = slices.DeleteFunc(p.warnings, func(d diagnostic.Problem) bool {
		return slices.ContainsFunc(inFile, func(err error) bool { return placeOf(err) == d.Place }) // the error is enough
	})

	warnings := slices.Concat(programWarnings(p.check, uses), fileWarnings(found.Files), found.Paths, variableWarnings(p.check, env), functionWarnings(p.check, env, p.root))
	file := diagnostic.Say("File      ok, <tasks>", counted(len(p.check.Tasks), diagnostic.Say("task")))
	if len(inFile) > 0 {
		file = diagnostic.Say("File      <problems>", countedProblems(len(inFile)))
	}
	if len(p.warnings) > 0 {
		file = diagnostic.Say("<file>, <warnings>", file, countedWarnings(len(p.warnings)))
	}
	machine := diagnostic.Say("Machine   ok")
	if len(missing) > 0 {
		machine = diagnostic.Say("Machine   <problems>", countedProblems(len(missing)))
	}
	if len(warnings) > 0 {
		machine = diagnostic.Say("<machine>, <warnings>", machine, countedWarnings(len(warnings)))
	}
	parts := []diagnostic.Text{diagnostic.Say("<file>\n<machine>", file, machine)}
	if len(missing) > 0 {
		parts = append(parts, machineText(missing, uses))
	}
	if all := append(slices.Clone(p.warnings), warnings...); len(all) > 0 {
		parts = append(parts, warningText(all))
	}
	view.Note(diagnostic.Join(parts, "\n\n"))
	code := 0
	if len(missing) > 0 {
		code = 2
	}
	for _, err := range inFile {
		code = max(code, show(view, err, p.sources))
	}
	return code
}

// inOrderOfFile gives the errors of the file that only the plan finds. wrong can be nil, or have no place.
func inOrderOfFile(called []diagnostic.Problem, wrong error) []error {
	var all []error
	for _, d := range called {
		all = append(all, d)
	}
	if wrong != nil {
		all = append(all, wrong)
	}
	slices.SortStableFunc(all, func(a, b error) int {
		return cmp.Or(cmp.Compare(placeOf(a).Line, placeOf(b).Line), cmp.Compare(placeOf(a).Column, placeOf(b).Column))
	})
	return all
}

func placeOf(err error) diagnostic.Place {
	d, _ := errors.AsType[diagnostic.Problem](err)
	return d.Place
}

func (p *project) fileProblems(view terminal.Screen) int {
	view.Note(diagnostic.Say("File      <problems>", countedProblems(len(p.problems))))
	return p.showProblems(view, p.problems)
}

func counted(n int, what diagnostic.Text) diagnostic.Text {
	if n != 1 {
		what = diagnostic.Say("<what>s", what)
	}
	return diagnostic.Say("<count> <what>", diagnostic.Count(n), what)
}

func countedWarnings(n int) diagnostic.Text { return counted(n, diagnostic.Say("warning")) }

func countedProblems(n int) diagnostic.Text { return counted(n, diagnostic.Say("problem")) }

// missingPrograms gives one error for each program that a task always needs. called has the ones that are a task, which is a
// mistake of the file that only the PATH shows.
func missingPrograms(project *check.Project, uses []plan.Use) (called, missing []diagnostic.Problem) {
	var seen []plan.Use
	for i, use := range uses {
		var d diagnostic.Problem
		if slices.ContainsFunc(seen, use.Same) || !errors.As(plan.Require(project, uses[i:i+1]), &d) {
			continue
		}
		seen = append(seen, use)
		if d.ID == diagnostic.TaskAsProgram {
			called = append(called, d)
			continue
		}
		missing = append(missing, plan.NotInstalled(project, use, uses))
	}
	return called, missing
}

func machineText(missing []diagnostic.Problem, uses []plan.Use) diagnostic.Text {
	var blocks []diagnostic.Text
	for _, d := range missing {
		blocks = append(blocks, diagnostic.Say("  <problem>", d.Shown().Indented(2)))
	}
	var found []plan.Use
	for _, use := range uses {
		if use.Found && !slices.ContainsFunc(found, use.Same) {
			found = append(found, use)
		}
	}
	slices.SortStableFunc(found, func(a, b plan.Use) int {
		return cmp.Or(cmp.Compare(a.Program, b.Program), cmp.Compare(a.From.String(), b.From.String()))
	})
	if len(found) > 0 {
		names := make([]diagnostic.Text, len(found))
		for i, use := range found {
			names[i] = use.Shown
			if use.From != (diagnostic.Text{}) {
				names[i] = diagnostic.Say("<program> from the folder <folder>", use.Shown, use.From)
			}
		}
		blocks = append(blocks, diagnostic.Say("  ok: <programs>", diagnostic.Join(names, ", ")))
	}
	return diagnostic.Join(blocks, "\n\n")
}

func warningText(warnings []diagnostic.Problem) diagnostic.Text {
	slices.SortStableFunc(warnings, func(a, b diagnostic.Problem) int {
		return cmp.Or(cmp.Compare(a.Place.Line, b.Place.Line), cmp.Compare(a.Place.Column, b.Place.Column))
	})
	texts := make([]diagnostic.Text, len(warnings))
	for i, d := range warnings {
		texts[i] = d.Shown()
	}
	return diagnostic.Join(texts, "\n")
}

// programWarnings is for the programs that a task can live without.
func programWarnings(project *check.Project, uses []plan.Use) []diagnostic.Problem {
	var warnings []diagnostic.Problem
	var seen []plan.Use
	for _, use := range uses {
		skip := use.Found || use.Need == plan.Always || use.Need == plan.Asked || slices.ContainsFunc(seen, use.Same)
		if skip || slices.ContainsFunc(uses, func(u plan.Use) bool { return u.Same(use) && u.Need == plan.Always }) {
			continue
		}
		seen = append(seen, use)
		d := plan.CannotRun(project, use.Shown, use.File, use.Place).WithCause(whyOnlyAWarning(use, uses))
		d.ID, d.Severity = diagnostic.WarnProgram, diagnostic.Warning
		warnings = append(warnings, d)
	}
	return warnings
}

func whyOnlyAWarning(use plan.Use, uses []plan.Use) diagnostic.Text {
	if use.Need == plan.Choice {
		return diagnostic.Say("it is one of the choices of <name>", diagnostic.FromFile(use.Choice))
	}
	var tasks []diagnostic.Text
	for _, other := range uses {
		if task := diagnostic.FromFile(other.Task); other.Same(use) && !slices.Contains(tasks, task) {
			tasks = append(tasks, task)
		}
	}
	where := diagnostic.Say("inside an if")
	switch use.Need {
	case plan.WithOnError:
		where = diagnostic.Say("with on error")
	case plan.MayNotRun:
		where = diagnostic.Say("in a step that may not run")
	case plan.CanBeMade:
		where = diagnostic.Say("after a program that can create it")
	}
	return diagnostic.Say("only <tasks>, <where>", plan.Together(tasks, diagnostic.Say("uses it"), diagnostic.Say("use it")), where)
}

// fileWarnings gives one warning for each file, because another task, such as a build, can make it.
func fileWarnings(files []plan.FileUse) []diagnostic.Problem {
	var warnings []diagnostic.Problem
	var seen []string
	for _, file := range files {
		if slices.Contains(seen, file.Path) {
			continue
		}
		seen = append(seen, file.Path)
		var tasks []diagnostic.Text
		for _, other := range files {
			if task := diagnostic.FromFile(other.Task); other.Path == file.Path && !slices.Contains(tasks, task) {
				tasks = append(tasks, task)
			}
		}
		cause := plan.Together(tasks, diagnostic.Say("uses it"), diagnostic.Say("use it"))
		d := file.Problem
		if d.Cause != "" {
			cause = diagnostic.Say("<reason>, and <tasks>", d.CauseText(), cause)
		}
		d.ID, d.Severity = diagnostic.WarnFile, diagnostic.Warning
		warnings = append(warnings, d.WithCause(cause))
	}
	return warnings
}

func variableWarnings(project *check.Project, env system.Env) []diagnostic.Problem {
	need, mayNeed := map[diagnostic.Place][]diagnostic.Text{}, map[diagnostic.Place][]diagnostic.Text{}
	var found []check.Variable
	add := func(users map[diagnostic.Place][]diagnostic.Text, variable check.Variable, task *check.Task) {
		if need[variable.Place] == nil && mayNeed[variable.Place] == nil {
			found = append(found, variable)
		}
		users[variable.Place] = append(users[variable.Place], taskText(task))
	}
	for _, task := range project.Tasks {
		for _, variable := range plan.Needed(env, task) {
			add(need, variable, task)
		}
		for _, variable := range task.MayNeed {
			if variable.IsGiven {
				continue
			}
			if variable.Surely {
				add(need, variable, task)
				continue
			}
			add(mayNeed, variable, task)
		}
	}
	var warnings []diagnostic.Problem
	for _, variable := range found {
		if plan.IsMissing(env, variable) {
			var users []diagnostic.Text
			if sure := need[variable.Place]; len(sure) > 0 {
				users = append(users, plan.Together(sure, diagnostic.Say("needs it"), diagnostic.Say("need it")))
			}
			if others := mayNeed[variable.Place]; len(others) > 0 {
				users = append(users, plan.Together(others, diagnostic.Say("may need it"), diagnostic.Say("may need it")))
			}
			tasks := diagnostic.Join(users, ", ")
			if variable.InIf {
				tasks = diagnostic.Say("<tasks>, only inside an if", tasks)
			}
			warnings = append(warnings, diagnostic.New(diagnostic.WarnEnv, variable.Place).
				WithMessage(diagnostic.Say("the environment variable <name> is missing or empty", diagnostic.FromFile(variable.Name))).
				WithCause(diagnostic.Say("<tasks>, and it has no default", tasks)))
			continue
		}
		if d, ok := errors.AsType[diagnostic.Problem](eval.CheckVariable(env, variable)); ok {
			d.Severity, d.Place = diagnostic.Warning, variable.Place
			warnings = append(warnings, d)
		}
	}
	return warnings
}

func functionWarnings(project *check.Project, env system.Env, root string) []diagnostic.Problem {
	var warnings []diagnostic.Problem
	for _, function := range project.Functions {
		name := function.Decl.Name
		if _, found := env.LookPath(root, name.Name); found {
			warnings = append(warnings, diagnostic.New(diagnostic.WarnFunction, name.At, name.Name))
		}
	}
	return warnings
}
