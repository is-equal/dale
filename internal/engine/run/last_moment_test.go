package run_test

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/process"
	"github.com/is-equal/dale/internal/engine/run"
	"github.com/is-equal/dale/internal/terminal"
)

// watched is a real screen that calls printed after each print, and ended when a task ended.
type watched struct {
	terminal.Screen
	printed func()
	ended   func(task string)
}

func (w watched) PrintText(s terminal.Stream, task string, line diagnostic.Text) {
	w.Screen.PrintText(s, task, line)
	if w.printed != nil {
		w.printed()
	}
}

func (w watched) Update(t terminal.Task) {
	w.Screen.Update(t)
	if w.ended != nil && t.State > terminal.Running {
		w.ended(t.Name)
	}
}

// ctrlC gives the options a Ctrl-C that comes when press runs.
func ctrlC(o *run.Options) (press func()) {
	interrupted := make(chan struct{})
	o.Interrupted, o.StoppedBy = interrupted, func() run.Stop { return run.Stop{Name: "Ctrl-C", Code: 130} }
	return sync.OnceFunc(func() { close(interrupted) })
}

// full is a screen whose first print fails. As in dale, what stops the run comes from another goroutine, so it comes later.
type full struct {
	terminal.Screen
	lost func()
	gone chan struct{}
}

func (f full) PrintText(terminal.Stream, string, diagnostic.Text) { f.lost() }

func (f full) OutputLost() <-chan struct{} { return f.gone }

// counted is the programs of dale that all work, and keeps the words of each one that started.
type counted struct {
	refusing
	started *[]string
}

func (c counted) Start(p process.Command, _ process.UnitID) (process.Running, error) {
	*c.started = append(*c.started, strings.Join(p.Args, " "))
	return c.refusing, nil
}

func TestNoStepStartsAfterAWriteThatFailedAndTheOnExitStillRuns(t *testing.T) {
	for name, file := range map[string]string{
		"the next step":      "task goal {\n  on exit {\n    run go cleans\n  }\n  print \"x\"\n  run go never\n}\n",
		"a hidden program":   "task goal {\n  on exit {\n    run go cleans\n  }\n  print \"x\"\n  quiet run go never\n}\n",
		"a function":         "task goal {\n  on exit {\n    run go cleans\n  }\n  run says\n  run go never\n}\n\nfunction says {\n  print \"x\"\n}\n",
		"the task after it":  "task goal {\n  needs a\n  run go never\n}\n\ntask a {\n  on exit {\n    run go cleans\n  }\n  print \"x\"\n}\n",
		"no step after this": "task goal {\n  on exit {\n    run go cleans\n  }\n  print \"x\"\n}\n",
	} {
		t.Run(name, func(t *testing.T) {
			var started []string
			_, text := runWith(t, file, func(o *run.Options) {
				press, gone := ctrlC(o), make(chan struct{})
				o.StoppedBy = func() run.Stop { return run.Stop{Name: "a failed write", Code: 1} }
				o.Programs = counted{started: &started}
				o.Screen = full{o.Screen, sync.OnceFunc(func() {
					close(gone)
					time.AfterFunc(50*time.Millisecond, press)
				}), gone}
			})
			if !slices.Equal(started, []string{"cleans"}) || !strings.Contains(text, "by a failed write") {
				t.Errorf("the programs that started are %q:\n%s", started, text)
			}
		})
	}
}

func expectEnd(t *testing.T, code int, text string, wantCode int, want string) {
	t.Helper()
	if code != wantCode || !strings.Contains(text, want) {
		t.Errorf("the code is %d, want %d with %q in:\n%s", code, wantCode, want, text)
	}
}

func TestTheLastStepIsNoSuccessIfItsTimeEndedOrACtrlCCameWhileItRan(t *testing.T) {
	code, text := runWith(t, "task goal {\n  print \"x\"\n}\n", func(o *run.Options) {
		o.Screen = watched{Screen: o.Screen, printed: ctrlC(o)}
	})
	expectEnd(t, code, text, 130, "by Ctrl-C")

	code, text = runWith(t, "task goal {\n  run slow {\n    timeout 1m\n  }\n}\n\nfunction slow {\n  print \"x\"\n}\n", func(o *run.Options) {
		now := time.Now()
		o.Now = func() time.Time { return now }
		o.Screen = watched{Screen: o.Screen, printed: func() { now = now.Add(time.Hour) }}
	})
	expectEnd(t, code, text, 1, "slow ran out of time after 1m")
}

func TestACtrlCAfterTheEndOfAllTheWorkChangesNoResult(t *testing.T) {
	for name, one := range map[string]struct {
		file, after string // the task whose end the Ctrl-C comes after
		code        int
		want        string
	}{
		"the only task":                  {"task goal {\n  print \"x\"\n}\n", "goal", 0, "goal   done"},
		"a task that failed":             {"task goal {\n  fail \"no\"\n}\n", "goal", 1, "error: no"},
		"a need of a task without steps": {"task goal {\n  needs a\n}\ntask a {\n  print \"x\"\n}\n", "a", 0, "goal   done"},
		"a need that failed":             {"task goal {\n  needs a\n  print \"y\"\n}\ntask a {\n  fail \"no\"\n}\n", "a", 1, "goal   failed   because a failed"},
		"a need of a task with steps":    {"task goal {\n  needs a\n  print \"y\"\n}\ntask a {\n  print \"x\"\n}\n", "a", 130, "goal   skipped"},
	} {
		t.Run(name, func(t *testing.T) {
			code, text := runWith(t, one.file, func(o *run.Options) {
				press := ctrlC(o)
				o.Screen = watched{Screen: o.Screen, ended: func(task string) {
					if task == one.after {
						press()
					}
				}}
			})
			expectEnd(t, code, text, one.code, one.want)
		})
	}
}
