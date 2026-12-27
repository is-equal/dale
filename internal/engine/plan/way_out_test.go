package plan_test

import (
	"errors"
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

// problemOf gives the first error that dale --check finds in a file, on a computer without programs. As there, a missing
// program comes after the mistakes of the file.
func problemOf(t *testing.T, source string) diagnostic.Problem {
	t.Helper()
	file, found := syntax.Parse("tasks.dale", source)
	if len(found) > 0 {
		return found[0]
	}
	project, found := check.Check(file)
	for _, d := range found {
		if d.Severity == diagnostic.Error {
			return d
		}
	}
	uses, _, err := plan.AllUses(eval.NewWorld(project, t.TempDir(), system.Info{Name: "linux"}, time.Now, func(...string) {}), system.NewEnv("linux", nil))
	d, _ := errors.AsType[diagnostic.Problem](err)
	for i := range uses {
		missing, _ := errors.AsType[diagnostic.Problem](plan.Require(project, uses[i:i+1]))
		if d.ID == "" || missing.ID == diagnostic.TaskAsProgram {
			d = missing
		}
	}
	return d
}

// wrong is the line that has the error, and [ ] in fixed is the way out that the error shows. An error whose way out is
// only words has it written by hand in fixed.
func TestTheWayOutOfAnErrorIsAccepted(t *testing.T) {
	const build = "\ntask build {\n  param app: text = \"x\"\n  run npm ${app}\n}\n"
	tests := map[string]struct{ wrong, says, fixed string }{
		"a task as the first step": {
			"task a {\n  run build app=web\n  run npm\n}" + build, "did you mean: needs build app=web",
			"task a {\n  [suggestion]\n  run npm\n}" + build,
		},
		"a task below lines that prepare": {
			"task a {\n  param app: text\n  needs other\n  tag = run git\n  print tag\n  run build app=${app}\n}\ntask other {\n  run npm\n}" + build,
			"did you mean: needs build app=${app}",
			"task a {\n  param app: text\n  needs other\n  tag = run git\n  print tag\n  [suggestion]\n}\ntask other {\n  run npm\n}" + build,
		},
		"a task with a value of such a line": {
			"task a {\n  tag = run git\n  run build app=${tag}\n}" + build, "Next: put the steps of build in a function",
			"function make {\n  param app: text\n  run npm ${app}\n}\ntask a {\n  tag = run git\n  run make app=${tag}\n}\n",
		},
		"a needs below a step": {
			"task a {\n  run git\n  needs build\n}" + build, "Cause: before needs go only name = …, print, confirm, fail, return, and an if with only these",
			"task a {\n  tag = run git\n  if tag is \"\" {\n    fail \"no tag\"\n  }\n  print tag\n  confirm \"Go?\"\n  needs build\n}" + build,
		},
		"a confirm in a function": {
			"task a {\n  run ship\n}\nfunction ship {\n  confirm \"Go?\"\n  run npm\n}\n", "Next: put confirm in the task, before run ship",
			"task a {\n  confirm \"Go?\"\n  run ship\n}\nfunction ship {\n  run npm\n}\n",
		},
		"a task in the middle": {
			"task a {\n  for app in [\"b\"] {\n    run build app=${app}\n  }\n}" + build,
			"Next: put the steps of build in a function, and call the function here and in build",
			"function make {\n  param app: text\n  run npm ${app}\n}\ntask build {\n  param app: text = \"x\"\n  run make app=${app}\n}\n" +
				"task a {\n  for app in [\"b\"] {\n    run make app=${app}\n  }\n}\n",
		},
		"a task after a program": {
			"task a {\n  run git\n  run build\n}" + build, "Next: put the steps of build in a function",
			"function make {\n  run npm\n}\ntask a {\n  run git\n  run make\n}\ntask build {\n  run make\n}\n",
		},
		"a task with a param that the call leaves out": {
			"task a {\n  run build\n}\ntask build {\n  param app: text\n  run npm ${app}\n}\n", "Next: put the steps of build in a function",
			"function make {\n  param app: text\n  run npm ${app}\n}\ntask a {\n  run make app=web\n}\ntask build {\n  param app: text\n  run make app=${app}\n}\n",
		},
		"a task that has no such param": {
			"task a {\n  run build mode=web\n}" + build, "Next: put the steps of build in a function",
			"function make {\n  run npm\n}\ntask a {\n  run make\n}\ntask build {\n  run make\n}\n",
		},
		"a task that does not take the value": {
			"task a {\n  run build app=web\n}\ntask build {\n  param app: api or site\n  run npm ${app}\n}\n", "Next: put the steps of build in a function",
			"function make {\n  param app: api or site\n  run npm ${app}\n}\ntask a {\n  run make app=api\n}\ntask build {\n  param app: api or site\n  run make app=${app}\n}\n",
		},
		"a task that needs this one": {
			"task a {\n  run build\n}\ntask build {\n  needs a\n  run npm\n}\n", "Next: put the steps of build in a function",
			"function make {\n  run npm\n}\ntask a {\n  run make\n}\ntask build {\n  needs a\n  run make\n}\n",
		},
		"a value if the command fails": {
			"task a {\n  tag = run git describe {\n    on error {\n      tag = \"dev\"\n    }\n  }\n  print tag\n}\n", "tag = @output",
			"task a {\n  [next]\n  print tag\n}\n",
		},
		"a value of a program that reads": {
			"task a {\n  sum = run shasum {\n    stdin \"b\"\n  }\n  print sum\n}\n", "sum = @output",
			"task a {\n  [next]\n  print sum\n}\n",
		},
		"a command as a question": {
			"task a {\n  if run git diff --quiet {\n    print \"clean\"\n  }\n}\n", "worked = no",
			"task a {\n  [next]\n  if worked {\n    print \"clean\"\n  }\n}\n",
		},
		"the output of a command in a question": {
			"task a {\n  if run git branch --show-current is \"main\" {\n    print \"b\"\n  }\n}\n", "output = run git branch --show-current",
			"task a {\n  [next]\n  if output is \"main\" {\n    print \"b\"\n  }\n}\n",
		},
		"a param that changes": {
			"task a {\n  param tag: text = \"\"\n  if tag is \"\" {\n    tag = \"dev\"\n  }\n  print tag\n}\n",
			"Next: write new_tag = tag before the other steps, and change new_tag",
			"task a {\n  param tag: text = \"\"\n  new_tag = tag\n  if tag is \"\" {\n    new_tag = \"dev\"\n  }\n  print new_tag\n}\n",
		},
		"a secret of only one side": {
			"task a {\n  param to: dev or prod\n  if to is prod {\n    env TOKEN: secret\n    run npm ${TOKEN}\n  }\n}\n",
			`Next: write env TOKEN: secret = "" there. In this block, use fail if TOKEN is ""`,
			"task a {\n  param to: dev or prod\n  env TOKEN: secret = \"\"\n  if to is prod {\n    if TOKEN is \"\" {\n      fail \"TOKEN is missing\"\n    }\n    run npm ${TOKEN}\n  }\n}\n",
		},
		"a variable of a block that no line reads": {
			"task a {\n  in \"web\" {\n    env MODE: text = \"b\"\n    run npm\n  }\n}\n", "so this line goes at the start of the task",
			"task a {\n  env MODE: text = \"b\"\n  in \"web\" {\n    run npm\n  }\n}\n",
		},
		"a function in another folder": {
			"function f {\n  run npm\n}\ntask a {\n  in \"web\" run f\n}\n",
			"Next: give f a param for the folder, as in run f dir=web, and write in dir run … inside it",
			"function f {\n  param dir: text\n  in dir run npm\n}\ntask a {\n  run f dir=web\n}\n",
		},
		"an on exit in a for": {
			"task a {\n  for b in [\"c\"] {\n    on exit {\n      run npm ${b}\n    }\n  }\n  run npm\n}\n", "Put it before the for, with a for of its own inside",
			"task a {\n  on exit {\n    for b in [\"c\"] {\n      run npm ${b}\n    }\n  }\n  for b in [\"c\"] {\n    run npm ${b}\n  }\n  run npm\n}\n",
		},
		"a name after in": {
			"task a {\n  in \"web\" sha = run git log -1\n  print sha\n}\n", `did you mean: sha = in "web" run git log -1`,
			"task a {\n  [suggestion]\n  print sha\n}\n",
		},
		"another type": {
			"task a {\n  tags = run git tag\n  tags = text tags lines\n  print tags\n}\n", "so give the new value another name",
			"task a {\n  tags = run git tag\n  lines = text tags lines\n  print lines\n}\n",
		},
		"a value of only one side": {
			"task a {\n  param prod: yes or no = no\n  if prod {\n    flags = \"-m\"\n  }\n  run npm ${flags}\n}\n", "Give it one before that block",
			"task a {\n  param prod: yes or no = no\n  flags = \"\"\n  if prod {\n    flags = \"-m\"\n  }\n  run npm ${flags}\n}\n",
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			d := problemOf(t, test.wrong)
			if text := d.Text(""); !strings.Contains(text, test.says) {
				t.Errorf("the error does not say %q:\n%s", test.says, text)
			}
			_, next, _ := strings.Cut(d.Next, ":\n")
			fixed := strings.NewReplacer("[suggestion]", d.Suggestion, "[next]", next).Replace(test.fixed)
			if left := problemOf(t, fixed); left.Message != "" && left.ID != diagnostic.NotInstalled {
				t.Errorf("the way out is wrong too:\n%s\n%s", fixed, left.Text(fixed))
			}
		})
	}
}

// A needs has no block and no in, so a suggestion of it would lose the setting in silence.
func TestATaskAsAProgramWithASettingHasNoNeedsAsItsWayOut(t *testing.T) {
	for _, step := range []string{
		"in \"web\" run build", "quiet run build", "run build {\n    stdin \"x\"\n  }", "run build {\n    timeout 1m\n  }",
		"run build {\n    print \"x\"\n  }",
	} {
		d := problemOf(t, "task a {\n  "+step+"\n}\ntask build {\n  run npm\n}\n")
		if d.ID != diagnostic.TaskAsProgram || d.Suggestion != "" || !strings.Contains(d.Next, "put the steps of build in a function") {
			t.Errorf("%s\n%s", step, d.Text(""))
		}
	}
}

func TestATaskThatCallsAProgramWithItsOwnNameNeedsTheProgram(t *testing.T) {
	if d := problemOf(t, "task npm {\n  run npm\n}\n"); d.ID != diagnostic.NotInstalled {
		t.Errorf("got %s", d.Text(""))
	}
}

func TestAVariableInABlockOfOneTaskDoesNotStopTheOthers(t *testing.T) {
	file, _ := syntax.Parse("tasks.dale", "task a {\n  in \"web\" {\n    env MODE: text = \"b\"\n    run npm\n  }\n}\ntask b {\n  print \"b\"\n}\n")
	project, _ := check.Check(file)
	world := eval.NewWorld(project, t.TempDir(), system.Info{Name: "linux"}, time.Now, func(...string) {})
	for task, want := range map[string]diagnostic.ID{"a": diagnostic.EnvPlace, "b": ""} {
		_, err := plan.Build(world, system.NewEnv("linux", nil), plan.Goal{Task: project.Task(task)})
		if d, _ := errors.AsType[diagnostic.Problem](err); d.ID != want {
			t.Errorf("%s: got %v, want %q", task, err, want)
		}
	}
}
