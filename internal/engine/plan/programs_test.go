package plan_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/engine/plan"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/system"
)

func TestAFileThatWindowsCannotStartIsNotCalledMissing(t *testing.T) {
	file, problems := syntax.Parse("tasks.dale", `
task script {
  run ./deploy.sh
}
task missing {
  run ./missing.sh
}
task program {
  run ./build
}
`)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	project, problems := check.Check(file)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	root := t.TempDir()
	for _, name := range []string{"deploy.sh", "build.cmd"} {
		if err := os.WriteFile(filepath.Join(root, name), nil, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	world := &eval.World{Project: project, Root: root, System: system.Info{Name: "windows"}, Now: time.Now}
	env := system.NewEnv("windows", []string{"PATHEXT=.COM;.EXE;.BAT;.CMD"})
	for task, want := range map[string]string{
		"script": `error: ./deploy.sh exists, but Windows cannot start this type of file
  Cause: script uses it
  Next: write the program that reads the file before its path, as in run PROGRAM FILE`,
		"missing": "error: ./missing.sh is not installed\n  Cause: missing uses it",
		"program": "",
	} {
		planned, err := plan.Build(world, env, plan.Goal{Task: project.Task(task)})
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		if d, ok := errors.AsType[diagnostic.Problem](plan.Require(project, planned.Uses)); ok {
			got = d.Text("")
		}
		if got != want {
			t.Errorf("%s:\n%s\nwant:\n%s", task, got, want)
		}
	}
}
