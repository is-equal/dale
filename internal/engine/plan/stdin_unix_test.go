//go:build unix

package plan_test

import (
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/engine/plan"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/system"
)

func TestThePlanDoesNotKeepTheFileOfStdinOpen(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "input")
	if err := system.WriteText(path, "x", false); err != nil {
		t.Fatal(err)
	}
	file, _ := syntax.Parse("tasks.dale", "task t {\n  run cat {\n    stdin file \"input\"\n  }\n}\n")
	project, _ := check.Check(file)
	world := eval.NewWorld(project, root, system.Detect(), time.Now, func(...string) {})
	planned, err := plan.Build(world, system.NewEnv("linux", nil), plan.Goal{Task: project.Task("t")})
	if err != nil || planned.MissingFile != nil {
		t.Fatal(err, planned.MissingFile)
	}
	var input, open unix.Stat_t
	if err := unix.Stat(path, &input); err != nil {
		t.Fatal(err)
	}
	for fd := range 256 {
		if unix.Fstat(fd, &open) == nil && open.Dev == input.Dev && open.Ino == input.Ino {
			t.Errorf("the file is still open as %d", fd)
		}
	}
}
