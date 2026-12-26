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
	{"in an on error that does not run", "task a {\n  VALUE\n  run act one {\n    on error {\n      STEPS\n    }\n  }\n}", false},
	{"in the block of a program that fails", "task a {\n  VALUE\n  run act broken {\n    on error {\n      print v\n    }\n    STEPS\n  }\n}", false},
	{"in a for with items", "task a {\n  VALUE\n  for x in [\"one\", \"two\"] {\n    env X = x\n    STEPS\n  }\n}", true},
	{"in a for with items that only the run knows", "task a {\n  VALUE\n  for x in folder \".\" glob \"value\" {\n    env X = x\n    STEPS\n  }\n}", true},
	{"in a for without items", "task a {\n  VALUE\n  print v\n  for x in folder \".\" glob \"*.none\" {\n    env X = x\n    STEPS\n  }\n}", false},
	{"in a for over an empty list", "xs: list of text = []\n\ntask a {\n  VALUE\n  print v\n  for x in xs {\n    env X = x\n    STEPS\n  }\n}", false},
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

func TestDaleDemandsBeforeTheStartOnlyWhatRunsForSure(t *testing.T) {
	for name, spot := range map[string]struct {
		steps string
		early bool
	}{
		"in the task":                          {"STEP", true},
		"in a for with items":                  {"for x in [\"one\"] {\nenv X = x\nSTEP\n}", true},
		"in an on exit":                        {"on exit {\nSTEP\n}\nprint \"ends\"", true},
		"after a for that cannot end the task": {"for x in folder \".\" glob \"*\" {\nprint x\n}\nSTEP", true},
		"after an on error that goes on":       {"run f {\non error {\nprint \"went on\"\n}\n}\nSTEP", true},

		"in a for that can have no items":     {"for x in folder \".\" glob \"value\" {\nenv X = x\nSTEP\n}", false},
		"in a function that such a for calls": {"for x in folder \".\" glob \"value\" {\nenv X = x\nrun g\n}", false},
		"in an on error":                      {"run f fails=yes {\non error {\nSTEP\n}\n}", false},
		"below an on error":                   {"run f {\non error {\nprint \"went on\"\n}\nSTEP\n}", false},
		"after a for that can end the task":   {"for x in folder \".\" glob \"*.none\" {\nfail \"${x}\"\n}\nSTEP", false},
		"after an on error that can end it":   {"run f {\non error {\nfail \"ends\"\n}\n}\nSTEP", false},
	} {
		for _, refused := range []struct{ step, want string }{
			{"run act {\nstdin file v\n}", "gone does not exist"},
			{"run choose kind=${v}", `"gone" is not a value of param kind`},
		} {
			t.Run(name+"/"+refused.want, func(t *testing.T) {
				t.Parallel()
				file := "v = \"gone\"\n\ntask a {\nprint \"began\"\n" + strings.ReplaceAll(spot.steps, "STEP", refused.step) + "\n}\n" +
					"function f {\nparam fails: yes or no = no\nif fails {\nfail \"stops\"\n}\n}\n" +
					"function g {\n" + refused.step + "\n}\n" + choose
				s := newStage(t, file)
				if err := os.WriteFile(filepath.Join(s.folder, "value"), nil, 0o600); err != nil {
					t.Fatal(err)
				}
				output, _ := s.perform(2, nil, "a")
				expectText(t, output, refused.want)
				if early := !strings.Contains(output, "began"); early != spot.early {
					t.Errorf("dale demands it before the start: %v\n%s", early, output)
				}
			})
		}
	}
}

func TestTheCheckOfTheFileRefusesAWrongValueAlsoInAStepThatMayNotRun(t *testing.T) {
	for name, steps := range map[string]string{
		"in a for":          "for x in folder \".\" glob \"*.none\" {\nenv X = x\nSTEP\n}",
		"in an on error":    "run act {\non error {\nSTEP\n}\n}",
		"below an on error": "run act {\non error {\nprint \"went on\"\n}\nSTEP\n}",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			file := "task a {\nv = \"gone\"\n" + strings.ReplaceAll(steps, "STEP", "run choose kind=${v}") + "\n}\n" + choose
			output, _ := newStage(t, file).perform(2, nil, "--check")
			expectText(t, output, `"gone" is not a value of param kind`)
		})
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
