package main

import (
	"strings"
	"testing"
)

const secretOfProd = `task deploy {
  param target: dev or prod
  run act build
  if target is prod {
    env TOKEN: secret
    run act login ${TOKEN}
  }
}
`

func TestAVariableOfAnIfIsNeededOnlyIfItsSideRuns(t *testing.T) {
	s := newStage(t, secretOfProd)
	_, order := s.perform(0, nil, "deploy", "--target=dev")
	expectOrder(t, order, "build")

	output, order := s.perform(2, nil, "deploy", "--target=prod")
	expectOrder(t, order)
	expectText(t, output, "error: deploy needs the environment variable TOKEN\n  Cause: TOKEN is missing or empty, and has no default\n")

	s.env = append(s.env, "TOKEN="+token)
	_, order = s.perform(0, nil, "deploy", "--target=prod") // expect fails if the output has the token
	expectOrder(t, order, "build", "login "+token)
}

const functionOfProd = "function f {\nparam to: dev or prod\nif to is prod {\nenv TOKEN: secret\nrun act login ${TOKEN}\n}\n}\n"

func TestAVariableOfAnIfStopsTheCallBeforeTheStartIfItsLineSurelyRuns(t *testing.T) {
	for name, steps := range map[string]string{
		"in an if of an if":            "if fast {\nif fast is yes {\nenv TOKEN: secret\nrun act ${TOKEN}\n}\n}",
		"in the else":                  "if not fast {\nprint \"slow\"\n} else {\nenv TOKEN: secret\nrun act ${TOKEN}\n}",
		"in a function":                "run f to=prod",
		"in a function of a function":  "run g",
		"for a call that gives a name": "x = run h\nprint x",
		"in a for that calls":          "for x in [\"a\"] {\nprint x\nrun f to=prod\n}",
		"in an in that calls":          "in \".\" {\nrun f to=prod\n}",
		"in the block of a command":    "run act above {\nrun f to=prod\n}",
		"in a function of an on exit":  "on exit {\nrun f to=prod\n}\nrun act end",
		"in a function of a check":     "check f to=prod {\ntimeout 1m\n}",
		"by the item of a for":         "for to in [\"dev\", \"prod\"] {\nrun f to=${to}\n}",
		"in a needed task":             "run act end",
		"with an on error at the call": "run j {\non error {\nrun act handled\n}\n}",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			needs := "task b {\nparam fast: yes or no = yes\nrun act b\nif fast {\nprint \"b\"\n}\n}\n"
			if name == "in a needed task" {
				needs = strings.Replace(needs, "print \"b\"", "env TOKEN: secret\nrun act ${TOKEN}", 1)
			}
			s := newStage(t, "task a {\nparam fast: yes or no = yes\nneeds b\nif fast {\nprint \"began\"\n}\n"+steps+"\n}\n"+needs+
				functionOfProd+"function g {\nrun f to=prod\n}\nfunction h {\nrun f to=prod\nreturn \"x\"\n}\nfunction j {\nenv TOKEN: secret\nrun act ${TOKEN}\n}\n")
			output, order := s.perform(2, nil, "a")
			expectOrder(t, order)
			expectText(t, output, "needs the environment variable TOKEN\n")
			if strings.Contains(output, "began") {
				t.Errorf("the error comes only at its line:\n%s", output)
			}
			plan, _ := s.perform(0, nil, "a", "--dry-run")
			expectText(t, plan, "The real run needs a secret that is missing or empty: TOKEN\n")
			if strings.Contains(plan, "needs the environment variable") {
				t.Errorf("the plan says it twice:\n%s", plan)
			}
		})
	}
}

func TestAVariableOfAnIfThatOnlyTheRunDecidesStopsTheTaskAtItsLine(t *testing.T) {
	for name, steps := range map[string]string{
		"in the task":                 "tag = run act tag\nif tag is \"\" {\nenv TOKEN: secret\nrun act login ${TOKEN}\n}",
		"in a function":               "tag = run act tag\nif tag is \"\" {\nrun f to=prod\n}",
		"by a param of a function":    "tag = run act tag\nrun g tag=${tag}",
		"after a return that may run": "tag = run act tag\nif tag is \"x\" {\nreturn\n}\nif fast {\nenv TOKEN: secret\nrun act login ${TOKEN}\n}",
		"in an if of an if":           "tag = run act tag\nif tag is \"\" {\nif tag is not \"x\" {\nenv TOKEN: secret\nrun act login ${TOKEN}\n}\n}",
		"in an unknown for":           "run act tag\nfor x in folder \".\" glob \"*.dale\" {\nprint x\nrun f to=prod\n}",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStage(t, "task a {\nparam fast: yes or no = yes\n"+steps+"\nprint \"${fast}\"\n}\n"+functionOfProd+
				"function g {\nparam tag: text\nif tag is \"\" {\nenv TOKEN: secret\nrun act login ${TOKEN}\n}\n}\n")
			output, order := s.perform(2, nil, "a")
			expectOrder(t, order, "tag")
			expectText(t, output, ":1  error: a needs the environment variable TOKEN\n  Cause: TOKEN is missing or empty, and has no default\n")

			plan, order := s.perform(0, nil, "a", "--dry-run")
			expectOrder(t, order)
			expectText(t, plan, "needs the environment variable TOKEN, which is missing or has a wrong value\n")

			check, _ := s.perform(0, nil, "--check")
			expectText(t, check, "warning: the environment variable TOKEN is missing or empty\n  Cause: a may need it, only inside an if, and it has no default\n")

			s.env = append(s.env, "TOKEN="+token)
			_, order = s.perform(0, nil, "a")
			expectOrder(t, order, "tag", "login "+token)
			plan, _ = s.perform(0, nil, "a", "--dry-run")
			if strings.Contains(plan, "environment variable") {
				t.Errorf("nothing is missing:\n%s", plan)
			}
		})
	}
}

func TestAVariableIsNotDemandedBelowALineThatSurelyEndsTheTask(t *testing.T) {
	for ending, code := range map[string]int{"return": 0, "fail \"closed\"": 1} {
		t.Run(ending, func(t *testing.T) {
			t.Parallel()
			s := newStage(t, "task a {\nparam target: dev or prod\nrun act one\nif target is prod {\n"+ending+"\n}\nif target is prod {\nenv TOKEN: secret\nrun act ${TOKEN}\n}\n}\n")
			output, order := s.perform(code, nil, "a", "--target=prod")
			expectOrder(t, order, "one")
			if strings.Contains(output, "TOKEN") {
				t.Errorf("the line never runs, so nothing needs the variable:\n%s", output)
			}
		})
	}
}

// The first line that needs the task may not run, but the second one surely does.
func TestATaskThatOneOfTwoLinesSurelyNeedsDemandsItsVariable(t *testing.T) {
	s := newStage(t, `task all {
  needs maybe
  needs login
  run act end
}

task maybe {
  if file "stop" exists {
    return
  }
  needs login
  run act maybe
}

task login {
  param fast: yes or no = yes
  run act begin
  if fast {
    env TOKEN: secret
    run act login ${TOKEN}
  }
}
`)
	output, order := s.perform(2, nil, "all")
	expectOrder(t, order)
	expectText(t, output, "error: login needs the environment variable TOKEN\n")
	s.env = append(s.env, "TOKEN="+token)
	_, order = s.perform(0, nil, "all")
	expectOrder(t, order, "begin", "login "+token, "maybe", "end")
}

// A dry run has no secrets of the pipeline, so it only names them. The value of another variable is a part of the plan.
func TestADryRunDemandsOnlyTheVariableOfAnIfThatIsNoSecret(t *testing.T) {
	s := newStage(t, secretOfProd)
	output, _ := s.perform(0, nil, "deploy", "--target=prod", "--dry-run")
	expectText(t, output, "act login ${TOKEN}\n\nThe real run needs a secret that is missing or empty: TOKEN\n")

	s = newStage(t, strings.NewReplacer("secret", "one or two", "TOKEN", "PORT").Replace(secretOfProd))
	output, _ = s.perform(2, nil, "deploy", "--target=prod", "--dry-run")
	expectText(t, output, "deploy needs the environment variable PORT")
	s.env = append(s.env, "PORT=many")
	output, order := s.perform(2, nil, "deploy", "--target=prod")
	expectOrder(t, order)
	expectText(t, output, `"many" is not a value of the environment variable PORT`)
	_, order = s.perform(0, nil, "deploy", "--target=dev")
	expectOrder(t, order, "build")
}

// The same text can come from a program, a param or another variable long before the line, or in the side without it.
func TestTheSecretOfAnIfIsHiddenAlsoBeforeItsLineAndIfItNeverRuns(t *testing.T) {
	s := newStage(t, `task a {
  param word: text
  env SAME: text
  got = run act early
  print "${got} ${word} ${SAME}"
  if got is "never" {
    env TOKEN: secret
    run act login ${TOKEN}
  }
  needed = run act late
  print needed
  run f
}

function f {
  x = run act inside
  print x
  if x is "never" {
    env OTHER: secret
    run act ${OTHER}
  }
}
`, "TOKEN="+token, "SAME="+token, "OTHER=0ther-t0ken-9")
	c := s.start("a", "--word="+token)
	s.next().end(0, token+" 0ther-t0ken-9")
	s.next().end(0, token)
	s.next().end(0, token)
	output := s.expect(c, 0) // expect fails if the token is there
	expectText(t, output, "*** *** *** ***\n***\n***\n")

	plan, _ := s.perform(0, nil, "a", "--word="+token, "--dry-run")
	expectText(t, plan, "word=***")
	wrong, _ := s.perform(2, nil, "a", "--word=x", "--"+token+"=1")
	expectText(t, wrong, "a has no param --")
}

func TestTheVariableOfAnIfIsAlsoForItsProgramsAndBelowTheIf(t *testing.T) {
	s := newStage(t, `task a {
  param fast: yes or no = yes
  if fast {
    env MODE: text = "quick"
    env KIND: x or y
  } else {
    return
  }
  run act ${MODE} ${KIND}
  run shown
  env MODE = "slow"
  run act ${MODE}
  run shown
}

function shown {
  env MODE: text
  run act shown ${MODE}
}
`, "KIND=y")
	plan, _ := s.perform(0, nil, "a", "--dry-run")
	for _, line := range []string{"act quick y\n", "act shown quick\n", "act slow\n", "act shown slow\n"} {
		expectText(t, plan, line)
	}
	_, order := s.perform(0, nil, "a")
	expectOrder(t, order, "quick y", "shown quick", "slow", "shown slow")
}

// The failure of the environment is not one of the function, so no on error of its call goes on without the variable.
func TestNoOnErrorCatchesTheVariableOfAnIfOfAFunction(t *testing.T) {
	const handled = " {\non error {\nrun act handled\n}\n}"
	for name, one := range map[string]struct{ call, env, says string }{
		"missing":               {"run f" + handled, "", "a needs the environment variable PORT"},
		"missing, for a name":   {"got = run f {\non error {\ngot = \"handled\"\n}\n}\nrun act ${got}", "", "a needs the environment variable PORT"},
		"missing, two calls up": {"run around" + handled, "", "a needs the environment variable PORT"},
		"wrong":                 {"run f" + handled, "PORT=many", `"many" is not a value of the environment variable PORT`},
		"missing, in a check":   {"check f {\ntimeout 1m\non error {\nrun act handled\n}\n}", "", "a needs the environment variable PORT"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStage(t, "task a {\n"+one.call+"\n}\nfunction around {\nx = run f\nprint x\n}\nfunction f {\ntag = run act tag\nif tag is \"\" {\nenv PORT: one or two\nrun act ${PORT}\n}\nreturn \"done\"\n}\n", one.env)
			output, order := s.perform(2, nil, "a")
			expectOrder(t, order, "tag")
			expectText(t, output, one.says)
		})
	}
}

func TestTwoIfsCanDeclareTheSameVariable(t *testing.T) {
	const twice = `task a {
  param target: dev or prod
  if target is prod {
    env TOKEN: secret
    run act one ${TOKEN}
  }
  run act between
  if target is not dev {
    env TOKEN: secret
    run act two ${TOKEN}
  }
}
`
	s := newStage(t, twice)
	_, order := s.perform(0, nil, "a", "--target=dev")
	expectOrder(t, order, "between")
	output, order := s.perform(2, nil, "a", "--target=prod")
	expectOrder(t, order)
	expectText(t, output, "a needs the environment variable TOKEN")
	s.env = append(s.env, "TOKEN="+token)
	_, order = s.perform(0, nil, "a", "--target=prod")
	expectOrder(t, order, "one "+token, "between", "two "+token)

	second := strings.LastIndex(twice, "env TOKEN: secret")
	for _, other := range []string{"env TOKEN: text", `env TOKEN: secret = ""`} {
		s = newStage(t, twice[:second]+other+twice[second+len("env TOKEN: secret"):])
		output, _ = s.perform(2, nil, "--check")
		expectText(t, output, ":9:9  error: the variable *** already exists")
	}
}
