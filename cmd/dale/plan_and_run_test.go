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
	// anywhere tells that the plan refuses it also in a step that may not run, because it is wrong in the file itself.
	anywhere bool
}

// isMissingProgram is the only refusal that also comes before the start after a step that can end the task, because to
// stop in the middle of a deploy costs more than to ask for a program that the task normally uses. A program with a
// path is a file of the project, and follows the rule of the files.
const isMissingProgram = "a missing program"

var refusals = []refusal{
	{"a missing file for stdin", "gone", "run act {\n    stdin file v\n  }", "gone does not exist", false},
	{"a folder for stdin", ".", "run act {\n    stdin file v\n  }", "is a folder", false},
	{isMissingProgram, "gone", "run ${v}", "gone is not installed", false},
	{"a missing program with a path", "gone", "run ./${v}", "./gone does not exist", false},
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
	{"after a step that can end: a return", "task a {\n  VALUE\n  run f v=${v}\n}\nfunction f {\n  param v: text\n  if not file \"none\" exists {\n    return\n  }\n  STEPS\n}", false},
	{"after a step that can end: a function that fails", "task a {\n  VALUE\n  run f\n  STEPS\n}\nfunction f {\n  if not file \"none\" exists {\n    fail \"stops\"\n  }\n}", false},
	{"in an on error that runs", "task a {\n  VALUE\n  run act broken {\n    on error {\n      STEPS\n    }\n  }\n}", true},
	{"in an on error that does not run", "task a {\n  VALUE\n  run act one {\n    on error {\n      STEPS\n    }\n  }\n}", false},
	{"in the block of a program that fails", "task a {\n  VALUE\n  run act broken {\n    on error {\n      print v\n    }\n    STEPS\n  }\n}", false},
	{"in a for with items", "task a {\n  VALUE\n  for x in [\"one\", \"two\"] {\n    env X = x\n    STEPS\n  }\n}", true},
	{"in a for with items that only the run knows", "task a {\n  VALUE\n  for x in folder \".\" glob \"value\" {\n    env X = x\n    STEPS\n  }\n}", true},
	{"in a for without items", "task a {\n  VALUE\n  print v\n  for x in folder \".\" glob \"*.none\" {\n    env X = x\n    STEPS\n  }\n}", false},
	{"in a for over an empty list", "xs: list of text = []\n\ntask a {\n  VALUE\n  print v\n  for x in xs {\n    env X = x\n    STEPS\n  }\n}", false},
	{"in an on exit", "task a {\n  VALUE\n  on exit {\n    STEPS\n  }\n  run act one\n}", true},
	{"in an on exit before a program", "task a {\n  VALUE\n  on exit {\n    run act one\n    STEPS\n  }\n  print \"began\"\n}", true},
	{"below a question", "task a {\n  VALUE\n  print \"began\"\n  confirm \"Go?\"\n  STEPS\n}", true},
	{"in an in, below a question", "task a {\n  VALUE\n  in \".\" {\n    confirm \"Go?\"\n    STEPS\n  }\n}", true},
	{"below a needs that has a line above it", "task a {\n  VALUE\n  print v\n  needs b\n  STEPS\n}\ntask b {\n  run act one\n}", true},
	{"after a step that can end: a return of the task", "task a {\n  VALUE\n  if not file \"none\" exists {\n    return\n  }\n  STEPS\n}", false},
	{"in a task that another one needs, below a line", "task a {\n  print \"began\"\n  needs b\n  run act one\n}\ntask b {\n  VALUE\n  STEPS\n}", true},
	{"after a step that can end: a return above a needs", "task a {\n  if not file \"none\" exists {\n    return\n  }\n  needs b\n}\ntask b {\n  VALUE\n  STEPS\n}", false},
	{"after a step that can end: a fail above a needs", "task a {\n  if not file \"none\" exists {\n    fail \"stops\"\n  }\n  needs b\n}\ntask b {\n  VALUE\n  STEPS\n}", false},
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
					c := s.start("a", "--confirm")
					s.endEach(c, map[string]int{"broken": 1})
					output = c.out.String() + c.errs.String()
					return errorTitle.FindString(output), output
				}
				isDemanded := r.name == isMissingProgram && strings.HasPrefix(spot.name, "after a step that can end: ")
				planned, planOutput := run(`v = "` + r.value + `"`)
				ran, runOutput := run(`v = file "value" read`)
				if (r.anywhere || isDemanded) && !spot.runs && strings.Contains(planned, r.want) {
					return
				}
				if isDemanded {
					t.Fatalf("dale does not ask for the program before the start:\n%s", planOutput)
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
		steps  string
		early  bool
		canEnd bool // an earlier step can end the task, so only a program by its name comes before the start
	}{
		"in the task":                          {"STEP", true, false},
		"in a for with items":                  {"for x in [\"one\"] {\nenv X = x\nSTEP\n}", true, false},
		"in an on exit":                        {"on exit {\nSTEP\n}\nprint \"ends\"", true, false},
		"after a for that cannot end the task": {"for x in folder \".\" glob \"*\" {\nprint x\n}\nSTEP", true, false},
		"after an on error that goes on":       {"run f {\non error {\nprint \"went on\"\n}\n}\nSTEP", true, false},

		"in a for that can have no items":       {"for x in folder \".\" glob \"value\" {\nenv X = x\nSTEP\n}", false, false},
		"in a function that such a for calls":   {"for x in folder \".\" glob \"value\" {\nenv X = x\nrun g\n}", false, false},
		"in an on error":                        {"run f fails=yes {\non error {\nSTEP\n}\n}", false, false},
		"below an on error":                     {"run f {\non error {\nprint \"went on\"\n}\nSTEP\n}", false, false},
		"after a for that can end the task":     {"for x in folder \".\" glob \"*.none\" {\nfail \"${x}\"\n}\nSTEP", false, true},
		"after an on error that can end it":     {"run f {\non error {\nfail \"ends\"\n}\n}\nSTEP", false, true},
		"in an if after a step that can end it": {"run f\nif file \"value\" exists {\nSTEP\n}", false, false},
	} {
		for _, refused := range []struct {
			step, want string
			late       int // the exit code of the error at its line
			isName     bool
		}{
			{"run act {\nstdin file v\n}", "gone does not exist", 2, false},
			{"run choose kind=${v}", `"gone" is not a value of param kind`, 2, false},
			{"run ./${v}", "./gone does not exist", 127, false},
			{"run ${v}", "gone is not installed", 127, true},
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
				code, wantEarly := refused.late, spot.early || spot.canEnd && refused.isName
				if wantEarly {
					code = 2
				}
				output, _ := s.perform(code, nil, "a")
				expectText(t, output, refused.want)
				if early := !strings.Contains(output, "began"); early != wantEarly {
					t.Errorf("dale demands it before the start: %v\n%s", early, output)
				}
			})
		}
	}
}

func TestDaleDoesNotDemandBeforeTheStartWhatAStepOfTheCallCanMake(t *testing.T) {
	for name, one := range map[string]struct {
		file  string
		early bool
	}{
		"a file, before an on exit":                {"task a {\n  on exit {\n    run act {\n      stdin file \"made\"\n    }\n  }\n  run act make\n}\n", false},
		"a program, before an on exit":             {"task a {\n  on exit {\n    run ./made\n  }\n  run act make\n}\n", false},
		"a program, in an earlier step":            {"task a {\n  run act make\n  run ./made\n}\n", false},
		"a program, in a needed task":              {"task a {\n  needs b\n  run ./made\n}\ntask b {\n  run act make\n}\n", false},
		"a program, above a needs":                 {"task a {\n  x = run act make\n  needs b\n  print x\n}\ntask b {\n  run ./made\n}\n", false},
		"a file, in a needed task before":          {"task a {\n  needs b\n  needs c\n}\ntask b {\n  run act make\n}\ntask c {\n  run act {\n    stdin file \"made\"\n  }\n}\n", false},
		"a program of the PATH":                    {"task a {\n  run act make\n  run made\n}\n", true},
		"a program of the PATH in an on exit":      {"task a {\n  on exit {\n    run made\n  }\n  run act make\n}\n", true},
		"a program, and only a print came before":  {"task a {\n  print \"began\"\n  run ./made\n}\n", true},
		"a file that only an on exit can make":     {"task a {\n  on exit {\n    run act make\n  }\n  run act {\n    stdin file \"made\"\n  }\n}\n", true},
		"a file that a higher on exit makes later": {"task a {\n  on exit {\n    run act make\n  }\n  on exit {\n    run act {\n      stdin file \"made\"\n    }\n  }\n  print \"began\"\n}\n", true},
		"a file that a lower on exit makes before": {"task a {\n  on exit {\n    run act {\n      stdin file \"made\"\n    }\n  }\n  on exit {\n    run act make\n  }\n  print \"began\"\n}\n", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStage(t, one.file)
			c := s.start("a")
			began := false
			for running := true; running; {
				select {
				case r := <-s.began:
					began = true
					r.end(0, "")
				case <-c.ended:
					running = false
				}
			}
			if began == one.early {
				t.Errorf("a program began: %v, and dale says\n%s", began, c.out.String()+c.errs.String())
			}
			if output := c.out.String() + c.errs.String(); !strings.Contains(output, "made does not exist") && !strings.Contains(output, "made is not installed") {
				t.Errorf("dale does not say what is missing:\n%s", output)
			}
		})
	}
}

func TestTheCheckOfTheFileOnlyWarnsAboutAProgramThatTheStartDoesNotDemand(t *testing.T) {
	for name, one := range map[string]struct {
		steps, want string
		code        int
	}{
		"in the task":               {"run gone", "error: gone is not installed", 2},
		"in an on exit":             {"on exit {\nrun gone\n}\nrun act", "error: gone is not installed", 2},
		"in a for":                  {"for x in folder \".\" glob \"*.none\" {\nenv X = x\nrun gone\n}", "tasks.dale:4:5  warning: gone is not installed\n  Cause: only a uses it, in a step that may not run", 0},
		"in an on error":            {"run act {\non error {\nrun gone\n}\n}", "tasks.dale:4:5  warning: gone is not installed\n  Cause: only a uses it, in a step that may not run", 0},
		"below an on error":         {"run act {\non error {\nprint \"went on\"\n}\nrun gone\n}", "tasks.dale:6:5  warning: gone is not installed\n  Cause: only a uses it, in a step that may not run", 0},
		"an earlier step can make":  {"run act\nrun ./gone", "tasks.dale:3:5  warning: ./gone does not exist\n  Cause: only a uses it, after a program that can create it", 0},
		"with a path":               {"run ./gone", "error: ./gone does not exist", 2},
		"after a step that can end": {"if not file \"x\" exists {\nfail \"stops\"\n}\nrun gone", "error: gone is not installed", 2},
		"a path after such a step":  {"if not file \"x\" exists {\nfail \"stops\"\n}\nrun ./gone", "tasks.dale:5:5  warning: ./gone does not exist\n  Cause: only a uses it, in a step that may not run", 0},
		"a task in an on error":     {"run act {\non error {\nrun b\n}\n}", "error: b is a task, not a program", 2},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			output, _ := newStage(t, "task a {\n"+one.steps+"\n}\ntask b {\nprint \"b\"\n}\n").perform(one.code, nil, "--check")
			expectText(t, output, one.want)
		})
	}
}

func TestADryRunRefusesATaskThatAStepRunsAsAProgramWithTheErrorOfTheRun(t *testing.T) {
	for name, steps := range map[string]string{
		"in the task":             "run b",
		"in an on error":          "run act {\non error {\nrun b\n}\n}",
		"below a missing program": "run gone\nrun b",
		"in a needed task":        "needs c",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStage(t, "task a {\n"+steps+"\n}\ntask b {\nprint \"b\"\n}\ntask c {\nrun b\n}\n")
			ran, _ := s.perform(2, nil, "a")
			planned, _ := s.perform(2, nil, "a", "--dry-run")
			expectText(t, ran, "error: b is a task, not a program")
			if errorTitle.FindString(planned) != errorTitle.FindString(ran) {
				t.Errorf("the run says\n%s\nand --dry-run says\n%s", ran, planned)
			}
		})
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
