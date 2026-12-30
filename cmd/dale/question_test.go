package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// performMaking runs dale to its end. The act make creates the file made, as a build does.
func (s *stage) performMaking(code int, args ...string) (output string, order []string) {
	s.t.Helper()
	made := filepath.Join(s.folder, "made")
	if err := os.RemoveAll(made); err != nil {
		s.t.Fatal(err)
	}
	c := s.start(args...)
	for {
		select {
		case r := <-s.began:
			order = append(order, r.words)
			if r.words == "make" {
				if err := os.WriteFile(made, nil, 0o600); err != nil {
					s.t.Fatal(err)
				}
			}
			r.end(0, "")
		case <-c.ended:
			return s.expect(c, code), order
		}
	}
}

func TestAQuestionBelowNeedsSeesWhatTheNeededTaskMade(t *testing.T) {
	for question, place := range map[string]string{"exists = file \"made\" exists\n  if exists": "6:5", "if file \"made\" exists": "5:5"} {
		s := newStage(t, `
task deploy {
  needs build
  `+question+` {
    confirm "Deploy?"
  }
  run act deploy
}

task build {
  run act make
}
`)
		output, order := s.performMaking(0, "deploy", "--confirm")
		expectOrder(t, order, "make", "deploy")
		expectText(t, output, `confirmed by --confirm: deploy, "Deploy?"`)

		output, order = s.performMaking(2, "deploy")
		expectOrder(t, order, "make")
		expectText(t, output, "deploy needs a person to confirm it")
		expectText(t, output, "tasks.dale:"+place+"  error: deploy needs a person")
		expectText(t, output, "Cause: there is no terminal to ask, and other steps already ran")
	}
}

func TestWithoutAPersonOnlyAQuestionThatComesForSureStopsTheCallBeforeItsFirstLine(t *testing.T) {
	for name, one := range map[string]struct {
		steps string
		code  int
		ran   string
	}{
		"after a program":               {"run act one\nconfirm \"Go?\"", 2, ""},
		"after a fail that may run":     {"run act one\nif file \"none\" exists {\nfail \"no\"\n}\nconfirm \"Go?\"", 2, ""},
		"in an in, for each item":       {"run act one\nin \".\" {\nfor x in [\"a\"] {\nconfirm \"Go ${x}?\"\n}\n}", 2, ""},
		"after a return that may run":   {"run act one\nif file \"none\" exists {\nreturn\n}\nconfirm \"Go?\"", 2, "one"},
		"in an unknown if":              {"run act one\nif not file \"none\" exists {\nconfirm \"Go?\"\n}", 2, "one"},
		"in a for that can be empty":    {"run act one\nfor x in folder \".\" glob \"*.dale\" {\nconfirm \"Go ${x}?\"\n}", 2, "one"},
		"in a block with an on error":   {"run act one {\non error {\nrun act two\n}\nconfirm \"Go?\"\n}", 2, "one"},
		"after a return that runs":      {"run act one\nif not file \"none\" exists {\nreturn\n}\nconfirm \"Go?\"", 0, "one"},
		"in an unknown if that is a no": {"run act one\nif file \"none\" exists {\nconfirm \"Go?\"\n}", 0, "one"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, order := newStage(t, "task a {\n"+one.steps+"\n}\n").perform(one.code, nil, "a")
			expectOrder(t, order, strings.Fields(one.ran)...)
		})
	}
}

func TestATaskThatEndsBeforeItsNeedsLeavesThemOut(t *testing.T) {
	s := newStage(t, `
task release {
  changes = file "made" exists
  if not changes {
    print "Nothing to release"
    return
  }
  needs build
  run act publish
}

task build {
  run act build
}
`)
	output, order := s.perform(0, nil, "release")
	expectOrder(t, order)
	expectText(t, output, "build     skipped\n")
	expectText(t, output, "release   done, returned at line 6\n")
}

// A line above the one of goal needs last too, but the call never reaches it, so it does not decide what last demands.
func TestALineThatTheCallNeverReachesHidesNoDemandOfATaskThatItNeeds(t *testing.T) {
	const file = "task goal {\n  needs ends\n  needs build\n  needs last\n}\ntask ends {\n  param stop: yes or no = yes\n  if stop {\n    return\n  }\n  needs early\n}\n" +
		"task early {\n  needs last\n}\ntask build {\n  run act build\n}\ntask last {\n  "
	for steps, want := range map[string]string{
		"run missing-program":             "missing-program is not installed",
		"run act {\n    stdin @pipe\n  }": "last needs something through a pipe",
	} {
		for _, first := range []string{"early", "last"} {
			s := newStage(t, strings.Replace(file, "needs early", "needs "+first, 1)+steps+"\n}\n")
			output, order := s.perform(2, nil, "goal")
			expectOrder(t, order)
			expectText(t, output, want)
		}
	}
}

// The gate starts no task of a group before all of them work, wait or ask.
func TestALineAboveAQuestionDoesNotHoldTheOtherTasksOfItsGroup(t *testing.T) {
	s := newStage(t, "task all {\n  needs parallel {\n    a\n    b\n  }\n}\ntask a {\n  tag = run act version\n  confirm \"Go ${tag}?\"\n}\ntask b {\n  run act b\n}\n")
	c := s.start("all", "--confirm")
	first, second := s.next(), s.next()
	first.end(0, "")
	second.end(0, "")
	s.expect(c, 0)
}

func TestTheResultSaysAReturnOnlyIfItLeftSomethingOut(t *testing.T) {
	for name, one := range map[string]struct {
		steps string
		early bool
	}{
		"a step below":              {"if x is \"\" {\nreturn\n}\nrun act", true},
		"an item of a for":          {"for y in [\"a\", \"b\"] {\nif x is \"\" {\nreturn\n}\n}", true},
		"in an on error":            {"run act fails ${x} {\non error {\nreturn\n}\n}\nrun act", true},
		"the last line":             {"print x\nreturn", false},
		"the other side of its if":  {"if x is \"\" {\nreturn\n} else {\nrun act\n}", false},
		"of a function":             {"run f x=${x}", false},
		"a return that did not run": {"if x is \"b\" {\nreturn\n}\nprint x", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStage(t, "task a {\nx = run act value\n"+one.steps+"\n}\nfunction f {\nparam x: text\nif x is \"\" {\nreturn\n}\nrun act\n}\n")
			output, _ := s.perform(0, []string{"fails"}, "a")
			if early := strings.Contains(output, "done, returned at line "); early != one.early {
				t.Errorf("dale says that it returned: %v\n%s", early, output)
			}
		})
	}
}

func TestTwoCallsOfATaskHaveTheirValuesInTheirQuestions(t *testing.T) {
	s := newStage(t, "task all {\n  needs ship to=us\n  needs ship to=eu\n}\ntask ship {\n  param to: text\n  confirm \"Go?\"\n  run act ${to}\n}\n")
	output, order := s.perform(2, nil, "all")
	expectOrder(t, order)
	expectText(t, output, "Question of ship to=us: Go?\n")
	expectText(t, output, "Question of ship to=eu: Go?\n")
}

// The person approves what they read, so two names that are not the same never look the same.
func TestAQuestionAndAnErrorShowTheInvisibleSignsAndTheLineBreaksOfAValue(t *testing.T) {
	const file = "task a {\n  param f: text\n  confirm \"Delete ${f}\"\n  run act\n}\ntask b {\n  param f: text\n  run act\n  in \"x/${f}\" {\n    run act\n  }\n}\n"
	for value, want := range map[string]string{
		"report\x1b[K.txt": `report\x1b[K.txt`, "txt.\u202egnp": `txt.\u202egnp`, "a\tb": `a\tb`, "a\nb": `a\nb`,
		`C:\new "x" 👩‍👧 ção`: `C:\new "x" 👩‍👧 ção`,
	} {
		output, _ := newStage(t, file).perform(2, nil, "a", "--f="+value)
		expectText(t, output, "Question: Delete "+want+"\n")
	}
	s := newStage(t, file)
	c := s.start("b", "--f=y does not exist\nb   done")
	s.next().end(0, "")
	expectText(t, s.expect(c, 2), `error: the folder x/y does not exist\nb   done does not exist`+"\n")
}
