package run

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/is-equal/dale/internal/engine/process"
	"github.com/is-equal/dale/internal/terminal"
)

// neverStarts is the programs of a dale that starts none.
type neverStarts struct {
	process.Launcher
	forced chan struct{}
}

func (n neverStarts) Forced() <-chan struct{} { return n.forced }

// neverLost is a screen whose output always works.
type neverLost struct{ terminal.Screen }

func (neverLost) OutputLost() <-chan struct{} { return nil }

// already is for what happened before the wait.
const already = -1

// closesAfter gives a channel that never closes if d is 0.
func closesAfter(d time.Duration) chan struct{} {
	c := make(chan struct{})
	if d == already {
		close(c)
	}
	if d > 0 {
		time.AfterFunc(d, func() { close(c) })
	}
	return c
}

// The clock of synctest moves only when everybody waits, so a wait that forgets what can end it fails at once.
func TestAWaitEndsAtTheFirstOfWhatComesTheLimitAndCtrlC(t *testing.T) {
	late, interrupted := (&expired{}).Error(), errInterrupted.Error()
	for name, one := range map[string]struct {
		comes, limit, pressed, forced time.Duration // 0: never
		cleanup                       bool
		after                         time.Duration
		want                          string
	}{
		"what comes":              {comes: 1, limit: 5, pressed: 6, after: 1},
		"what comes, no limit":    {comes: 5, after: 5},
		"the limit":               {limit: 5, after: 5, want: late},
		"both the limit":          {comes: already, limit: already, want: late},
		"both Ctrl-C":             {comes: already, pressed: already, want: interrupted},
		"Ctrl-C":                  {limit: 5, pressed: 1, after: 1, want: interrupted},
		"one Ctrl-C in on exit":   {comes: 5, pressed: 1, cleanup: true, after: 5},
		"three Ctrl-C in on exit": {pressed: 1, forced: 2, cleanup: true, after: 2, want: interrupted},
	} {
		t.Run(name, func(t *testing.T) {
			for range 20 { // a select with two that are ready takes any of them
				synctest.Test(t, func(t *testing.T) {
					began := time.Now()
					r := &runner{Options: Options{Now: time.Now, Screen: neverLost{}, Interrupted: closesAfter(one.pressed), Programs: neverStarts{forced: closesAfter(one.forced)}}}
					s := &scope{task: &task{r: r}, cleanup: one.cleanup}
					if one.limit != 0 {
						s.limit = &limit{at: began.Add(one.limit)}
					}
					_, err := wait(s, closesAfter(one.comes))
					got := ""
					if err != nil {
						got = err.Error()
					}
					if after := time.Since(began); got != one.want || after != one.after {
						t.Fatalf("it ended after %d with %q, want %d with %q", after, got, one.after, one.want)
					}
				})
			}
		})
	}
}
