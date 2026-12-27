package plan

import (
	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/language/syntax"
)

// The frame, and not only the check, has to know which values are unknown: a function gets the variables of the frame,
// and --check has no answer for an if about a param. The search for the programs and --dry-run follow the same rules.

// forgetAfter takes out the value of each name that a step may have changed, if the plan does not know which of its
// blocks ran, or how many times. A block that ends the steps changes nothing below it.
func forgetAfter(frame *eval.Frame, step syntax.Step) {
	// The other steps have no block that may not run.
	//exhaustive:ignore
	switch s := step.(type) {
	case *syntax.Run:
		if s.OnError == nil {
			return
		}
		if s.Then != nil && !endsAll(s.OnError.Steps) {
			forgetChanges(frame, s.Then.Steps)
		}
		forgetSide(frame, s.OnError.Steps)
	case *syntax.Check:
		if s.OnError != nil {
			forgetSide(frame, s.OnError.Steps)
		}
	case *syntax.If:
		for _, side := range bodies(s) {
			forgetSide(frame, side)
		}
	case *syntax.For:
		forgetChanges(frame, []syntax.Step{s})
	}
}

// forgetBefore takes out the value of each name that a line below an on exit changes, because all of them run before its
// block, also the later on exit. all has the steps of the task or of the function.
func forgetBefore(frame *eval.Frame, exit *syntax.OnExit, all []syntax.Step) {
	below := false
	var look func([]syntax.Step)
	look = func(steps []syntax.Step) {
		for _, step := range steps {
			if step == exit {
				below = true
				continue
			}
			if name := syntax.Changed(step); below && name != nil {
				frame.Forget(name)
			}
			for _, block := range syntax.Blocks(step) {
				look(block.Steps)
			}
		}
	}
	look(all)
}

func forgetSide(frame *eval.Frame, steps []syntax.Step) {
	if !endsAll(steps) {
		forgetChanges(frame, steps)
	}
}

// endsAll tells whether the steps surely end the task or the function.
func endsAll(steps []syntax.Step) bool {
	if len(steps) == 0 {
		return false
	}
	end := syntax.Ends(steps[len(steps)-1])
	return end == syntax.EndOfTask || end == syntax.EndOfFunction
}

// forgetChanges takes out the value of each name that the steps change, also inside their blocks.
func forgetChanges(frame *eval.Frame, steps []syntax.Step) {
	has(steps, func(step syntax.Step) bool {
		if name := syntax.Changed(step); name != nil {
			frame.Forget(name)
		}
		return false
	})
}
