package main

import (
	"strings"
	"testing"
)

func TestAnErrorOfTheFileOrOfTheCallSaysWhatToDo(t *testing.T) {
	for name, one := range map[string]struct{ file, call, want string }{
		"env after needs":        {"task a {\n  needs b\n  env X: text\n  run act ${X}\n}\ntask b {\n  run act\n}\n", "a", "error: env goes before needs\n"},
		"env after a step":       {"task a {\n  run act\n  env X: text\n  run act ${X}\n}\n", "a", "error: env comes after a step\n"},
		"a for without its name": {"task a {\n  for i in [\"1\", \"2\"] {\n    run act\n  }\n}\n", "a", "error: i is never used\n\n    for i in [\"1\", \"2\"] {\n        ^\n  Cause: a step inside the for takes each item, as in print \"${i}\""},
		"source":                 {"task a {\n  source .env\n}\n", "a", "  Cause: source changes a shell, and dale has none. env NAME = value changes a variable for the programs of the task"},
		"-h":                     {"task a {\n  run act\n}\n", "-h", "error: dale has no option -h\n  did you mean: --help"},
		"-v":                     {"task a {\n  run act\n}\n", "-v", "error: dale has no option -v\n  did you mean: --version"},
		"-V":                     {"task a {\n  run act\n}\n", "-V", "error: dale has no option -V\n  did you mean: --version"},
		"-h after a task":        {"task a {\n  run act\n}\n", "a -h", "error: a has no argument -h\n  did you mean: --help"},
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
