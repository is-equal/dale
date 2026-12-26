package run

import (
	"errors"
	"io"
	"time"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/value"
	"github.com/is-equal/dale/internal/system"
)

// pipe gives the input of dale itself, so that the program reads any size without a copy.
func (s *scope) pipe(at diagnostic.Place) (io.Reader, error) {
	r := s.task.r
	if !r.Pipe.Exists() {
		return nil, &failure{problem: r.Plan.PipeMissing(s.task.plan.Name(), at), firm: true}
	}
	return r.Pipe.File, nil
}

// pipeText reads all that comes. The other program can take long, so a Ctrl-C does not wait for it.
func (s *scope) pipeText(at diagnostic.Place) (value.Value, error) {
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
	case <-s.stop():
		return value.Value{}, errInterrupted
	case <-late:
		return value.Value{}, &expired{s.limit}
	}
}

func pipeFailure(err error, at diagnostic.Place) error {
	const what = "what came through the pipe"
	var refused *system.Error
	if !errors.As(err, &refused) {
		return err
	}
	switch refused.ID {
	case diagnostic.NotUTF8:
		return notUTF8(diagnostic.Say(what), at)
	case diagnostic.TooBig:
		return &failure{problem: diagnostic.Make(diagnostic.TooBig, at).WithMessage(diagnostic.Say(what + " is too big")).
			WithCause(diagnostic.Say("a name keeps up to 16 MB, and stdin @pipe gives any size to a program"))}
	}
	return &failure{problem: diagnostic.Make(diagnostic.SystemRefused, at, diagnostic.Say(what), diagnostic.FromFile(refused.Verb), diagnostic.Reason(refused.Err))}
}
