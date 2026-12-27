package run

import (
	"context"
	"time"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/process"
)

// This file has every wait of the steps, so that none forgets what can end them.

// stop closes when no new step starts. Only three quick Ctrl-C stop an on exit.
func (s *scope) stop() <-chan struct{} {
	if s.cleanup {
		return s.task.r.Programs.Forced()
	}
	return s.task.r.stopped()
}

// stopped is Interrupted. The screen knows first that its output is lost, and Interrupted closes a moment later, so that
// moment passes here and no step starts in it.
func (r *runner) stopped() <-chan struct{} {
	if isClosed(r.Screen.OutputLost()) {
		<-r.Interrupted
	}
	return r.Interrupted
}

// written gives the error that ends the steps after all that they wrote is in the output, or nil.
func (s *scope) written() error {
	s.task.r.Screen.Flush()
	return s.over()
}

// over gives the error that ends the steps now, or nil. A long work asks it between two pieces.
func (s *scope) over() error {
	if isClosed(s.stop()) {
		return errInterrupted
	}
	if s.limit != nil && !s.task.r.Now().Before(s.limit.at) {
		return &expired{limit: s.limit}
	}
	return nil
}

// wait gives what comes, unless something ends the steps first.
func wait[T any](s *scope, comes <-chan T) (T, error) {
	var none T
	var late <-chan time.Time
	if s.limit != nil {
		timer := time.NewTimer(s.limit.at.Sub(s.task.r.Now()))
		defer timer.Stop()
		late = timer.C
	}
	select {
	case got := <-comes:
		return got, s.over()
	case <-s.stop():
		return none, errInterrupted
	case <-late:
		return none, &expired{limit: s.limit}
	}
}

// waitWork waits for a work that nothing can stop. If the steps end first, the work goes on alone until dale ends.
func waitWork[T any](s *scope, work func() T) (T, error) {
	done := make(chan T, 1)
	go func() { done <- work() }()
	return wait(s, done)
}

// waitProgram waits for the end of a program. process stops it at Ctrl-C and at its timeout, and here it stops when dale
// takes no more of its output. The program can clean first, as at a timeout, and one that goes on writing does not wait,
// because dale still reads its output and throws it away.
func waitProgram(running process.Running, refused <-chan struct{}) (process.Exit, process.Usage) {
	ended := make(chan struct{})
	defer close(ended)
	go func() {
		select {
		case <-refused:
			running.Stop(endGrace)
		case <-ended:
		}
	}()
	return running.Wait()
}

// waitTask waits for a task that another one started. Its own steps end at a Ctrl-C.
func waitTask(k *task) { <-k.ended }

// answerPresses says how to stop an on exit, because a Ctrl-C does not reach its programs.
func (r *runner) answerPresses(ended <-chan struct{}) {
	for {
		select {
		case <-ended:
			return
		case <-r.Pressed:
			if r.cleaning.Load() > 0 && !isClosed(r.Programs.Forced()) {
				r.Screen.Note(diagnostic.Say("On exit: running, press Ctrl-C three times quickly to stop it"))
				return
			}
		}
	}
}

func isClosed(c <-chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

// untilClosed gives a context that ends with done. The caller calls cancel, which ends the goroutine.
func untilClosed(done <-chan struct{}) (ctx context.Context, cancel context.CancelFunc) {
	ctx, cancel = context.WithCancel(context.Background())
	go func() {
		select {
		case <-done:
			cancel()
		case <-ctx.Done():
		}
	}()
	return ctx, cancel
}
