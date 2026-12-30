package plan

import (
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/language/value"
	"github.com/is-equal/dale/internal/system"
)

// LateQuestions gives a warning for each task whose needed tasks run before the person answers, because its first question
// waits for its line in every call.
func LateQuestions(world *eval.World, env system.Env, tasks []*check.Task) ([]diagnostic.Problem, error) {
	top, err := world.TopOfAnyCall(env)
	if err != nil {
		return nil, err
	}
	var warnings []diagnostic.Problem
	for _, task := range tasks {
		if !canAskLate(task.Decl.Body.Steps) { // the walk of each task of a large file takes time
			continue
		}
		question := firstQuestion(world, top, task)
		if question == nil {
			continue
		}
		needed, below := aroundNeeds(task.Decl.Body.Steps, question)
		if len(needed) == 0 || comesAfterStep(below, question) || asksAboutResult(world.Project, question, below) {
			continue
		}
		runs := Together(needed, diagnostic.Say("runs"), diagnostic.Say("run"))
		warnings = append(warnings, diagnostic.Make(diagnostic.WarnQuestion, question.At, runs).
			WithNext(diagnostic.Say("to ask first, write confirm above needs")))
	}
	return warnings, nil
}

// canAskLate tells whether a task has a needs, and a question of its own. A question in a function comes after a step, the
// call.
func canAskLate(steps []syntax.Step) bool {
	return len(syntax.NeedsOf(steps)) > 0 && has(steps, func(step syntax.Step) bool {
		_, isQuestion := step.(*syntax.Confirm)
		return isQuestion
	})
}

// firstQuestion gives nil if a call can ask the first question of the task before the start. A later question does not
// count, because then the person already answered one.
func firstQuestion(world *eval.World, top *eval.Frame, checked *check.Task) *syntax.Confirm {
	task := &Task{Check: checked, Frame: top.Enter(nil)}
	task.Frame.SetArgs(value.Value{})
	for _, line := range syntax.NeedsOf(checked.Decl.Body.Steps) {
		task.Needs = append(task.Needs, Group{Line: line})
	}
	a := newAsker(&Plan{World: world})
	a.visit(task, moment{AtStart: true, Sure: true})
	if found := a.found[task]; len(found) > 0 && found[0].waits {
		return found[0].Step
	}
	return nil
}

// aroundNeeds gives the tasks that the lines above the question need, and the steps from the first of these lines to the
// one with the question.
func aroundNeeds(steps []syntax.Step, question *syntax.Confirm) (needed []diagnostic.Text, below []syntax.Step) {
	at := slices.IndexFunc(steps, func(step syntax.Step) bool { return holds(step, question) })
	if at < 0 { // it is in a function
		return nil, nil
	}
	first := slices.IndexFunc(steps[:at], func(step syntax.Step) bool {
		_, isNeeds := step.(*syntax.Needs)
		return isNeeds
	})
	if first < 0 {
		return nil, nil
	}
	for _, line := range syntax.NeedsOf(steps[:at]) {
		for _, call := range line.Calls {
			if name := diagnostic.FromFile(call.Task.Name); !slices.Contains(needed, name) {
				needed = append(needed, name)
			}
		}
	}
	return needed, steps[first : at+1]
}

func holds(step syntax.Step, question *syntax.Confirm) bool {
	return has([]syntax.Step{step}, func(inside syntax.Step) bool { return inside == syntax.Step(question) })
}

// comesAfterStep tells whether a command stands between the needs and the question. The person can have to see its output
// first, as with a plan of terraform, and it can stop the task before the question. The other sides of an if around the
// question never run before it.
func comesAfterStep(steps []syntax.Step, question *syntax.Confirm) bool {
	at := slices.IndexFunc(steps, func(step syntax.Step) bool { return holds(step, question) })
	if has(steps[:at], runsCommand) || runsCommand(steps[at]) {
		return true
	}
	return slices.ContainsFunc(syntax.Blocks(steps[at]), func(block *syntax.Block) bool {
		isAround := slices.ContainsFunc(block.Steps, func(step syntax.Step) bool { return holds(step, question) })
		return isAround && comesAfterStep(block.Steps, question)
	})
}

// runsCommand tells whether a step itself runs a program or a function.
func runsCommand(step syntax.Step) bool {
	// No other step does.
	//exhaustive:ignore
	switch step.(type) {
	case *syntax.Run, *syntax.Check:
		return true
	}
	return false
}

// asksAboutResult tells whether the question needs something from below the needs, so that it cannot go above it: its text
// has a value from there, or an if or the on error of a value there decides whether it comes.
func asksAboutResult(project *check.Project, question *syntax.Confirm, below []syntax.Step) bool {
	return slices.ContainsFunc(question.Text.Parts, func(part syntax.Part) bool {
		return part.Name != nil && comesFrom(project, part.Name, below)
	}) || has(below, func(step syntax.Step) bool {
		// A line that runs a command is a step, see comesAfterStep.
		//exhaustive:ignore
		switch step.(type) {
		case *syntax.If:
			return !callCanTell(project, step) && (holds(step, question) || canEndTask(step))
		case *syntax.Assign, *syntax.EnvSet: // the on error of its run
			return canEndTask(step)
		}
		return false
	})
}

// canEndTask looks at the steps of a task, where a return ends it too.
func canEndTask(step syntax.Step) bool {
	return has([]syntax.Step{step}, func(inside syntax.Step) bool { return syntax.Ends(inside) >= syntax.EndOfFunction })
}

func comesFrom(project *check.Project, name *syntax.Name, steps []syntax.Step) bool {
	if strings.HasPrefix(name.Name, "@") {
		return !project.Known(name)
	}
	return has(steps, func(step syntax.Step) bool {
		changed := syntax.Changed(step)
		_, isFor := step.(*syntax.For)
		return changed != nil && changed.Name == name.Name && (isFor || !project.Known(name))
	})
}
