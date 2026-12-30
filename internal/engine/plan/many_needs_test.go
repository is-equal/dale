package plan_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/engine/plan"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/system"
)

// BenchmarkAFileOf1000TasksWith60NeedsEach has the largest plan, where each task needs the next 60. dale --check tells
// the secrets of all tasks, and a call of t0 reaches all of them.
func BenchmarkAFileOf1000TasksWith60NeedsEach(b *testing.B) {
	var source strings.Builder
	for i := range 1000 {
		fmt.Fprintf(&source, "task t%d {\n", i)
		for need := i + 1; need < min(1000, i+61); need++ {
			fmt.Fprintf(&source, "  needs t%d\n", need)
		}
		source.WriteString("  print \"x\"\n}\n")
	}
	file, problems := syntax.Parse("tasks.dale", source.String())
	if len(problems) > 0 {
		b.Fatal(problems)
	}
	project, problems := check.Check(file)
	if len(problems) > 0 {
		b.Fatal(problems)
	}
	world := eval.NewWorld(project, b.TempDir(), system.Info{}, time.Now, func(...string) {})
	env := system.NewEnv("linux", nil)
	b.Run("the secrets of dale --check", func(b *testing.B) {
		for b.Loop() {
			plan.TellAllSecrets(world, env)
		}
	})
	b.Run("the plan of t0", func(b *testing.B) {
		for b.Loop() {
			plan.TellSecrets(world, env, project.Task("t0"))
			if _, err := plan.Build(world, env, plan.Goal{Task: project.Task("t0")}); err != nil {
				b.Fatal(err)
			}
		}
	})
}
