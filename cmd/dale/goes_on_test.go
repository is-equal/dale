package main

import (
	"strings"
	"testing"
)

func TestAnEmptySecretInTheCallIsFineIfTheParamCanBeMissing(t *testing.T) {
	s := newStage(t, "task t {\n  param token: secret = \"\"\n  if token is \"\" {\n    run act none\n  } else {\n    run act some\n  }\n}\n")
	for _, words := range [][]string{{"--token="}, {"--token", ""}, nil} {
		_, order := s.perform(0, nil, append([]string{"t"}, words...)...)
		expectOrder(t, order, "none")
	}
}

func TestAnEmptyTextEmptiesAVariableOfAnyType(t *testing.T) {
	const file = `
task flag {
  env CI: yes or no = no
  env CI = ""
  if CI {
    run act yes
  }
  run shown
}

task mode {
  env CI: dev or prod = dev
  env CI = ""
  if CI is dev {
    run act dev
  }
  run shown
}

task program {
  env CI: yes or no = no
  env CI = run act pick
  run shown
}

function shown {
  env CI: text = "empty"
  run act ${CI}
}
`
	for task, one := range map[string]struct {
		ci   string
		want []string
	}{"flag": {"true", []string{"empty"}}, "mode": {"dev", []string{"empty"}}, "program": {"true", []string{"pick", "empty"}}} {
		_, order := newStage(t, file, "CI="+one.ci).perform(0, nil, task)
		expectOrder(t, order, one.want...)
	}
}

const readsKind = `
function g {
  env KIND: text
  env LEVEL: minor or major = minor
  env LEVEL = KIND
  run act level ${LEVEL}
}

function h {
  env KIND: text
  level: yes or no = KIND
  run act level ${level}
}
`

func TestAFunctionIsNotRefusedForTheOldValueOfAVariable(t *testing.T) {
	for name, one := range map[string]struct {
		lines   string
		failing int
	}{
		"from a program":     {"env KIND = run act pick\nCALL", 0},
		"in an unknown if":   {"got = run act pick\nif got is not \"\" {\nenv KIND = got\n}\nCALL", 0},
		"in an on error":     {"run act pick {\non error {\nenv KIND = \"VALUE\"\n}\n}\nCALL", 1},
		"in the block":       {"run act pick {\non error {\nprint \"goes on\"\n}\nenv KIND = @output\n}\nCALL", 0},
		"in the block, set":  {"run act pick {\non error {\nprint \"goes on\"\n}\nenv KIND = \"VALUE\"\n}\nCALL", 0},
		"for unknown items":  {"got = run act pick\nfor one in text got lines {\nenv KIND = one\n}\nCALL", 0},
		"in a check":         {"check act pick {\ninterval 1m\ntimeout 1s\non error {\nenv KIND = \"VALUE\"\n}\n}\nCALL", 1},
		"in a later on exit": {"on exit {\nCALL\n}\non exit {\nenv KIND = run act pick\n}\nprint \"works\"", 0},
		"below an on exit":   {"on exit {\nCALL\n}\nenv KIND = run act pick", 0},
	} {
		for function, value := range map[string]string{"g": "major", "h": "yes"} {
			t.Run(name+" "+function, func(t *testing.T) {
				t.Parallel()
				lines := strings.NewReplacer("CALL", "run "+function, "VALUE", value).Replace(one.lines)
				s := newStage(t, "task t {\nenv KIND: text = \"none\"\n"+lines+"\n}\n"+readsKind)
				s.perform(0, nil, "--check")
				s.perform(0, nil, "t", "--dry-run")
				c := s.start("t")
				s.next().end(one.failing, value+"\n")
				last := s.next()
				expectOrder(t, []string{last.words}, "level "+value)
				last.end(0, "")
				s.expect(c, 0)
			})
		}
	}
}

func TestADryRunShowsNoOldValueOfAVariable(t *testing.T) {
	for name, lines := range map[string]string{
		"on error":      "run act pick {\non error {\nenv KIND = \"new\"\n}\n}\nrun shown",
		"block":         "run act pick {\non error {\nprint \"goes on\"\n}\nenv KIND = \"new\"\n}\nrun shown",
		"check":         "check act pick {\ntimeout 1s\non error {\nenv KIND = \"new\"\n}\n}\nrun shown",
		"on exit":       "on exit {\nrun shown\n}\nenv KIND = \"new\"\nrun act work",
		"later on exit": "on exit {\nrun shown\n}\non exit {\nenv KIND = run act pick\n}\nrun act work",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStage(t, "task t {\nenv KIND: text = \"none\"\n"+lines+"\n}\nfunction shown {\nenv KIND: text\nrun act level ${KIND}\n}\n")
			output, _ := s.perform(0, nil, "t", "--dry-run")
			expectText(t, output, "act level ${KIND}\n")
		})
	}
}

func TestADryRunStillShowsAValueThatNoLineBelowChanges(t *testing.T) {
	s := newStage(t, "task t {\nenv KIND = \"new\"\nrun act pick {\non error {\nenv KIND = \"other\"\nfail \"no\"\n}\n}\nrun shown\non exit {\nrun shown\n}\nrun act work\n}\nfunction shown {\nenv KIND: text = \"none\"\nrun act level ${KIND}\n}\n")
	output, _ := s.perform(0, nil, "t", "--dry-run")
	if got := strings.Count(output, "act level new\n"); got != 2 {
		t.Errorf("the plan shows the value %d times, want 2:\n%s", got, output)
	}
}

func TestAMissingProgramStillStopsTheCallBeforeTheStart(t *testing.T) {
	const stop = "function stop {\nenv TOOL: text\nrun ${TOOL} stop\n}\n"
	for name, file := range map[string]string{
		"set above an on exit":           "task t {\nenv TOOL = \"no-such\"\non exit {\nrun stop\n}\nrun act work\n}\n" + stop,
		"with the name of a local value": "task t {\ntool = run act pick\nrun act ${tool}\nrun stop\n}\nfunction stop {\nenv tool: text = \"act\"\nrun ${tool} stop\n}\n",
	} {
		t.Run(name, func(t *testing.T) {
			output, order := newStage(t, file, "TOOL=act", "tool=no-such").perform(2, nil, "t")
			expectOrder(t, order)
			expectText(t, output, "no-such is not installed")
		})
	}
}

func TestAYesOrNoTakesAChoiceOfTrueAndFalse(t *testing.T) {
	s := newStage(t, "task t {\n  param fast: true or false\n  env DEBUG: yes or no = no\n  env DEBUG = fast\n  run shown\n}\n\nfunction shown {\n  env DEBUG: text\n  run act ${DEBUG}\n}\n")
	_, order := s.perform(0, nil, "t", "--fast=true")
	expectOrder(t, order, "true")
}

func TestAVariableOfAFunctionThatDoesNotRunIsNotDemanded(t *testing.T) {
	for name, lines := range map[string]string{
		"in an if":       "if prod {\nrun publish\n}",
		"below a return": "if not prod {\nreturn\n}\nrun publish",
		"in an on error": "run act test {\non error {\nrun publish\n}\n}",
		"in a for":       "param all: list of text = []\nfor one in all {\nprint one\nrun publish\n}",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			head, rest := "param prod: yes or no = no\n", lines
			if first, after, isParam := strings.Cut(lines, "\n"); isParam && strings.HasPrefix(first, "param") {
				head, rest = head+first+"\n", after
			}
			s := newStage(t, "task t {\n"+head+"run build\nif prod {\nprint \"live\"\n}\n"+rest+"\n}\nfunction build {\nenv TOKEN: text = \"\"\nrun act build ${TOKEN}\n}\nfunction publish {\nenv TOKEN: secret\nrun act publish ${TOKEN}\n}\n")
			_, order := s.perform(0, nil, "t")
			if len(order) == 0 || order[0] != "build" || strings.Contains(strings.Join(order, " "), "publish") {
				t.Errorf("the programs ran as %q", order)
			}
		})
	}
}

func TestAVariableTakesAChoiceIfThisCallGivesARightOption(t *testing.T) {
	s := newStage(t, `
env MODE: dev or prod = dev

task t {
  param kind: dev or prod or test
  if kind is not test {
    MODE = kind
  }
  run act ${MODE}
}

task wrong {
  param kind: dev or prod or test
  run act first
  MODE = kind
  run act ${MODE}
}
`)
	for kind, want := range map[string]string{"prod": "prod", "test": "dev"} {
		_, order := s.perform(0, nil, "t", "--kind="+kind)
		expectOrder(t, order, want)
	}
	_, order := s.perform(0, nil, "wrong", "--kind=prod")
	expectOrder(t, order, "first", "prod")
}

func TestAVariableRefusesAnOptionThatItDoesNotHave(t *testing.T) {
	s := newStage(t, "env MODE: dev or prod = dev\n\ntask t {\n  param kind: dev or test\n  run act first\n  MODE = kind\n  run act ${MODE}\n}\n")
	output, order := s.perform(2, nil, "t", "--kind=test")
	expectOrder(t, order)
	expectText(t, output, "tasks.dale:6:10  error: \"test\" is not a value of the environment variable MODE\n")
}
