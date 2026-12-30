package main

import (
	"strings"
	"testing"
)

const loginAndNotify = `
function login {
  env TOKEN: secret
  run act login ${TOKEN}
}

function notify {
  param to: dev or prod
  if to is prod {
    env TOKEN: secret
    run act notify ${TOKEN}
  }
}

function ship {
  param to: dev or prod = prod
  if to is prod {
    confirm "Go to ${to}?"
  }
  run act ship ${to}
}
`

// A variable or a question is demanded before the first step exactly if the walk of the plan reaches its line for sure.
func TestOnlyALineThatSurelyRunsDemandsSomethingBeforeTheFirstStep(t *testing.T) {
	const missing, asks = "needs the environment variable TOKEN\n", "needs a person to confirm it"
	for name, one := range map[string]struct {
		task, call string
		want       string // the error, or empty if the call works
		ran        string // the programs before the error or the end
	}{
		"the function of an if that does not run":             {"param to: dev or prod\nrun act one\nif to is prod {\nrun login\n}", "a --to=dev", "", "one"},
		"the function of an if that runs":                     {"param to: dev or prod\nrun act one\nif to is prod {\nrun login\n}", "a --to=prod", missing, ""},
		"the if has the variable too, and does not run":       {"param to: dev or prod\nrun act one\nif to is prod {\nenv TOKEN: secret\nrun login\n}", "a --to=dev", "", "one"},
		"the if has the variable too, and runs":               {"param to: dev or prod\nrun act one\nif to is prod {\nenv TOKEN: secret\nrun login\n}", "a --to=prod", missing, ""},
		"an on exit":                                          {"on exit {\nrun notify to=prod\n}\nrun act one", "a", missing, ""},
		"an on exit that needs nothing":                       {"on exit {\nrun notify to=dev\n}\nrun act one", "a", "", "one"},
		"an on exit below a return that may run":              {"run act one\nif file \"none\" exists {\nreturn\n}\non exit {\nrun notify to=prod\n}\nprint \"x\"", "a", missing, "one"},
		"an on exit below a return that runs":                 {"param to: dev or prod\nrun act one\nif to is prod {\nreturn\n}\non exit {\nrun login\n}\nprint \"x\"", "a --to=prod", "", "one"},
		"a header, in the first try of a check":               {"run act one\ncheck login {\ntimeout 1m\n}", "a", missing, ""},
		"each item of a for":                                  {"run act one\nfor to in [\"dev\", \"prod\"] {\nrun notify to=${to}\n}", "a", missing, ""},
		"no item of a for":                                    {"run act one\nfor to in [\"dev\", \"dev\"] {\nrun notify to=${to}\n}", "a", "", "one"},
		"an item of a for in a for":                           {"run act one\nfor x in [\"a\", \"b\"] {\nfor to in [\"dev\", \"prod\"] {\nprint x\nrun notify to=${to}\n}\n}", "a", missing, ""},
		"a question for one item of a for":                    {"run act one\nfor to in [\"dev\", \"prod\"] {\nrun ship to=${to}\n}", "a", asks, ""},
		"a question for no item of a for":                     {"run act one\nfor to in [\"dev\", \"dev\"] {\nrun ship to=${to}\n}", "a", "", "one|ship dev|ship dev"},
		"an item below one that ends the task":                {"run act one\nfor to in [\"dev\", \"prod\"] {\nif to is \"dev\" {\nreturn\n}\nrun login\n}", "a", "", "one"},
		"a question at the start of a function with on error": {"run act one\nrun ship {\non error {\nrun act handled\n}\n}", "a", asks, ""},
		"a question below a value, in such a function":        {"run act one\nrun late {\non error {\nrun act handled\n}\n}", "a", asks, ""},
		"the header of a function with an on error":           {"run act one\nrun login {\non error {\nrun act handled\n}\n}", "a", missing, ""},
		"a function in the block of one that cannot fail":     {"run act one\nrun quietly {\non error {\nrun act handled\n}\nrun login\n}", "a", missing, ""},
		"a task that a needs below a sure return leaves out":  {"param to: dev or prod\nx = run act one\nprint x\nif to is prod {\nreturn\n}\nneeds b", "a --to=prod", "", "one"},
		"a task that a needs reaches":                         {"param to: dev or prod\nx = run act one\nprint x\nif to is prod {\nreturn\n}\nneeds b", "a --to=dev", missing, ""},
		"a variable of the top, in a task that is left out":   {"param to: dev or prod\nx = run act one\nprint x\nif to is prod {\nreturn\n}\nneeds c", "a --to=prod", "", "one"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStage(t, "env TOP: text\n\ntask a {\n"+one.task+"\n}\n\ntask b {\nenv TOKEN: secret\nrun act b ${TOKEN}\n}\n\ntask c {\nrun act c ${TOP}\n}\n"+loginAndNotify+
				"\nfunction late {\nto = \"prod\"\nprint \"to ${to}\"\nconfirm \"Go?\"\nrun act late\n}\n\nfunction quietly {\nprint \"x\"\n}\n")
			code := 0
			if one.want != "" {
				code = 2
			}
			var ran []string
			if one.ran != "" {
				ran = strings.Split(one.ran, "|")
			}
			output, order := s.perform(code, nil, strings.Fields(one.call)...)
			expectOrder(t, order, ran...)
			expectText(t, output, one.want)

			// --dry-run says it too, and says nothing that surely does not come.
			plan, _ := s.perform(0, nil, append(strings.Fields(one.call), "--dry-run")...)
			says := map[string]string{missing: "TOKEN", asks: " asks \"Go", "": ""}[one.want]
			expectText(t, plan, says)
			if one.want == "" && (strings.Contains(plan, "ask \"") || strings.Contains(plan, "asks \"") || strings.Contains(plan, "missing")) {
				t.Errorf("nothing is needed, and the plan is\n%s", plan)
			}
		})
	}
}

func TestAVariableOfAnIfGivesItsDefaultToAFunctionInTheIf(t *testing.T) {
	s := newStage(t, "task a {\nparam fast: yes or no = yes\nif fast {\nenv MODE: text = \"quick\"\nrun f\n}\n}\nfunction f {\nenv MODE: text\nrun act ${MODE}\n}\n")
	_, order := s.perform(0, nil, "a")
	expectOrder(t, order, "quick")
	if output, _ := s.perform(0, nil, "--check"); strings.Contains(output, "MODE") {
		t.Errorf("MODE always has a value, and --check says:\n%s", output)
	}
}

func TestAnOnExitDemandsNoVariableBelowAStepThatCanFail(t *testing.T) {
	const file = "task a {\nrun f {\non error {\nrun act handled\n}\n}\n}\nfunction f {\non exit {\nABOVErun logout\n}\nrun act work\n}\nfunction logout {\nenv TOKEN: secret\nrun act out\n}\n"
	output, _ := newStage(t, strings.Replace(file, "ABOVE", "", 1)).perform(2, nil, "a")
	expectText(t, output, "a needs the environment variable TOKEN")

	s := newStage(t, strings.Replace(file, "ABOVE", "run act stop\n", 1))
	c := s.start("a")
	order := s.answer(c, map[string]func(*running){"work": gives(0, ""), "stop": gives(1, ""), "handled": gives(0, "")})
	s.expect(c, 0)
	expectOrder(t, order, "work", "stop", "handled")
}

// A step that can fail makes the question below it unsure, because the on error then lets the task go on without it.
func TestAQuestionOfAFunctionWithAnOnErrorIsSureUntilAStepThatCanFail(t *testing.T) {
	for above, isSure := range map[string]bool{
		"":                                true,
		"x = \"a\"\nprint x":              true,
		"confirm \"First?\"":              true,
		"on exit {\nrun act last\n}":      true,
		"run nothing":                     true,
		"run act one":                     false,
		"x = run act one\nprint x":        false,
		"x = file \"none\" read\nprint x": false,
		"in \"none\" {\nprint \"x\"\n}":   false,
		"in \"none\" run nothing":         false,
		"in \"none\" run act one {\non error {\nprint \"on\"\n}\n}": false,
		"run act one {\non error {\nprint \"on\"\n}\n}":             true,
		"run act one {\non error {\nrun act two\n}\n}":              false,
		"run something": false,
		"if not file \"none\" exists {\nfail \"no\"\n}": false,
	} {
		t.Run(above, func(t *testing.T) {
			t.Parallel()
			s := newStage(t, "task a {\nrun act start\nrun f {\non error {\nrun act handled\n}\n}\n}\nfunction f {\n"+above+"\nconfirm \"Go?\"\nrun act below\n}\nfunction nothing {\nprint \"x\"\n}\nfunction something {\nrun act x\n}\n")
			plan, _ := s.perform(0, nil, "a", "--dry-run")
			if sure := !strings.Contains(plan, "may ask \"Go?\""); sure != isSure {
				t.Errorf("the question is sure: %v, want %v\n%s", sure, isSure, plan)
			}
			c := s.start("a")
			order := s.answer(c, map[string]func(*running){"start": gives(0, ""), "one": gives(0, ""), "two": gives(0, ""), "x": gives(0, ""), "handled": gives(0, ""), "last": gives(0, "")})
			if isSure != (len(order) == 0) {
				t.Errorf("without a person, %q ran\n%s", order, c.out.String()+c.errs.String())
			}
		})
	}
}

func TestAProgramBelowALineThatSurelyEndsTheTaskIsNotDemanded(t *testing.T) {
	for name, steps := range map[string]string{
		"a return":              "if to is prod {\nreturn\n}\nrun missing-program",
		"a return in an in":     "in \".\" {\nif to is prod {\nreturn\n}\n}\nrun missing-program",
		"a return in a for":     "for x in [\"a\"] {\nif to is prod {\nprint x\nreturn\n}\n}\nrun missing-program",
		"in a needed task":      "if to is prod {\nreturn\n}\nneeds b",
		"for an item that ends": "for x in [\"a\", \"b\"] {\nif x is \"a\" {\nreturn\n}\nrun missing-program\n}",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			file := "task a {\nparam to: dev or prod\nx = run act one\nprint \"got ${x}\"\n" + steps + "\n}\ntask b {\nrun missing-program\n}\n"
			if name == "in a needed task" {
				file = strings.Replace(file, "a {\nparam", "a {\nparam", 1)
			}
			file = strings.ReplaceAll(file, "for x in", "for y in")
			file = strings.NewReplacer("print x\n", "print y\n", "if x is", "if y is").Replace(file)
			s := newStage(t, file)
			_, order := s.perform(0, nil, "a", "--to=prod")
			expectOrder(t, order, "one")
			if name == "for an item that ends" {
				return
			}
			output, order := s.perform(2, nil, "a", "--to=dev")
			expectOrder(t, order)
			expectText(t, output, "missing-program is not installed")
		})
	}
}
