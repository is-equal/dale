package run

import (
	"errors"
	"io"
	"time"

	"github.com/is-equal/dale/internal/diag"
	"github.com/is-equal/dale/internal/host"
	"github.com/is-equal/dale/internal/value"
)

// pipe gives the input of dale itself, so that the program reads any size without a copy.
func (s *scope) pipe(at diag.Place) (io.Reader, error) {
	r := s.task.r
	if !r.Pipe.Exists() {
		return nil, &failure{diag: r.Plan.PipeMissing(s.task.plan.Name(), at), firm: true}
	}
	return r.Pipe.File, nil
}

// pipeText reads all that comes. The other program can take long, so a Ctrl-C does not wait for it.
func (s *scope) pipeText(at diag.Place) (value.Value, error) {
	if _, err := s.pipe(at); err != nil {
		return value.Value{}, err
	}
	type result struct {
		text string
		err  error
	}
	read := make(chan result, 1)
	go func() {
		text, err := s.task.r.Pipe.Text()
		read <- result{text, err}
	}()
	stop := s.task.r.Interrupted
	if s.cleanup {
		stop = nil
	}
	var late <-chan time.Time
	if s.limit != nil {
		late = time.After(s.limit.at.Sub(s.task.r.Now()))
	}
	select {
	case got := <-read:
		if got.err != nil {
			return value.Value{}, pipeFailure(got.err, at)
		}
		return value.NewText(got.text), nil
	case <-stop:
		return value.Value{}, errInterrupted
	case <-late:
		return value.Value{}, &expired{s.limit}
	}
}

func pipeFailure(err error, at diag.Place) error {
	const what = "what came through the pipe"
	var refused *host.Error
	if !errors.As(err, &refused) {
		return err
	}
	switch refused.ID {
	case diag.NotUTF8:
		return notUTF8(what, at)
	case diag.TooBig:
		d := diag.New(diag.TooBig, at)
		d.Message = what + " is too big"
		return &failure{diag: d.Because("a name keeps up to 16 MB, and stdin @pipe gives any size to a program")}
	}
	return &failure{diag: diag.New(diag.SystemRefused, at, what, refused.Verb, refused.Err.Error())}
}
