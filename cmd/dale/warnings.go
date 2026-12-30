package main

import (
	"slices"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/engine/plan"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/system"
	"github.com/is-equal/dale/internal/terminal"
)

// warnLateQuestions adds the warnings that need the order of the plan. The rest comes with the read of the file.
func (p *project) warnLateQuestions(world *eval.World, env system.Env, tasks []*check.Task) error {
	late, err := plan.LateQuestions(world, env, tasks)
	p.warnings = append(p.warnings, late...)
	return err
}

// noteMoved shows each warning in the call itself, because the answer of a line that worked in 0.1.1 is another one now.
func noteMoved(view terminal.Screen, planned *plan.Plan) {
	for _, d := range planned.Moved {
		view.Note(d.Shown())
	}
}

// noteWarnings points to dale --check, for the warnings of the tasks of this call and for the errors that do not stop it.
// It counts only what the read of the file already found, so that a small call stays fast.
func (p *project) noteWarnings(view terminal.Screen, planned *plan.Plan) {
	if count := len(p.problems); count > 0 {
		pointToCheck(view, countedProblems(count), count, diagnostic.Say("outside"))
	}
	count := 0
	for _, d := range p.warnings {
		if slices.ContainsFunc(planned.Tasks, func(t *plan.Task) bool { return t.Check.Uses(d.Place) }) {
			count++
		}
	}
	if count > 0 {
		pointToCheck(view, countedWarnings(count), count, diagnostic.Say("in"))
	}
}

func pointToCheck(view terminal.Screen, counted diagnostic.Text, count int, where diagnostic.Text) {
	them := diagnostic.Say("it")
	if count > 1 {
		them = diagnostic.Say("them")
	}
	view.Note(diagnostic.Say(`<count> <where> the tasks of this call. To see <them>, run "dale --check"`, counted, where, them))
}
