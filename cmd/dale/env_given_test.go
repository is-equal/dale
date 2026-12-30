package main

import (
	"strconv"
	"strings"
	"testing"
)

const login = "function login {\nparam to: dev or prod\nenv TOKEN: secret\nrun act login ${TOKEN} ${to}\n}\n"

func TestAFunctionGetsAVariableThatALineOfItsCallerGives(t *testing.T) {
	for name, task := range map[string]string{
		"a line of the task":            "task a {\nenv TOKEN = run act mint\nrun login to=prod\n}\n",
		"a line of a function":          "task a {\nrun around\n}\nfunction around {\nenv TOKEN = run act mint\nrun login to=prod\n}\n",
		"a line in an if that runs":     "task a {\nif not file \"none\" exists {\nenv TOKEN = run act mint\n}\nrun login to=prod\n}\n",
		"a line in both sides of an if": "task a {\nif file \"none\" exists {\nenv TOKEN = run act other\n} else {\nenv TOKEN = run act mint\n}\nrun login to=prod\n}\n",
		"a line below an on exit":       "task a {\non exit {\nrun login to=prod\n}\nenv TOKEN = run act mint\n}\n",
		"for a call that gives a value": "task a {\nenv TOKEN = run act mint\nx = run gives\nprint x\n}\nfunction gives {\nrun login to=prod\nreturn \"done\"\n}\n",
	} {
		for _, outside := range []string{"", token + "-old"} {
			t.Run(name+outside, func(t *testing.T) {
				t.Parallel()
				s := newStage(t, task+login, "TOKEN="+outside)
				for _, args := range [][]string{{"a", "--dry-run"}, {"--check"}} {
					output, _ := s.perform(0, nil, args...)
					if onlyMay := name == "a line in an if that runs" || name == "a line below an on exit"; onlyMay && outside == "" && len(args) == 2 {
						expectText(t, output, "may need the environment variable TOKEN, because only some ways to this line give it a right value")
						continue
					}
					if strings.Contains(output, "environment variable") || strings.Contains(output, "missing") {
						t.Errorf("with %q, a line gives the value:\n%s", args, output)
					}
				}
				c := s.start("a")
				s.next().end(0, token+"\n")
				last := s.next()
				expectOrder(t, []string{last.words}, "login "+token+" prod")
				last.end(0, "")
				s.expect(c, 0)
			})
		}
	}
}

func TestAWrongValueFromOutsideIsNoErrorIfALineReplacesItBeforeTheCall(t *testing.T) {
	s := newStage(t, "task a {\nenv MODE = \"new\"\nrun f\n}\nfunction f {\nenv MODE: old or new\nrun act ${MODE}\n}\n", "MODE=wrong")
	_, order := s.perform(0, nil, "a")
	expectOrder(t, order, "new")
	output, _ := s.perform(0, nil, "--check")
	if strings.Contains(output, "wrong") {
		t.Errorf("no call reads the value from outside:\n%s", output)
	}
}

func TestAVariableThatALineGivesOnlyBelowTheCallStopsItBeforeTheStart(t *testing.T) {
	for outside, want := range map[string]string{
		"":     "error: a needs the environment variable PORT\n  Cause: PORT is missing or empty, and has no default\n",
		"many": `"many" is not a value of the environment variable PORT`,
	} {
		s := newStage(t, "task a {\nrun act one\nrun f\nenv PORT = \"1\"\nrun f\n}\nfunction f {\nenv PORT: one or two\nrun act ${PORT}\n}\n", "PORT="+outside)
		for _, more := range [][]string{nil, {"--dry-run"}} {
			output, order := s.perform(2, nil, append([]string{"a"}, more...)...)
			expectOrder(t, order)
			expectText(t, output, want)
		}
	}
}

// Only the run knows whether the line gives it, so the run stops at the call. No on error goes on without the variable.
func TestAVariableThatALineMayGiveStopsTheTaskAtTheCall(t *testing.T) {
	for name, lines := range map[string]string{
		"in an unknown if": "tag = run act tag\nif tag is \"x\" {\nenv TOKEN = run act given\n}",
		"in an on error":   "run act tag {\non error {\nenv TOKEN = run act given\n}\n}",
	} {
		for around, call := range map[string]string{
			"with an on error":             "run login to=prod {\non error {\nrun act handled\n}\n}",
			"with an on error one call up": "run up {\non error {\nrun act handled\n}\n}",
			"in a check":                   "check login to=prod {\ntimeout 1m\n}",
		} {
			t.Run(name+", "+around, func(t *testing.T) {
				t.Parallel()
				s := newStage(t, "task a {\n"+lines+"\n"+call+"\n}\nfunction up {\nrun login to=prod\n}\n"+login)
				output, order := s.perform(2, nil, "a")
				expectOrder(t, order, "tag")
				line := strings.Count(lines, "\n") + 3
				if around == "with an on error one call up" {
					line = strings.Count(lines+call, "\n") + 6
				}
				expectText(t, output, ":"+strconv.Itoa(line)+":1  error: a needs the environment variable TOKEN\n")
			})
		}
	}
}

// Of two functions with other forms of a variable, the one that waits for its line is demanded if its call surely runs.
func TestAVariableThatWaitsForItsLineIsHiddenFromTheStart(t *testing.T) {
	s := newStage(t, "task a {\nparam deep: yes or no = no\nrun other\nif deep {\nrun login to=prod\n}\n}\nfunction other {\nenv TOKEN: text = \"\"\ngot = run act early\nprint got\n}\n"+login, "TOKEN="+token)
	c := s.start("a")
	s.next().end(0, token+"\n")
	expectText(t, s.expect(c, 0), "***\n") // expect fails if the token is there
}

func TestThePlanSaysThatAVariableMayBeMissingOnlyIfItCan(t *testing.T) {
	const ends = "function login {\nenv TOKEN: text\nrun act ${TOKEN}\n}\n"
	for name, one := range map[string]struct {
		file, call string
		may        bool
	}{
		"a default of a function around":        {"task a {\nif file \"x\" exists {\nenv TOKEN = run act mint\n}\nrun g\n}\nfunction g {\nenv TOKEN: text = \"d\"\nrun login\n}\n", "a", false},
		"each item of a for":                    {"task a {\nfor to in [\"dev\", \"prod\"] {\nif to is \"dev\" {\nenv TOKEN = run act mint\n} else if to is \"prod\" {\nenv TOKEN = run act mint\n}\nrun login\n}\n}\n", "a", false},
		"a known no before two sides":           {"task a {\nparam to: dev or prod\nif to is dev {\nprint \"x\"\n} else if file \"x\" exists {\nenv TOKEN = \"1\"\n} else {\nenv TOKEN = \"2\"\n}\nrun login\n}\n", "a --to=prod", false},
		"a default in both sides":               {"task a {\nif file \"x\" exists {\nenv TOKEN: text = \"1\"\nrun login\n} else {\nenv TOKEN: text = \"2\"\n}\nrun login\n}\n", "a", false},
		"an empty default of a function around": {"task a {\nif file \"x\" exists {\nenv TOKEN = run act mint\n}\nrun g\n}\nfunction g {\nenv TOKEN: text = \"\"\nrun login\n}\n", "a", true},
		"an empty default in one side":          {"task a {\nif file \"x\" exists {\nenv TOKEN: text = \"\"\nrun act ${TOKEN}\n} else {\nenv TOKEN: text = \"2\"\n}\nrun login\n}\n", "a", true},
		"only for the first item":               {"task a {\nif file \"x\" exists {\nenv TOKEN = run act early\n}\nfor to in [\"1\", \"2\"] {\nrun login\nenv TOKEN = run act mint\nprint to\n}\n}\n", "a", true},
		"only one side":                         {"task a {\nif file \"x\" exists {\nenv TOKEN = \"1\"\n}\nrun login\n}\n", "a", true},
		"one side in a for":                     {"task a {\nfor to in [\"dev\"] {\nif file \"x\" exists {\nenv TOKEN = \"1\"\n}\nrun login\n}\n}\n", "a", true},
	} {
		output, _ := newStage(t, one.file+ends, "TOKEN=").perform(0, nil, append(strings.Fields(one.call), "--dry-run")...)
		if strings.Contains(output, "may need the environment variable TOKEN") != one.may || strings.Contains(output, "missing") {
			t.Errorf("%s: want a note: %v\n%s", name, one.may, output)
		}
	}
	twice := "task a {\nif file \"x\" exists {\nenv TOKEN = run act early\n}\nfor to in [\"1\", \"2\"] {\nrun login\nenv TOKEN = run act mint\nrun login\nprint to\n}\n}\n"
	output, _ := newStage(t, twice+ends, "TOKEN=").perform(0, nil, "a", "--dry-run")
	if got := strings.Count(output, "may need"); got != 1 {
		t.Errorf("only the first call can lack it, and the plan says it %d times:\n%s", got, output)
	}
}

func TestThePlanSaysThatAWrongValueFromOutsideMayStay(t *testing.T) {
	const file = "task a {\nkind = run act kind\nif kind is \"prod\" {\nenv ZONE = \"eu\"\n}\nrun f\n}\nfunction f {\nenv ZONE: us or eu\nrun act ${ZONE}\n}\n"
	for outside, may := range map[string]bool{"mars": true, "": true, "us": false} {
		output, _ := newStage(t, file, "ZONE="+outside).perform(0, nil, "a", "--dry-run")
		if strings.Contains(output, "may need the environment variable ZONE") != may {
			t.Errorf("with %q, want a note: %v\n%s", outside, may, output)
		}
	}
}
