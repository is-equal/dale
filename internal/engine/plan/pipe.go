package plan

import (
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
)

// PipeUse is a task that reads @pipe.
type PipeUse struct {
	Task  *Task
	Place diagnostic.Place
	// Certain is false if only a program can tell whether the line runs.
	Certain bool
}

// PipeMissing is the error of a call that reads @pipe when nothing comes. It has no place before the
// first program.
func (p *Plan) PipeMissing(task string, at diagnostic.Place) diagnostic.Problem {
	return diagnostic.New(diagnostic.PipeMissing, at, task, p.Tasks[len(p.Tasks)-1].Name())
}

// chance says whether a step runs, as far as the plan knows.
type chance int

const (
	runs chance = iota
	canRun
	neverRuns
)

func (w *walker) pipe(step syntax.Step, now situation) {
	e := check.PipeOf(step)
	if e == nil || now.chance == neverRuns {
		return
	}
	w.pipes = append(w.pipes, PipeUse{Place: e.Place(), Certain: now.chance == runs})
}

// readPipe finds the one task that reads @pipe. The check of the file already refuses two reads in
// the same path of one task.
func (p *Plan) readPipe(task *Task, uses []PipeUse) error {
	if len(uses) == 0 {
		return nil
	}
	if p.Pipe != nil {
		names := []string{p.Pipe.Task.Label(), task.Label()}
		return diagnostic.New(diagnostic.PipeTwice, uses[0].Place).
			Because(strings.Join(names, " and ") + " read it, and its content comes only once")
	}
	p.Pipe = &uses[0]
	p.Pipe.Task = task
	return nil
}
