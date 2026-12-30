package run_test

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/engine/plan"
	"github.com/is-equal/dale/internal/engine/process"
	"github.com/is-equal/dale/internal/engine/run"
	"github.com/is-equal/dale/internal/engine/schedule"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/system"
	"github.com/is-equal/dale/internal/terminal"
)

// ordered is a real screen where the print of the task held waits until the task until failed or ended,
// so that the test chooses the order.
type ordered struct {
	terminal.Screen
	held, until string
	once        sync.Once
	over        chan struct{}
}

func (o *ordered) Update(t terminal.Task) {
	o.Screen.Update(t)
	if t.Name == o.until && (t.Failing || t.State > terminal.Running) {
		o.once.Do(func() { close(o.over) })
	}
}

func (o *ordered) PrintText(s terminal.Stream, task string, line diagnostic.Text) {
	if task == o.held {
		<-o.over
	}
	o.Screen.PrintText(s, task, line)
}

// runGoal runs the task goal, which fails, and gives what dale wrote.
func runGoal(t *testing.T, source, held, until string) string {
	t.Helper()
	code, text := runWith(t, source, func(o *run.Options) {
		o.Screen = &ordered{Screen: o.Screen, held: held, until: until, over: make(chan struct{})}
	})
	if code == 0 {
		t.Errorf("the call worked:\n%s", text)
	}
	return text
}

// planOf gives the plan of the task goal. Its error is the one that stops the call before its first line. allowed has the
// errors of the check that the run must find by itself.
func planOf(t *testing.T, source string, allowed ...diagnostic.ID) (*plan.Plan, error) {
	t.Helper()
	file, problems := syntax.Parse("tasks.dale", source)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	project, problems := check.Check(file)
	for _, p := range problems {
		if p.Severity == diagnostic.Error && !slices.Contains(allowed, p.ID) {
			t.Fatal(p)
		}
	}
	world := eval.NewWorld(project, t.TempDir(), system.Detect(), time.Now, func(...string) {})
	return plan.Build(world, system.NewEnv(runtime.GOOS, os.Environ()), plan.Goal{Task: project.Task("goal")})
}

// runWith runs the task goal with the options that change changed, and gives its code and what dale wrote. For allowed, see
// planOf.
func runWith(t *testing.T, source string, change func(*run.Options), allowed ...diagnostic.ID) (code int, text string) {
	t.Helper()
	planned, err := planOf(t, source, allowed...)
	if err != nil {
		t.Fatal(err)
	}
	log, err := os.Create(filepath.Join(planned.World.Root, "log"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	screen := terminal.Open(terminal.Options{Out: log, Err: log, Plain: true, Now: time.Now})
	gate := &run.Gate{Machine: container{}, Policy: schedule.Policy{Off: true}, Now: time.Now}
	defer gate.Close()
	options := run.Options{
		Plan: planned, Screen: screen, Programs: process.New(process.Options{}), Gate: gate, Now: time.Now, Out: log, Err: log, Settle: func() {},
	}
	change(&options)
	code = run.Run(options)
	screen.Close()
	written, err := os.ReadFile(log.Name())
	if err != nil {
		t.Fatal(err)
	}
	return code, string(written)
}

func TestAFailureSaysThatOtherTasksContinueOnlyIfOneDoes(t *testing.T) {
	for _, one := range []struct {
		name, source, held, until string
		want                      int
	}{
		{"another task did not show its start yet", `
task goal {
  needs parallel {
    bad
    other
  }
}
task bad {
  fail "no"
}
task other {
  print "it goes on"
}
`, "other", "bad", 1},
		{"the other task ended", `
task goal {
  needs parallel {
    bad
    other
  }
}
task bad {
  print "after the other"
  fail "no"
}
task other {
  print "it ends first"
}
`, "bad", "other", 0},
		{"the others need the one that failed or come after it", `
task goal {
  needs parallel {
    bad
    dependent
  }
  needs later
  print "all"
}
task bad {
  fail "no"
}
task dependent {
  needs bad
  print "it needs bad"
}
task later {
  print "it comes after"
}
`, "", "", 0},
	} {
		t.Run(one.name, func(t *testing.T) {
			text := runGoal(t, one.source, one.held, one.until)
			if got := strings.Count(text, "bad failed, the other tasks continue\n"); got != one.want {
				t.Errorf("the line is there %d times, want %d:\n%s", got, one.want, text)
			}
		})
	}
}

func TestTheRunNeverGoesOnWithAValueThatAFunctionDidNotGive(t *testing.T) {
	for _, body := range []string{"  param base: text\n", "  return\n", "  if @root is \"\" {\n    return \"a\"\n  }\n"} {
		argument := map[bool]string{true: " base=x"}[strings.Contains(body, "param")]
		source := "task goal {\n  dir = run place" + argument + "\n  print \"${dir}/cache\"\n}\nfunction place {\n" + body + "}\n"
		code, text := runWith(t, source, func(*run.Options) {}, diagnostic.NoReturn)
		if code != 2 || strings.Contains(text, "/cache") || !strings.Contains(text, "place can end without a return") {
			t.Errorf("code %d with\n%s\n%s", code, source, text)
		}
	}
}
