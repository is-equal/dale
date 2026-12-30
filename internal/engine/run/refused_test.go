package run_test

import (
	"fmt"
	"maps"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/is-equal/dale/internal/engine/process"
	"github.com/is-equal/dale/internal/engine/run"
)

// refusing is the programs of a system that refuses something, which a test cannot cause in a real one.
type refusing struct {
	start error // of each program
	exit  process.Exit
	end   error // of the programs that a task left behind
}

func (r refusing) Start(process.Command, process.UnitID) (process.Running, error) {
	if r.start != nil {
		return nil, r.start
	}
	return r, nil
}

func (r refusing) End(process.UnitID, time.Duration) error { return r.end }
func (r refusing) Forced() <-chan struct{}                 { return nil }
func (r refusing) Sample() process.Usage                   { return process.Usage{} }
func (r refusing) Wait() (process.Exit, process.Usage)     { return r.exit, process.Usage{} }
func (r refusing) Stop(time.Duration)                      {}

type refusalCase struct {
	steps    string
	programs refusing
	want     string
	code     int // 0: any code but 0
}

// startRefused is a case of a system that does not start the program, with err.
func startRefused(err error, want string, code int) refusalCase {
	return refusalCase{"run go", refusing{start: fmt.Errorf("cannot start go: %w", err)}, want, code}
}

func TestARefusalOfTheSystemIsNeverASuccessAndHasItsReason(t *testing.T) {
	cannotStop := fmt.Errorf("%w act", process.ErrCannotStop)
	cases := map[string]refusalCase{
		// An error of the environment is 2, because 126 is only for a file that the system refuses to run (language.md 3.11).
		"too many open files":                               {"run go", refusing{start: fmt.Errorf("cannot start go: %w", syscall.EMFILE)}, "error: go cannot start\n  Cause: " + syscall.EMFILE.Error(), 2},
		"no more processes":                                 {"run go", refusing{start: fmt.Errorf("cannot start go: %w", syscall.EAGAIN)}, "Cause: " + syscall.EAGAIN.Error(), 2},
		"no permission to run":                              {"run go", refusing{start: fmt.Errorf("cannot start go: %w", syscall.EACCES)}, "Cause: " + syscall.EACCES.Error(), 126},
		"a program that cannot be stopped and ended with 0": {"run go", refusing{exit: process.Exit{Err: cannotStop}, end: cannotStop}, "Cause: cannot stop act", 0},
		"and ran out of time":                               {"run go {\n    timeout 1m\n  }", refusing{exit: process.Exit{Code: 124, TimedOut: true, Err: cannotStop}}, "Cause: cannot stop act", 0},
		"and ended with 1":                                  {"run go", refusing{exit: process.Exit{Code: 1, Err: cannotStop}}, "Cause: cannot stop act", 0},
		"and has an on error":                               {"run go {\n    on error {\n      print \"ignored\"\n    }\n  }", refusing{exit: process.Exit{Err: cannotStop}, end: cannotStop}, "error: cannot stop act", 0},
		"what a task left behind cannot be stopped":         {"run go", refusing{end: cannotStop}, "error: cannot stop act", 0},
	}
	maps.Copy(cases, systemRefusals)
	for name, one := range cases {
		t.Run(name, func(t *testing.T) {
			code, text := runWith(t, "task goal {\n  "+one.steps+"\n}\n", func(o *run.Options) { o.Programs = one.programs })
			if code == 0 || one.code != 0 && code != one.code || !strings.Contains(text, one.want) || strings.Contains(text, "done") || strings.Count(text, "cannot stop act") > 1 {
				t.Errorf("the code is %d and not %d, or the output has no %q:\n%s", code, one.code, one.want, text)
			}
		})
	}
}
