package main

import (
	"cmp"
	"errors"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"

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
	uses, err := plan.AllPrograms(p.world(), env)
	if err != nil {
		return show(view, err, p.sources)
	}
	missing := missingPrograms(p.check, uses)
	if d := taskCalled(missing); d != nil {
		p.problems = append(p.problems, *d)
		return p.fileProblems(view)
	}

	warnings := slices.Concat(programWarnings(p.check, uses), variableWarnings(p.check, env), functionWarnings(p.check, env, p.root))
	file := "File      ok, " + counted(len(p.check.Tasks), "task")
	if len(p.warnings) > 0 {
		file += ", " + counted(len(p.warnings), "warning")
	}
	machine := "Machine   ok"
	if len(missing) > 0 {
		machine = "Machine   " + counted(len(missing), "problem")
	}
	if len(warnings) > 0 {
		machine += ", " + counted(len(warnings), "warning")
	}
	text := file + "\n" + machine
	if len(missing) > 0 {
		text += "\n\n" + machineText(missing, uses)
	}
	if all := append(slices.Clone(p.warnings), warnings...); len(all) > 0 {
		text += "\n\n" + warningText(all)
	}
	view.Note(text)
	if len(missing) > 0 {
		return 2
	}
	return 0
}

func (p *project) fileProblems(view terminal.Screen) int {
	view.Note("File      " + counted(len(p.problems), "problem"))
	return p.showProblems(view)
}

func counted(n int, what string) string {
	if n != 1 {
		what += "s"
	}
	return strconv.Itoa(n) + " " + what
}

// missingPrograms gives one error for each program that a task always needs.
func missingPrograms(project *check.Project, uses []plan.Use) []diagnostic.Problem {
	var missing []diagnostic.Problem
	var seen []string
	for i, use := range uses {
		if use.Found || use.Need != plan.Always || slices.Contains(seen, use.Program) {
			continue
		}
		seen = append(seen, use.Program)
		var d diagnostic.Problem
		if errors.As(plan.Require(project, uses[i:i+1]), &d) && d.ID == diagnostic.TaskAsProgram {
			missing = append(missing, d)
			continue
		}
		missing = append(missing, plan.NotInstalled(project, use.Program, uses))
	}
	return missing
}

// taskCalled finds a mistake of the file that only the PATH shows.
func taskCalled(missing []diagnostic.Problem) *diagnostic.Problem {
	i := slices.IndexFunc(missing, func(d diagnostic.Problem) bool { return d.ID == diagnostic.TaskAsProgram })
	if i < 0 {
		return nil
	}
	return &missing[i]
}

func machineText(missing []diagnostic.Problem, uses []plan.Use) string {
	var blocks []string
	for _, d := range missing {
		blocks = append(blocks, "  "+strings.ReplaceAll(d.Text(""), "\n", "\n  "))
	}
	var found []string
	for _, use := range uses {
		if use.Found {
			found = append(found, use.Program)
		}
	}
	slices.Sort(found)
	if found = slices.Compact(found); len(found) > 0 {
		blocks = append(blocks, "  ok: "+strings.Join(found, ", "))
	}
	return strings.Join(blocks, "\n\n")
}

func warningText(warnings []diagnostic.Problem) string {
	slices.SortStableFunc(warnings, func(a, b diagnostic.Problem) int {
		return cmp.Or(cmp.Compare(a.Place.Line, b.Place.Line), cmp.Compare(a.Place.Column, b.Place.Column))
	})
	texts := make([]string, len(warnings))
	for i, d := range warnings {
		texts[i] = d.Text("")
	}
	return strings.Join(texts, "\n")
}

// programWarnings is for the programs that a task can live without.
func programWarnings(project *check.Project, uses []plan.Use) []diagnostic.Problem {
	var warnings []diagnostic.Problem
	var seen []string
	for _, use := range uses {
		skip := use.Found || use.Need == plan.Always || use.Need == plan.Asked || slices.Contains(seen, use.Program)
		if skip || slices.ContainsFunc(uses, func(u plan.Use) bool { return u.Program == use.Program && u.Need == plan.Always }) {
			continue
		}
		seen = append(seen, use.Program)
		d := diagnostic.New(diagnostic.WarnProgram, use.Place, use.Program, whyOnlyAWarning(use, uses))
		cannot := plan.CannotRun(project, use.Program, use.File, use.Place)
		d.Message, d.Suggestion = cannot.Message, cannot.Suggestion
		warnings = append(warnings, d)
	}
	return warnings
}

func whyOnlyAWarning(use plan.Use, uses []plan.Use) string {
	if use.Need == plan.Choice {
		return "it is one of the choices of " + use.Choice
	}
	var tasks []string
	for _, other := range uses {
		if other.Program == use.Program && !slices.Contains(tasks, other.Task) {
			tasks = append(tasks, other.Task)
		}
	}
	where := "inside an if"
	if use.Need == plan.WithOnError {
		where = "with on error"
	}
	return "only " + together(tasks, "uses it", "use it") + ", " + where
}

// together writes "a uses it" or "a, b and c use it".
func together(names []string, one, many string) string {
	if len(names) == 1 {
		return names[0] + " " + one
	}
	last := len(names) - 1
	return strings.Join(names[:last], ", ") + " and " + names[last] + " " + many
}

func variableWarnings(project *check.Project, env system.Env) []diagnostic.Problem {
	users := map[diagnostic.Place][]string{}
	var found []check.Variable
	for _, task := range project.Tasks {
		for _, variable := range task.Env {
			if users[variable.Place] == nil {
				found = append(found, variable)
			}
			users[variable.Place] = append(users[variable.Place], task.Decl.Name.Name)
		}
	}
	var warnings []diagnostic.Problem
	for _, variable := range found {
		if plan.IsMissing(env, variable) {
			d := diagnostic.New(diagnostic.WarnEnv, variable.Place)
			d.Message = "the environment variable " + variable.Name + " is missing or empty"
			d.Next = plan.NextForMissing(project, env, variable)
			warnings = append(warnings, d.Because(together(users[variable.Place], "needs it", "need it")+", and it has no default"))
			continue
		}
		if d := plan.WrongName(project, env, variable, users[variable.Place][0]); d != nil {
			d.Severity, d.Place = diagnostic.Warning, variable.Place
			warnings = append(warnings, *d)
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
