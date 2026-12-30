package plan_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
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
	world := eval.NewWorld(project, root, system.Info{Name: "windows"}, time.Now, func(...string) {})
	env := system.NewEnv("windows", []string{"PATHEXT=.COM;.EXE;.BAT;.CMD"})
	for task, want := range map[string]string{
		"script": `error: ./deploy.sh exists, but Windows cannot start this type of file
  Cause: script uses it
  Next: write the program that reads the file before its path, as in run PROGRAM FILE`,
		"missing": "error: ./missing.sh does not exist\n  Cause: missing uses it",
		"program": "",
	} {
		planned, err := plan.Build(world, env, plan.Goal{Task: project.Task(task)})
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		if d, ok := errors.AsType[diagnostic.Problem](plan.Require(project, planned.Uses)); ok {
			got = d.Text()
		}
		if got != want {
			t.Errorf("%s:\n%s\nwant:\n%s", task, got, want)
		}
	}
}

// "web/.." is the project folder, but "link/.." is the folder around the target of the link, because the system follows
// the link before the "..".
func TestAProgramWithAPathIsOneProgramForEachRealFolder(t *testing.T) {
	file, problems := syntax.Parse("tasks.dale", `
task t {
  run ./tool
  in "web" {
    in ".." run ./tool
  }
  in "link" {
    in ".." run ./tool
  }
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
	for _, folder := range []string{"web", "other/inner"} {
		if err := os.MkdirAll(filepath.Join(root, folder), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, tool := range []string{"tool", "other/tool"} {
		if err := os.WriteFile(filepath.Join(root, tool), nil, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(root, "other", "inner"), filepath.Join(root, "link")); err != nil {
		t.Skip("this system makes no link:", err)
	}
	world := eval.NewWorld(project, root, system.Info{Name: runtime.GOOS}, time.Now, func(...string) {})
	planned, err := plan.Build(world, system.NewEnv(runtime.GOOS, nil), plan.Goal{Task: project.Task("t")})
	if err != nil {
		t.Fatal(err)
	}
	var programs []plan.Use
	for _, use := range planned.Uses {
		if !slices.ContainsFunc(programs, use.Same) {
			programs = append(programs, use)
		}
	}
	var lines []int
	for _, use := range programs {
		lines = append(lines, use.Place.Line)
	}
	if want := []int{3, 8}; !slices.Equal(lines, want) {
		t.Errorf("the programs are at the lines %v, want %v", lines, want)
	}
	for _, use := range planned.Uses {
		if use.Same(programs[0]) && use.From != (diagnostic.Text{}) {
			t.Errorf("the program of line %d starts from the folder %s, and not from the project folder", use.Place.Line, use.From)
		}
	}
	// The shorter path "." is the project folder, and not the folder where the program starts.
	if got := programs[1].From.String(); got != "link/.." {
		t.Errorf("the program of line 8 starts from the folder %q, want %q", got, "link/..")
	}
}
