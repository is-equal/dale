package main

import (
	"strings"
	"testing"
)

func TestAnErrorOfTheFileOrOfTheCallSaysWhatToDo(t *testing.T) {
	for name, one := range map[string]struct{ file, call, want string }{
		"env after a step": {"task a {\n  run act\n  env X: text\n  run act ${X}\n}\n", "a", "error: env comes after a step\n"},
		"confirm in a function": {"task a {\n  run ship\n}\nfunction ship {\n  confirm \"Go?\"\n}\n", "a",
			"  Cause: a question goes in the steps of a task\n  Next: put confirm in the task, before run ship\n"},
		"source":          {"task a {\n  source .env\n}\n", "a", "  Cause: source changes a shell, and dale has none. env NAME = value changes a variable for the programs of the task"},
		"-h":              {"task a {\n  run act\n}\n", "-h", "error: dale has no option -h\n  did you mean: --help"},
		"-v":              {"task a {\n  run act\n}\n", "-v", "error: dale has no option -v\n  did you mean: --version"},
		"-V":              {"task a {\n  run act\n}\n", "-V", "error: dale has no option -V\n  did you mean: --version"},
		"-h after a task": {"task a {\n  run act\n}\n", "a -h", "error: a has no argument -h\n  did you mean: --help"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t, one.file)
			expectText(t, s.expect(s.start(strings.Fields(one.call)...), 2), one.want)
		})
	}
}

func TestTheOnErrorOfACheckHasTheOutputOfTheLastTry(t *testing.T) {
	s := newStage(t, `
task start {
  check act ready {
    interval 1m
    timeout 2s
    on error {
      fail "It said: ${@output}"
    }
  }
}
`)
	c := s.start("start")
	s.next().end(1, "not yet\n")
	expectText(t, s.expect(c, 1), "It said: not yet")
}

func TestTheOnErrorOfACheckRunsAlsoIfItsFirstTryNeverEnded(t *testing.T) {
	s := newStage(t, "task a {\n  check act {\n    timeout 2s\n    on error {\n      fail \"It said: [${@output}]\"\n    }\n  }\n}\n")
	c := s.start("a")
	s.next()
	expectText(t, s.expect(c, 1), "error: It said: []\n")
}
