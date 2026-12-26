package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// refusal is a step that cannot work with the value v. The plan refuses it if the file writes the value, and only the
// run can refuse it if the task reads the value from another file.
type refusal struct {
	name, value, steps, want string
	// anywhere tells that the plan refuses it also in a step that may not run. Section 3.3 of docs/language.md says so of
	// a program, and a shell with a command inside is wrong in the file itself.
	anywhere bool
}

var refusals = []refusal{
	{"a missing file for stdin", "gone", "run act {\n    stdin file v\n  }", "gone does not exist", false},
	{"a folder for stdin", ".", "run act {\n    stdin file v\n  }", "is a folder", false},
	{"a missing program", "gone", "run ./${v}", "./gone is not installed", true},
	{"a missing folder", "gone", "in v run act", "the folder gone does not exist", false},
	{"a wrong value for a function", "gone", "run choose kind=${v}", `"gone" is not a value of param kind`, false},
	{"a wrong value for a type", "gone", "answer: yes or no = v\n  if answer {\n    run act\n  }", `answer is "gone"`, false},
	{"a pattern that finds nothing", "gone", "found = text v extract /z+/\n  print found", "nothing to extract from v", false},
	{"an empty text to find", "", "full = \"abc\"\n  if text full contains v {\n    run act\n  }", "the text to find is empty", false},
	{"a shell with a command inside", "sh", "run ${v} -c \"a | b\"", "run does not start a shell", true},
}

// spots are the places of the step in a file. In some of them it does not run, and then the plan must not refuse it.
var spots = []struct {
	name, file string
	runs       bool
}{
	{"first", "task a {\n  VALUE\n  STEPS\n}", true},
	{"after a print", "task a {\n  VALUE\n  print \"began\"\n  STEPS\n}", true},
	{"after a program", "task a {\n  VALUE\n  run act one\n  STEPS\n}", true},
	{"in an if that runs", "task a {\n  VALUE\n  if not file \"none\" exists {\n    STEPS\n  }\n}", true},
	{"in an if that does not run", "task a {\n  VALUE\n  print v\n  if file \"none\" exists {\n    STEPS\n  }\n}", false},
	{"in the side that the plan knows", "task a {\n  param go: yes or no = yes\n  VALUE\n  if go {\n    STEPS\n  }\n}", true},
	{"in the other side", "task a {\n  param go: yes or no = yes\n  VALUE\n  if go {\n    print v\n  } else {\n    STEPS\n  }\n}", false},
	{"in a function", "task a {\n  VALUE\n  run f v=${v}\n}\nfunction f {\n  param v: text\n  STEPS\n}", true},
	{"after a return", "task a {\n  VALUE\n  run f v=${v}\n}\nfunction f {\n  param v: text\n  if not file \"none\" exists {\n    return\n  }\n  STEPS\n}", false},
	{"after a function that fails", "task a {\n  VALUE\n  run f\n  STEPS\n}\nfunction f {\n  if not file \"none\" exists {\n    fail \"stops\"\n  }\n}", false},
	{"in an on error that runs", "task a {\n  VALUE\n  run act broken {\n    on error {\n      STEPS\n    }\n  }\n}", true},
	{"in an on exit", "task a {\n  VALUE\n  on exit {\n    STEPS\n  }\n  run act one\n}", true},
	{"in a task that another one needs", "task a {\n  needs b\n  run act one\n}\ntask b {\n  VALUE\n  STEPS\n}", true},
}

const choose = "\nfunction choose {\n  param kind: dev or prod\n  run act ${kind}\n}\n"

func TestThePlanRefusesOnlyWhatTheRunWouldRefuseWithTheSameError(t *testing.T) {
	for _, r := range refusals {
		for _, spot := range spots {
			t.Run(r.name+"/"+spot.name, func(t *testing.T) {
				t.Parallel()
				run := func(line string) (title, output string) {
					file := strings.NewReplacer("VALUE", line, "STEPS", r.steps).Replace(spot.file) + "\n" + choose
					s := newStage(t, file)
					if err := os.WriteFile(filepath.Join(s.folder, "value"), []byte(r.value), 0o600); err != nil {
						t.Fatal(err)
					}
					c := s.start("a")
					s.endEach(c, map[string]int{"broken": 1})
					output = c.out.String() + c.errs.String()
					return errorTitle.FindString(output), output
				}
				planned, planOutput := run(`v = "` + r.value + `"`)
				ran, runOutput := run(`v = file "value" read`)
				if r.anywhere && !spot.runs && strings.Contains(planned, r.want) {
					return
				}
				if planned != ran {
					t.Errorf("with a value of the file dale says\n%s\nand with one that only the run knows\n%s", planOutput, runOutput)
				}
				if strings.Contains(ran, r.want) != spot.runs {
					t.Errorf("the step runs: %v, and dale says\n%s", spot.runs, runOutput)
				}
			})
		}
	}
}

// errorTitle leaves out the place of an error and its lines, because the plan and the run can show other ones.
var errorTitle = regexp.MustCompile(`error: .*`)

// endEach ends each program at once, with the code for its words or with 0, until dale ends.
func (s *stage) endEach(c *startedDale, codes map[string]int) {
	for {
		select {
		case r := <-s.began:
			r.end(codes[r.words], "")
		case <-c.ended:
			return
		}
	}
}
