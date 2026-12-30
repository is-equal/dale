package main

import (
	"strings"
	"testing"
)

// unfinished has one problem in each task and function, except in the ones that the name says.
const unfinished = `
task right {
  needs fine
  run act right
}

task fine { run helper }

function helper { run act helper }

# Each line below is what is left when a person takes out a step to try something.
task empty {
  help "Later"
}

task nothing {
}

task block {
  if @system is macos {
  }
  run act block {
    on error { }
  }
  tag = run act block {
    on error { }
  }
  run act ${tag}
}

task unused {
  tag = "v1"
  run act unused
}

task result {
  program act exists
  run act result
}

task never {
  return
  run act never
}

task exit {
  run act exit
  on exit { run act clean }
}

function open {
}

function unread {
  tag = "v1"
}

function half {
  if @system is macos { return "a" }
}

task calls { run open }

task needs-calls { needs calls }

task calls-unread { run unread }

task calls-half {
  x = run half
  run act ${x}
}
`

func TestAnUnfinishedPartStopsOnlyTheCallsThatReachIt(t *testing.T) {
	s := newStage(t, unfinished)
	s.joined = true
	const line = "11 problems outside the tasks of this call. To see them, run \"dale --check\"\n"
	output, order := s.perform(0, nil, "right")
	expectOrder(t, order, "helper", "right")
	if !strings.HasPrefix(output, line) || strings.Count(output, "dale --check") != 1 {
		t.Errorf("the call does not start with its line:\n%s", output)
	}
	output, _ = s.perform(0, nil, "right", "--dry-run")
	expectText(t, output, line)
	for _, args := range [][]string{{"--help"}, {"right", "--help"}} {
		if output, _ = s.perform(0, nil, args...); strings.Contains(output, "problem") {
			t.Errorf("%v\n%s", args, output)
		}
	}
	for task, want := range map[string]string{
		"nothing": "task nothing has no step", "block": "if has no step", "unused": "tag is never used",
		"result": "the result of program exists is not used", "never": "this step never runs", "exit": "no step comes after on exit",
		"calls": "function open has no step", "needs-calls": "function open has no step", "calls-unread": "tag is never used",
		"calls-half": "half can end without a return",
	} {
		for _, args := range [][]string{{task}, {task, "--dry-run"}, {task, "--help"}} {
			output, order := s.perform(2, nil, args...)
			expectText(t, output, "error: "+want)
			if len(order) > 0 || strings.Contains(output, "outside the tasks") {
				t.Errorf("%v ran %q\n%s", args, order, output)
			}
		}
	}
	output, _ = s.perform(2, nil, "--check")
	expectText(t, output, "File      11 problems")
	if got := strings.Count(output, "error: "); got != 11 {
		t.Errorf("--check shows %d errors, want 11\n%s", got, output)
	}
}

func TestTheValueOfAFunctionWithoutAReturnNeverRuns(t *testing.T) {
	for _, body := range []string{
		"  param base: text\n", "  env BASE: text = \"\"\n", "  param base: text\n  env BASE: text = \"\"\n", "",
		"  param base: text\n  if base is \"\" {\n  }\n", "  param base: text\n  return\n", "  param base: text\n  fine = base\n",
		"  param base: text\n  if base is \"\" {\n    return \"a\"\n  }\n", "  param base: text\n  run act ${base} {\n    on error {\n    }\n  }\n",
	} {
		argument := " base=x"
		if !strings.Contains(body, "param") {
			argument = ""
		}
		for _, steps := range []string{
			"  dir = run place" + argument + "\n  run act \"${dir}/cache\"\n",
			"  env DIR = run place" + argument + "\n  run act cache\n",
			"  dir: text = run place" + argument + "\n  run act \"${dir}/cache\"\n",
		} {
			_, order := newStage(t, "task a {\n"+steps+"}\nfunction place {\n"+body+"}\n").perform(2, nil, "a")
			if len(order) > 0 {
				t.Errorf("%q ran with\n%s%s", order, steps, body)
			}
		}
	}
}

func TestAnErrorThatMakesTheFileUncertainStopsEachCall(t *testing.T) {
	for name, other := range map[string]string{
		"a wrong word":                       "task b {\n  npm test\n}\n",
		"a wrong word below an empty block":  "task b {\n  if @system is macos {\n  }\n  npm test\n}\n",
		"a } that is missing":                "task b {\n  run act b\n",
		"a name that is taken":               "task a {\n}\n",
		"a cycle":                            "task b {\n  needs b\n}\n",
		"a value that does not exist":        "task b {\n  run act ${nothing}\n}\n",
		"a wrong name that nothing uses":     "task b {\n  webPort = \"1\"\n}\n",
		"a word of a later version":          "task b {\n  download \"https://a.com\" to \"b\"\n}\n",
		"a mistake of a task that is not it": "task b {\n  run act {\n    timeout 5\n  }\n}\n",
	} {
		_, order := newStage(t, "task a {\n  run act a\n}\n\n"+other).perform(2, nil, "a")
		if len(order) > 0 {
			t.Errorf("%s: %q ran", name, order)
		}
	}
}

func TestAnUnfinishedTaskHidesNoOtherProblemOfTheFile(t *testing.T) {
	output, _ := newStage(t, "task a {\n  if @system is macos {\n  }\n  tag = \"\"\n  run act ${nothing}\n}\ntask b {\n}\n").perform(2, nil, "--check")
	for _, want := range []string{"File      4 problems", "if has no step", "tag is never used", "nothing does not exist", "task b has no step"} {
		expectText(t, output, want)
	}
}
