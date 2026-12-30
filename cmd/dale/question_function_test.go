package main

import (
	"strings"
	"testing"
)

const shipThree = `task ship {
  param to: us or eu
  run apply place=${to}
  for place in ["one", "two"] {
    run apply place=${place}
  }
}

function apply {
  param place: text
  confirm "Apply to ${place}?"
  run act ${place}
}
`

func TestEachCallOfAFunctionAsksItsOwnQuestion(t *testing.T) {
	s := newStage(t, shipThree)
	output, order := s.perform(0, nil, "ship", "--to=eu", "--confirm")
	expectOrder(t, order, "eu", "one", "two")
	for _, place := range []string{"eu", "one", "two"} {
		expectText(t, output, `confirmed by --confirm: ship, "Apply to `+place+`?"`)
	}

	// The one of the for has a line of its own, because each item asks.
	s.expectPlan(`
  1  ship to=eu   asks "Apply to eu?"
       function apply place=eu
         act eu
       for place in ["one", "two"]
         function apply place=${place}
           asks "Apply to ${place}?"
           act ${place}
`, "ship", "--to=eu")

	output, order = s.perform(2, nil, "ship", "--to=eu")
	expectOrder(t, order)
	expectText(t, output, "error: ship needs a person to confirm it")
	expectText(t, output, "Question of ship: Apply to eu?\n")
}

// Without a person, a question that may not come does not stop the call before its first line.
func TestAFunctionWithAnOnErrorAsksOnlyIfItGetsToItsQuestion(t *testing.T) {
	s := newStage(t, `task a {
  run act one
  run f {
    on error {
      run act handled
    }
  }
}

function f {
  run act fails
  confirm "Go?"
  run act below
}
`)
	_, order := s.perform(0, []string{"fails"}, "a")
	expectOrder(t, order, "one", "fails", "handled")

	output, order := s.perform(2, nil, "a")
	expectOrder(t, order, "one", "fails")
	expectText(t, output, ":12:3  error: a needs a person to confirm it")
	expectText(t, output, "other steps already ran\n         called from a, at tasks.dale:3:3\n")

	plan, _ := s.perform(0, nil, "a", "--dry-run")
	expectText(t, plan, `may ask "Go?"`)
}

func TestAQuestionOfAFunctionIsSureOnlyIfEachCallAroundItIs(t *testing.T) {
	for name, one := range map[string]struct {
		steps  string
		isSure bool
	}{
		"called":                           {"run act one\nrun f", true},
		"through another function":         {"run act one\nrun g", true},
		"for a value":                      {"run act one\nx = run h\nprint x", true},
		"in an in":                         {"run act one\nin \".\" {\nrun f\n}", true},
		"in a for with items":              {"run act one\nfor x in [\"a\"] {\nprint x\nrun f\n}", true},
		"in the block of a command":        {"run act one {\nrun f\n}", true},
		"with an on error, at the start":   {"run f {\non error {\nrun act handled\n}\n}", true},
		"below a return of the function":   {"run act one\nrun early", false},
		"below a call that can return":     {"run act one\nrun maybe\nrun f", true},
		"with an on error":                 {"run act one\nrun late {\non error {\nrun act handled\n}\n}", false},
		"with an on error one call up":     {"run act one\nrun g {\non error {\nrun act handled\n}\n}", false},
		"for a value with an on error":     {"run act one\nx = run h {\non error {\nx = \"no\"\n}\n}\nprint x", false},
		"in an if that only the run knows": {"run act one\nif not file \"none\" exists {\nrun f\n}", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStage(t, "task a {\n"+one.steps+"\n}\nfunction f {\nconfirm \"Go?\"\nrun act below\n}\nfunction g {\nrun late\n}\nfunction late {\nrun act above\nconfirm \"Go?\"\n}\n"+
				"function h {\nrun late\nreturn \"x\"\n}\nfunction maybe {\nif file \"none\" exists {\nreturn\n}\nrun act maybe\n}\nfunction early {\nrun maybe\nif file \"none\" exists {\nreturn\n}\nconfirm \"Go?\"\n}\n")
			output, order := s.perform(2, nil, "a")
			if isSure := len(order) == 0; isSure != one.isSure {
				t.Errorf("without a person, %q ran\n%s", order, output)
			}
			expectText(t, output, "a needs a person to confirm it")
			plan, _ := s.perform(0, nil, "a", "--dry-run")
			if isSure := strings.Contains(plan, " asks \"Go?\""); isSure != one.isSure || !strings.Contains(plan, "ask") {
				t.Errorf("the question is sure: %v, and the plan is\n%s", one.isSure, plan)
			}
		})
	}
}
