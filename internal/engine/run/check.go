package run

import (
	"time"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/language/value"
	"github.com/is-equal/dale/internal/terminal"
)

// lastOutput keeps the output of the last program that failed in a check.
type lastOutput struct {
	step   terminal.Step
	output *terminal.Output
}

func (l *lastOutput) keep(o *terminal.Output, failed bool) {
	if !failed {
		o.Close(false)
		return
	}
	l.close(false)
	l.output = o
}

func (l *lastOutput) close(show bool) {
	if l.output != nil {
		l.output.Close(show)
	}
	l.output = nil
}

// show gives the output to the check around this one, or to the screen.
func (l *lastOutput) show(outer *lastOutput) {
	if outer == nil || l.output == nil {
		l.close(true)
		return
	}
	outer.keep(l.output, true)
	l.output = nil
}

// check repeats a command until it works or the time ends.
func (s *scope) check(step *syntax.Check) error {
	now := s.task.r.Now()
	mine := &limit{now.Add(step.Timeout.Value)}
	tries := &lastOutput{step: terminal.Step{Kind: terminal.Check, Start: now, Limit: step.Timeout.Value}}
	inside := *s
	inside.quiet, inside.tries, inside.limit = true, tries, nearest(s.limit, mine)

	use := s.task.r.Plan.World.Project.OutputUse(step)
	var last *failure
	var output value.Value
	ignored, skipped, failed := len(s.task.ignored), s.task.skipped, 0
	for {
		// Only the last try counts.
		s.task.ignored, s.task.skipped = s.task.ignored[:ignored], skipped
		written, err := inside.start(invocation{
			command: &step.Command, at: step.At, quiet: true, stdin: step.Stdin, keep: use.Kept, handled: use.Handled, secret: use.Secret,
		})
		if err == nil {
			tries.close(false)
			if last != nil {
				lastTry := s.shown(&step.Command, last)
				s.task.update(func(v *terminal.Task) { v.Step.FailedTries, v.Step.LastTry = failed, lastTry })
			}
			return nil
		}
		f := asFailure(err)
		if f != nil && f.firm {
			tries.close(false)
			return err
		}
		if f != nil {
			last, output = f, written
			failed++
			err = inside.pause(step.Interval)
		}
		if isExpired(err, mine) {
			break
		}
		if err != nil {
			tries.close(false)
			return err
		}
	}
	tries.show(s.tries)
	if use.Kept {
		defer s.frame.WithOutput(output)()
	}
	d := diagnostic.New(diagnostic.CheckTimeout, step.At, step.Timeout.Raw)
	if last == nil {
		return s.handle(&failure{problem: d}, &step.Command, step.OnError)
	}
	if step.OnError == nil {
		return &failure{problem: d.WithCause(last.problem.MessageText())}
	}
	return s.handle(last, &step.Command, step.OnError)
}

// pause waits between two tries.
func (s *scope) pause(interval *syntax.Duration) error {
	every := defaultInterval
	if interval != nil {
		every = interval.Value
	}
	_, err := wait(s, time.After(every))
	return err
}
