package run

import (
	"cmp"
	"errors"
	"time"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/language/value"
	"github.com/is-equal/dale/internal/terminal"
)

// lastOutput keeps the output of the last program that failed in a check.
type lastOutput struct {
	output *terminal.Output
	// cleaning has the errors of the on exit of the last try.
	cleaning []diagnostic.Text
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

// sayCleaning says that an on exit failed after another failure. In a check, only the one of the last try appears.
func (s *scope) sayCleaning(texts ...diagnostic.Text) {
	if s.tries != nil {
		s.tries.cleaning = append(s.tries.cleaning, texts...)
		return
	}
	for _, text := range texts {
		s.task.say(text)
	}
}

// endTries gives what the last try left to the check around this one, or to the screen.
func (s *scope) endTries(tries *lastOutput, show bool) {
	if show {
		tries.show(s.tries)
	}
	tries.close(false)
	s.sayCleaning(tries.cleaning...)
}

// check repeats a command until it works or the time ends.
func (s *scope) check(step *syntax.Check) error {
	now := s.task.r.Now()
	mine := &limit{now.Add(step.Timeout.Value), s.limit}
	tries := &lastOutput{}
	s.showStep(terminal.Step{Kind: terminal.Check, Start: now, Limit: step.Timeout.Value})
	inside := *s
	inside.quiet, inside.tries, inside.limit = true, tries, nearest(s.limit, mine)

	use, waiting := s.task.r.Plan.World.Project.OutputUse(step), s.waiting()
	var last *failure
	var why diagnostic.Text // of the last try
	var output value.Value
	unsolved, skipped, failed := s.task.unsolved, s.task.skipped, 0
	for {
		// Only the last try counts.
		s.task.unsolved, s.task.skipped, tries.cleaning = unsolved, skipped, nil
		written, err := inside.start(invocation{
			command: &step.Command, at: step.At, quiet: true, stdin: step.Stdin, keep: use.Kept, handled: use.Handled, secret: use.Secret,
		})
		if err == nil {
			s.endTries(tries, false)
			s.task.r.Screen.Handling(s.task.view.Name, waiting) // the task goes on, so its end is no place for an error
			if last != nil {
				lastTry := s.shown(&step.Command, last)
				s.show(func(v *terminal.Task) { v.Step.FailedTries, v.Step.LastTry = failed, lastTry })
			}
			return nil
		}
		f := asFailure(err)
		if f != nil && (f.firm || f.final) {
			s.endTries(tries, false)
			return err
		}
		if f != nil {
			last, output, why = f, written, f.problem.MessageText()
			failed++
			err = inside.pause(step.Interval)
		}
		late, isLate := errors.AsType[*expired](err)
		if isLate {
			// A check inside this one knows the reason of a later try.
			late.lastTry = cmp.Or(late.lastTry, why)
			why = late.lastTry
		}
		if isLate && late.limit == mine {
			break
		}
		if err != nil {
			s.endTries(tries, isLate) // the time of a step around this check also shows the last try
			return err
		}
	}
	s.endTries(tries, true)
	if use.Kept {
		defer s.frame.WithOutput(s.outputOfFailure(output))()
	}
	if last == nil || step.OnError == nil {
		d := diagnostic.New(diagnostic.CheckTimeout, step.At, step.Timeout.Raw).WithCause(why)
		return s.handle(&failure{problem: d}, &step.Command, step.OnError, waiting)
	}
	return s.handle(last, &step.Command, step.OnError, waiting)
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
