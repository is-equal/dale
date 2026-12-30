package main

import (
	"strings"
	"testing"
)

func TestAQuestionIsSureIfTheOnErrorAroundItAlwaysFails(t *testing.T) {
	const deploy = "function deploy {\nrun act plan\nconfirm \"Go?\"\nrun act apply\n}\n"
	for block, isSure := range map[string]bool{
		"fail \"no\"":               true,
		"run act undo\nfail \"no\"": true,
		"print \"on\"":              false,
		"return":                    false, // the task ends as done, without the question
	} {
		s := newStage(t, "task t {\nrun act build\nrun deploy {\non error {\n"+block+"\n}\n}\n}\n"+deploy)
		plan, _ := s.perform(0, nil, "t", "--dry-run")
		if strings.Contains(plan, " asks \"Go?\"") != isSure {
			t.Errorf("with %q the question is sure: want %v\n%s", block, isSure, plan)
		}
	}
	s := newStage(t, "task t {\nrun act build\nrun deploy {\non error {\nfail \"no\"\n}\n}\n}\n"+deploy)
	_, order := s.perform(2, nil, "t")
	expectOrder(t, order)
}

func TestThePlanPutsTheBlockOfACallApartFromTheStepsOfTheFunction(t *testing.T) {
	s := newStage(t, "task a {\nin \"web\" run f {\nrun act after\n}\n}\nfunction f {\nrun act inside\n}\n")
	s.expectPlan(`
  1  a
       function f   in "web"
         act inside
         then
           act after
`, "a")
}

func TestAnErrorSaysWhatIsWrong(t *testing.T) {
	for name, one := range map[string]struct {
		file, call, want string
	}{
		"a wrong value that a line gives": {
			"task a {\nenv MODE = \"zz\"\nrun f\n}\nfunction f {\nenv MODE: x or y\nrun act ${MODE}\n}\n", "a",
			"tasks.dale:3:5  error: \"zz\" is not a value of the environment variable MODE\n",
		},
		"a wrong value for a variable in an if of a function": {
			"task a {\nenv MODE = \"zz\"\nrun f deep=yes\n}\nfunction f {\nparam deep: yes or no\nif deep {\nenv MODE: x or y\nrun act ${MODE}\n}\n}\n", "a",
			"tasks.dale:8:1  error: \"zz\" is not a value of the environment variable MODE\n",
		},
		"a function without a value": {
			"task a {\nx = run f\nprint x\n}\nfunction f {\nfail \"no\"\n}\n", "a",
			"error: f gives no value\n",
		},
		"a variable that no line reads":           {"task a {\nprint CI\n}\n", "a", "Cause: dale reads a variable only after a line such as env CI: text\n"},
		"a variable that no line reads in a word": {"task a {\nrun act ${CI}\n}\n", "a", "Cause: dale reads a variable only after a line such as env CI: text\n"},
		"a word of the shell":                     {"task a {\nrun export A=b\n}\n", "a", "Cause: export is a word of the shell and no program. env NAME = \"…\" gives a variable to the programs below it\n"},
		"an option of dale with a value":          {"task a {\nrun act\n}\n", "a --help=x", "error: --help takes no value\n"},
	} {
		output, order := newStage(t, one.file).perform(2, nil, strings.Fields(one.call)...)
		expectOrder(t, order)
		if !strings.Contains(output, one.want) {
			t.Errorf("%s:\n%s", name, output)
		}
	}
}

func TestEachOnExitThatFailsSaysItsError(t *testing.T) {
	const two = "on exit {\nfail \"the database runs\"\n}\non exit {\nfail \"the server runs\"\n}\n"
	for name, file := range map[string]string{
		"after good steps": "task a {\n" + two + "print \"work\"\n}\n",
		"after a failure":  "task a {\n" + two + "fail \"first\"\n}\n",
		"in a function":    "task a {\nrun f\n}\nfunction f {\n" + two + "print \"work\"\n}\n",
		"in parallel":      "task a {\nneeds parallel {\nb\nc\n}\n}\ntask b {\n" + two + "print \"work\"\n}\ntask c {\nprint \"c\"\n}\n",
	} {
		output, _ := newStage(t, file).perform(1, nil, "a")
		for _, text := range []string{"error: the database runs\n", "error: the server runs\n"} {
			if strings.Count(output, text) != 1 {
				t.Errorf("%s: want %q once:\n%s", name, text, output)
			}
		}
	}
}

func TestTheItemOfAnOuterForHasItsLineBeforeTheInnerOnes(t *testing.T) {
	const inner = "for e in [\"1\", \"2\"] {\nprint \"${d}${e}\"\n}\n"
	for name, one := range map[string]struct{ steps, want string }{
		"only the inner one prints": {inner, "> x  1 of 2\n> 1  1 of 2\nx1\n> 2  2 of 2\nx2\n> y  2 of 2\n> 1  1 of 2\ny1\n> 2  2 of 2\ny2\n"},
		"a step above it":           {"print d\n" + inner, "> x  1 of 2\nx\n> 1  1 of 2\nx1\n> 2  2 of 2\nx2\n> y  2 of 2\ny\n> 1  1 of 2\ny1\n> 2  2 of 2\ny2\n"},
		"in a function":             {"run f d=${d}\n", "> x  1 of 2\n> 1  1 of 2\nx1\n> 2  2 of 2\nx2\n> y  2 of 2\n> 1  1 of 2\ny1\n> 2  2 of 2\ny2\n"},
	} {
		s := newStage(t, "task a {\nfor d in [\"x\", \"y\"] {\n"+one.steps+"}\n}\nfunction f {\nparam d: text\n"+inner+"}\n")
		s.joined = true
		output, _ := s.perform(0, nil, "a")
		if got := strings.ReplaceAll(output, "▸", ">"); !strings.HasPrefix(got, one.want) {
			t.Errorf("%s:\n%s\nwant\n%s", name, got, one.want)
		}
	}
}

func TestTheCheckWarnsAboutAnInWhoseFolderIsNotThere(t *testing.T) {
	for name, one := range map[string]struct {
		file string
		says bool
	}{
		"the first step":         {"task a {\nin \"wbe\" {\nrun act\n}\n}\n", true},
		"in one line":            {"task a {\nin \"wbe\" run act\n}\n", true},
		"with a function":        {"task a {\nin \"wbe\" run f\n}\nfunction f {\nrun act\n}\n", true},
		"below a program":        {"task a {\nrun act make\nin \"wbe\" run act\n}\n", false},
		"below a needed task":    {"task a {\nneeds b\nin \"wbe\" run act\n}\ntask b {\nrun act\n}\n", false},
		"if the task asks":       {"task a {\nif folder \"wbe\" exists {\nin \"wbe\" run act\n}\n}\n", false},
		"a value of the call":    {"task a {\nparam d: text\nin \"${d}\" run act\n}\n", false},
		"a folder that is there": {"task a {\nin \".\" run act\n}\n", false},
	} {
		output, _ := newStage(t, one.file).perform(0, nil, "--check")
		if strings.Contains(output, "warning: the folder wbe does not exist") != one.says || !one.says && strings.Contains(output, "warning") {
			t.Errorf("%s: want a warning: %v\n%s", name, one.says, output)
		}
	}
	output, _ := newStage(t, "task a {\nin \"wbe\" run ./tool\n}\n").perform(2, nil, "--check")
	if strings.Count(output, "wbe") != 1 {
		t.Errorf("the folder has one message:\n%s", output)
	}
}

func TestAQuietProgramOfAFunctionThatGivesASecretShowsNoOutput(t *testing.T) {
	for name, step := range map[string]string{"quiet": "quiet run act tell", "a check": "check act tell {\ninterval 1m\ntimeout 1s\n}"} {
		s := newStage(t, "task a {\nt = run login\nrun act ${t}\n}\nfunction login {\n"+step+"\nmade: secret = run act mint\nreturn made\n}\n")
		c := s.start("a")
		s.next().end(4, "about "+token[:3]+"\nnot for the log\n")
		<-c.ended
		if text := c.out.String() + c.errs.String(); strings.Contains(text, "not for the log") {
			t.Errorf("%s:\n%s", name, text)
		}
	}
}

func TestAnErrorOfTheCallHidesEachSecretOfTheFile(t *testing.T) {
	s := newStage(t, "env TOP: secret\ntask b {\nparam m: dev or prod = dev\nrun act ${m}\n}\ntask c {\nrun act ${TOP}\n}\n", "TOP="+token)
	for _, args := range [][]string{{"b", "--m=" + token}, {"b", token}, {"b", "--" + token + "=1"}} {
		s.perform(2, nil, args...) // perform fails if the token is in the output
	}
}

func TestAnEmptyNameOfAProgramSaysSo(t *testing.T) {
	output, _ := newStage(t, "task a {\nparam p: text\nrun ${p}\n}\n").perform(2, nil, "a", "--p=")
	expectText(t, output, "error: the name of the program is empty\n")
}
