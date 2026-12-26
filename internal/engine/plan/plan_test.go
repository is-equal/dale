package plan_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/engine/plan"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/system"
)

func TestAPlanGoesUpTo1000TasksInAnyForm(t *testing.T) {
	for name, needsOf := range map[string]func(i, count int) string{
		"a chain": func(i, count int) string {
			if i == count-1 {
				return ""
			}
			return fmt.Sprintf("  needs t%d\n", i+1)
		},
		"one task that needs all the others": func(i, count int) string {
			if i > 0 {
				return ""
			}
			var needs strings.Builder
			for other := 1; other < count; other++ {
				fmt.Fprintf(&needs, "  needs t%d\n", other)
			}
			return needs.String()
		},
	} {
		t.Run(name, func(t *testing.T) {
			for count, fits := range map[int]bool{1000: true, 1001: false} {
				var source strings.Builder
				for i := range count {
					fmt.Fprintf(&source, "task t%d {\n%s  print \"x\"\n}\n", i, needsOf(i, count))
				}
				_, err := build(t, source.String(), "t0")
				d, isTooBig := errors.AsType[diagnostic.Problem](err)
				if fits && err != nil || !fits && !(isTooBig && d.ID == diagnostic.TooBig) {
					t.Errorf("%d tasks give %v", count, err)
				}
			}
		})
	}
}

func build(t *testing.T, source, task string, env ...string) (*plan.Plan, error) {
	t.Helper()
	file, problems := syntax.Parse("tasks.dale", source)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	project, problems := check.Check(file)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	world := eval.NewWorld(project, t.TempDir(), system.Info{}, time.Now, func(...string) {})
	return plan.Build(world, system.NewEnv("linux", env), plan.Goal{Task: project.Task(task)})
}

func TestAVariableWithTheDefaultOfAnEmptyTextIsNotInTheEnvironment(t *testing.T) {
	planned, err := build(t, "task t {\n  env MODE: text = \"\"\n  env AREA: text = \"eu\"\n  print \"${MODE}${AREA}\"\n}\n", "t", "MODE=", "AREA=")
	if err != nil {
		t.Fatal(err)
	}
	env := planned.Tasks[0].Frame.Env
	if text, exists := env.Lookup("MODE"); exists {
		t.Errorf("MODE is %q", text)
	}
	if text, _ := env.Lookup("AREA"); text != "eu" {
		t.Errorf("AREA is %q", text)
	}
}
