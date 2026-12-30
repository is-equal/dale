package run

import (
	"errors"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/value"
)

// failure is why a step stopped its task.
type failure struct {
	problem diagnostic.Problem
	source  diagnostic.Source // set if the message shows the line of the file
	firm    bool              // the on error of this command does not handle it
	// final tells whether no on error handles it, also not the one of a call around it.
	final bool
}

func (f *failure) Error() string { return f.problem.Message }

func (f *failure) text() diagnostic.Text { return f.source.Show(f.problem) }

// says tells whether the cause has these lines. It compares whole lines, because "exit code 1" begins "exit code 12".
func (f *failure) says(lines string) bool {
	return strings.Contains("\n"+f.problem.Cause+"\n", "\n"+lines+"\n")
}

var errInterrupted = errors.New("interrupted by Ctrl-C")

// returned carries return out of the blocks of a task or of a function, with its value.
type returned struct {
	value value.Value
	// isGiven is false for a return without a value.
	isGiven bool
	line    int
	// early tells whether it left out a step below it, or an item of a for.
	early bool
}

func (*returned) Error() string { return "return" }

// leavesOut marks a return that ends more steps than its own block.
func leavesOut(err error, more bool) error {
	if back, ok := errors.AsType[*returned](err); ok {
		back.early = back.early || more
	}
	return err
}

// expired goes up to the step that wrote the timeout, past every on error on the way.
type expired struct {
	limit *limit
	// lastTry is why the last try of a check inside that step failed. It is empty without one.
	lastTry diagnostic.Text
}

func (*expired) Error() string { return "out of time" }

// asFailure gives nil for what is not a failure: a return, a timeout of a step above and Ctrl-C.
func asFailure(err error) *failure {
	if f, ok := errors.AsType[*failure](err); ok {
		return f
	}
	if d, ok := errors.AsType[diagnostic.Problem](err); ok {
		return &failure{problem: d}
	}
	var back *returned
	var late *expired
	if err == nil || errors.Is(err, errInterrupted) || errors.As(err, &back) || errors.As(err, &late) {
		return nil
	}
	return &failure{problem: diagnostic.Problem{Message: err.Error(), Code: 2}}
}
