package run

import (
	"errors"

	"github.com/is-equal/dale/internal/diag"
	"github.com/is-equal/dale/internal/value"
)

// failure is why a step stopped its task.
type failure struct {
	diag   diag.Diagnostic
	source string // set if the message shows the line of the file
	firm   bool   // the on error of this command does not handle it
}

func (f *failure) Error() string { return f.diag.Message }

func (f *failure) text() string { return f.diag.Text(f.source) }

var errInterrupted = errors.New("interrupted by Ctrl-C")

// returned carries the value of return out of the blocks of a function.
type returned struct{ value value.Value }

func (*returned) Error() string { return "return" }

// expired goes up to the step that wrote the timeout, past every on error on the way.
type expired struct{ limit *limit }

func (*expired) Error() string { return "out of time" }

// asFailure gives nil for what is not a failure: a return, a timeout of a step above and Ctrl-C.
func asFailure(err error) *failure {
	if f, ok := errors.AsType[*failure](err); ok {
		return f
	}
	if d, ok := errors.AsType[diag.Diagnostic](err); ok {
		return &failure{diag: d}
	}
	var back *returned
	var late *expired
	if err == nil || errors.Is(err, errInterrupted) || errors.As(err, &back) || errors.As(err, &late) {
		return nil
	}
	return &failure{diag: diag.Diagnostic{Message: err.Error(), Code: 2}}
}
