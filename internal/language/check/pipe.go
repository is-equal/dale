package check

import (
	"fmt"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/syntax"
)

const pipe = "@pipe"

// IsPipe tells whether an expression is @pipe, whose content dale can read only once.
func IsPipe(e syntax.Expr) bool {
	name, ok := e.(*syntax.Name)
	return ok && name.Name == pipe
}

// PipeOf gives the @pipe that a step reads itself, or nil.
func PipeOf(step syntax.Step) syntax.Expr {
	var in *syntax.Stdin
	switch s := step.(type) {
	case *syntax.Assign:
		if IsPipe(s.Value) {
			return s.Value
		}
	case *syntax.Run:
		in = s.Stdin
	case *syntax.Check:
		in = s.Stdin
	case *syntax.EnvDecl, *syntax.EnvSet, *syntax.EnvPath, *syntax.In, *syntax.Spawn, *syntax.Wait, *syntax.If, *syntax.For, *syntax.OnExit,
		*syntax.Print, *syntax.Confirm, *syntax.Needs, *syntax.Fail, *syntax.Skip, *syntax.Return, *syntax.Action, *syntax.TemporaryFolder:
	}
	if in != nil && IsPipe(in.Value) {
		return in.Value
	}
	return nil
}

// checkPipe reports each place that finds @pipe already read. The functions come after the ones that
// they call.
func (c *checker) checkPipe(functions []*Function) {
	for _, function := range functions {
		c.pipeIn(function.Decl.Body.Steps, pipeUse{})
		walk(function.Decl.Body.Steps, func(step syntax.Step) {
			_, reads := c.readsPipe(step)
			function.UsesPipe = function.UsesPipe || reads
		})
	}
	for _, task := range c.project.Tasks {
		c.pipeIn(task.Decl.Body.Steps, pipeUse{})
	}
}

// pipeUse is what one path of a body did with @pipe.
type pipeUse struct {
	// first is the line that read it, or 0.
	first int
	// repeats names the block around the step that runs many times, or is empty.
	repeats string
	ends    bool
}

func (c *checker) pipeIn(steps []syntax.Step, now pipeUse) pipeUse {
	for _, step := range steps {
		now = c.pipeStep(step, now)
	}
	return now
}

func (c *checker) pipeStep(step syntax.Step, now pipeUse) pipeUse {
	if at, reads := c.readsPipe(step); reads {
		_, isCheck := step.(*syntax.Check)
		c.reportPipe(at, now, isCheck)
		if now.first == 0 {
			now.first = at.Line
		}
	}
	if syntax.Ends(step) != syntax.NoEnding {
		now.ends = true
		return now
	}
	// The last line looks at the blocks of every other step.
	//exhaustive:ignore
	switch s := step.(type) {
	case *syntax.In:
		return c.pipeIn(s.Body.Steps, now)
	case *syntax.For:
		inside := now
		inside.repeats = "for"
		c.pipeIn(s.Body.Steps, inside)
		return now
	case *syntax.OnExit:
		return c.pipeIn(s.Body.Steps, now)
	case *syntax.If:
		sides := []*syntax.Block{s.Else}
		for i := range s.Branches {
			sides = append(sides, &s.Branches[i].Body)
		}
		return c.pipeSides(now, sides...)
	case *syntax.Run:
		return c.pipeSides(now, s.Then, s.OnError)
	}
	// The step can also run none of its blocks.
	return c.pipeSides(now, append(syntax.Blocks(step), nil)...)
}

// pipeSides joins the paths of a step where only one block runs. A nil block is a path without lines.
func (c *checker) pipeSides(now pipeUse, sides ...*syntax.Block) pipeUse {
	after := now
	after.ends = true
	for _, side := range sides {
		path := now
		if side != nil {
			path = c.pipeIn(side.Steps, now)
		}
		if path.ends {
			continue
		}
		after.ends = false
		if after.first == 0 {
			after.first = path.first
		}
	}
	return after
}

// readsPipe gives the place where a step reads @pipe, itself or through a function.
func (c *checker) readsPipe(step syntax.Step) (at diagnostic.Place, reads bool) {
	if e := PipeOf(step); e != nil {
		return e.Place(), true
	}
	for _, command := range CommandsOf(step) {
		if call := c.project.CallOf(command); call != nil && call.Function.UsesPipe {
			return command.Words[0].At, true
		}
	}
	return diagnostic.Place{}, false
}

func (c *checker) reportPipe(at diagnostic.Place, now pipeUse, isCheck bool) {
	if isCheck {
		now.repeats = "check"
	}
	if now.repeats != "" {
		c.report(diagnostic.New(diagnostic.PipeRepeats, at, now.repeats))
		return
	}
	if now.first != 0 {
		c.report(diagnostic.New(diagnostic.PipeTwice, at).
			WithCause(diagnostic.Outside(fmt.Sprintf("line %d already reads it, and its content comes only once. Keep it in a name", now.first))))
	}
}
