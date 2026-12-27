package main

import (
	"strings"
	"testing"
)

const newValues = `
task flag {
  env FLAG: yes or no = no
  run act first
  env FLAG = run act pick
  run act is-yes if-yes
  if FLAG {
    run act yes ${FLAG}
  } else {
    run act no ${FLAG}
  }
}

task mode {
  env MODE: dev or prod = dev
  env MODE = run act pick
  if MODE is prod {
    run act live
  }
}

task given {
  param mode: text
  env MODE: dev or prod = dev
  run act first
  env MODE = mode
  if MODE is prod {
    run act live
  }
}

task later {
  param mode: text
  env MODE: dev or prod = dev
  picked = run act pick
  if picked is "yes" {
    env MODE = mode
  }
  run act ${MODE}
}

task name-wins {
  env MODE: dev or prod = prod
  prod = "dev"
  env MODE = prod
  run act ${MODE}
}

task hidden {
  env TOKEN: secret
  env MODE: dev or prod = dev
  env MODE = TOKEN
  run act ${MODE}
}
`

func TestANewValueOfAVariableIsReadInItsType(t *testing.T) {
	for answer, want := range map[string]string{"true": "yes yes", "yes": "yes yes", "0": "no no"} {
		s := newStage(t, newValues)
		c := s.start("flag")
		s.next().end(0, "")
		s.next().end(0, answer+"\n")
		s.next().end(0, "")
		last := s.next()
		expectOrder(t, []string{last.words}, want)
		last.end(0, "")
		s.expect(c, 0)
	}
	s := newStage(t, newValues)
	c := s.start("mode")
	s.next().end(0, "prod\n")
	last := s.next()
	expectOrder(t, []string{last.words}, "live")
	last.end(0, "")
	s.expect(c, 0)
	_, order := s.perform(0, nil, "name-wins")
	expectOrder(t, order, "dev")
}

func TestAWrongValueOfAProgramStopsAtTheLineOfItsVariable(t *testing.T) {
	s := newStage(t, newValues)
	c := s.start("mode")
	s.next().end(0, "prodd\n")
	output := s.expect(c, 2)
	expectText(t, output, "error: \"prodd\" is not a value of the environment variable MODE\n")
	expectText(t, output, "tasks.dale:16:")
	expectText(t, output, "  Cause: MODE accepts dev, prod\n  did you mean: prod\n")
}

func TestAKnownWrongValueOfAVariableStopsBeforeTheFirstStep(t *testing.T) {
	s := newStage(t, newValues, "TOKEN="+token)
	for _, more := range [][]string{nil, {"--dry-run"}} {
		output, order := s.perform(2, nil, append([]string{"given", "--mode=prodd"}, more...)...)
		expectOrder(t, order)
		expectText(t, output, "tasks.dale:26:14  error: \"prodd\" is not a value of the environment variable MODE\n")
	}
	_, order := s.perform(0, nil, "given", "--mode=prod")
	expectOrder(t, order, "first", "live")
	_, order = s.perform(0, nil, "later", "--mode=prodd") // the line does not run
	expectOrder(t, order, "pick", "dev")
	output, _ := s.perform(2, nil, "hidden") // it fails if the token is there
	expectText(t, output, "error: ${MODE} is not a value")
}

const defaultsOfTheTop = `
env BRANCH: text
name = "${BRANCH}"
env TARGET: staging or production = name
env WHERE: staging or production = TARGET

task t {
  run act build
  run act deploy ${WHERE}
}

task other {
  run act other
}
`

func TestAVariableThatADefaultReadsIsCheckedBeforeTheFirstStep(t *testing.T) {
	s := newStage(t, defaultsOfTheTop)
	for _, more := range [][]string{nil, {"--dry-run"}} {
		output, order := s.perform(2, nil, append([]string{"t"}, more...)...)
		expectOrder(t, order)
		expectText(t, output, "error: t needs the environment variable BRANCH\n  Cause: BRANCH is missing or empty, and has no default\n")
	}
	output, _ := s.perform(0, nil, "--check")
	expectText(t, output, "tasks.dale:2:5  warning: the environment variable BRANCH is missing or empty\n  Cause: t needs it, and it has no default")
	_, order := s.perform(0, nil, "other")
	expectOrder(t, order, "other")
}

func TestAVariableWithAValueDoesNotNeedTheOnesOfItsDefault(t *testing.T) {
	for _, env := range [][]string{{"BRANCH=staging"}, {"TARGET=staging"}, {"WHERE=staging"}, {"WHERE=staging", "TARGET=wrong"}} {
		_, order := newStage(t, defaultsOfTheTop, env...).perform(0, nil, "t")
		expectOrder(t, order, "build", "deploy staging")
	}
}

const twoFunctions = `
task siblings {
  run gives
  run asks
}

task types {
  run gives
  run reads
}

task inside {
  run outer
}

task both {
  run outer
  run asks
}

task header {
  env X: text = ""
  X = run act pick
  run asks
  run gives
}

task sets {
  run gives
  env X = "mine"
  run asks
}

function gives {
  env X: text = "own"
  run act ${X}
}

function asks {
  env X: text
  run act ${X}
}

function reads {
  env X: dev or prod = dev
  run act ${X}
}

function outer {
  env X: text = "outer"
  run asks
}
`

func TestEachFunctionChecksItsOwnFormOfAVariableBeforeTheFirstStep(t *testing.T) {
	s := newStage(t, twoFunctions)
	for _, task := range []string{"siblings", "both"} {
		output, order := s.perform(2, nil, task)
		expectOrder(t, order)
		expectText(t, output, "error: "+task+" needs the environment variable X\n")
	}
	output, order := newStage(t, twoFunctions, "X=wrong").perform(2, nil, "types")
	expectOrder(t, order)
	expectText(t, output, "error: \"wrong\" is not a value of the environment variable X\n")
	_, order = newStage(t, twoFunctions, "X=prod").perform(0, nil, "siblings")
	expectOrder(t, order, "prod", "prod")
}

func TestAFunctionTakesAVariableFromItsCaller(t *testing.T) {
	s := newStage(t, twoFunctions)
	for task, want := range map[string][]string{"inside": {"outer"}, "sets": {"own", "mine"}} {
		_, order := s.perform(0, nil, task)
		expectOrder(t, order, want...)
	}
	c := s.start("header")
	s.next().end(0, "picked\n")
	for range 2 {
		one := s.next()
		expectOrder(t, []string{one.words}, "picked")
		one.end(0, "")
	}
	s.expect(c, 0)
}

const wordsOfTheCall = `
task through {
  run act first
  run each -- ${@args...}
}

task direct {
  run act first
  for one in @args {
    run no-such ${one}
  }
}

task made {
  word = run act pick
  run each -- ${word}
}

function each {
  for one in @args {
    run no-such ${one}
  }
}
`

func TestAProgramThatRunsForEachWordOfTheCallIsLookedForBeforeTheFirstStep(t *testing.T) {
	s := newStage(t, wordsOfTheCall)
	for _, task := range []string{"through", "direct"} {
		output, order := s.perform(2, nil, task, "--", "x")
		expectOrder(t, order)
		expectText(t, output, "no-such is not installed")
		_, order = s.perform(0, nil, task) // without a word, nothing needs the program
		expectOrder(t, order, "first")
	}
}

func TestWordsThatThePlanDoesNotKnowAreNotTakenAsNone(t *testing.T) {
	tasks, function, _ := strings.Cut(wordsOfTheCall, "function ")
	for _, task := range strings.Split(tasks, "task ")[1:] { // one file for each task, so that no other one gives the warning
		output, _ := newStage(t, "task "+task+"function "+function).perform(0, nil, "--check")
		expectText(t, output, "warning: no-such is not installed")
	}
	s := newStage(t, wordsOfTheCall)
	c := s.start("made") // only the run knows the word, so the program is no reason to stop
	s.next().end(0, "x\n")
	expectText(t, s.expect(c, 127), "no-such is not installed")
}

func TestAnOptionCanBeAWordOfDale(t *testing.T) {
	s := newStage(t, `
task t {
  param when: now or later = now
  param mode: run or debug = debug
  param push: auto or yes or no = no
  env STATE: true or false = false
  if when is now and mode is run {
    run act live ${push}
  } else if push is no {
    run act quiet ${push}
  }
  env STATE = true if push is yes else false
  if STATE is true {
    run act pushed
  }
}
`)
	for call, want := range map[string][]string{"t": {"quiet no"}, "t --mode=run --push=yes": {"live yes", "pushed"}, "t --when=later --push=auto": nil} {
		_, order := s.perform(0, nil, strings.Fields(call)...)
		expectOrder(t, order, want...)
	}
}

const twoSides = `
task choose {
  param live: yes or no = no
  env FAST: yes or no = no
  place = ""
  if live {
    place = "production"
  } else {
    place = "staging"
  }
  tool = "no-such"
  if FAST {
    tool = "act"
  } else {
    tool = "act"
  }
  run deploy to=${place}
  run ${tool} chosen
}

task inside {
  picked = run act pick
  run choice kind=${picked}
}

task nested {
  param live: yes or no = no
  place = ""
  for one in ["a"] {
    if one is "a" {
      if live {
        place = "production"
      } else {
        place = "staging"
      }
    }
    run deploy to=${place}
  }
}

function choice {
  param kind: text
  place = ""
  if kind is "live" {
    place = "production"
  } else {
    place = "staging"
  }
  run deploy to=${place}
}

function deploy {
  param to: staging or production
  run act ${to}
}
`

func TestAValueThatAnIfChangesIsUnknownIfNothingAnswersIt(t *testing.T) {
	s := newStage(t, twoSides)
	s.perform(0, nil, "--check")
	for call, want := range map[string][]string{
		"choose": {"staging", "chosen"}, "choose --live": {"production", "chosen"}, "nested --live": {"production"}, "inside": {"pick", "staging"},
	} {
		_, order := s.perform(0, nil, strings.Fields(call)...)
		expectOrder(t, order, want...)
	}
}

func TestCheckStillLooksAtAValueThatEndsWithItsSide(t *testing.T) {
	s := newStage(t, "task t {\n  param stop: yes or no = no\n  tool = \"no-such\"\n  if stop {\n    tool = \"act\"\n    fail \"stopped by ${tool}\"\n  }\n  run ${tool}\n}\n")
	output, _ := s.perform(2, nil, "--check")
	expectText(t, output, "no-such is not installed")
}

func TestCheckKnowsThatAnItemOfAListIsMissing(t *testing.T) {
	s := newStage(t, "task t {\n  param word: text\n  words = []\n  list words add word\n  for one in words {\n    run no-such ${one}\n  }\n}\n")
	output, _ := s.perform(0, nil, "--check")
	expectText(t, output, "warning: no-such is not installed")
}

func TestCheckTakesNoValueFromAStepThatMayNotRun(t *testing.T) {
	const use = "  run deploy to=${place}\n}\n\nfunction deploy {\n  param to: staging or production\n  run act ${to}\n}\n"
	for name, steps := range map[string]string{
		"on error":           "  place = \"staging\"\n  run act {\n    on error {\n      place = \"wrong\"\n    }\n  }\n",
		"block":              "  place = \"wrong\"\n  run act {\n    on error {\n      print \"goes on\"\n    }\n    place = \"staging\"\n  }\n",
		"for":                "  param all: list of text = []\n  place = \"wrong\"\n  for one in all {\n    place = one\n  }\n",
		"value of a call":    "  param to: text\n  place = \"wrong\"\n  place = to\n",
		"value with an else": "  param live: yes or no\n  place = \"wrong\"\n  place = \"production\" if live else \"staging\"\n",
	} {
		t.Run(name, func(t *testing.T) { newStage(t, "task t {\n"+steps+use).perform(0, nil, "--check") })
	}
}

func TestAMissingFolderIsNotTheFaultOfTheProgramInIt(t *testing.T) {
	s := newStage(t, `
task line {
  in "nofolder" run ./say x
}

task block {
  in "nofolder" {
    run ./say x
  }
}

task program {
  in "." run ./say x
}
`)
	for task, want := range map[string]string{
		"line": "error: the folder nofolder does not exist\n  Cause: line uses it\n", "block": "error: the folder nofolder does not exist\n",
		"program": "error: ./say does not exist\n",
	} {
		output, _ := s.perform(2, nil, task)
		expectText(t, output, want)
	}
}

func TestAListOfAChoiceThatGetsATextComparesItsItemsWithBoth(t *testing.T) {
	s := newStage(t, `
task t {
  param area: api or web
  areas = [area]
  list areas add "docs"
  for one in areas {
    if one is "docs" {
      run act text
    } else if one is api {
      run act option
    }
  }
}
`)
	_, order := s.perform(0, nil, "t", "--area=api")
	expectOrder(t, order, "option", "text")
}

func TestAVariableRefusesAChoiceWithOtherOptions(t *testing.T) {
	s := newStage(t, "env MODE: dev or prod = dev\n\ntask t {\n  param kind: a or b\n  run act first\n  MODE = kind\n  run act ${MODE}\n}\n")
	output, order := s.perform(2, nil, "t", "--kind=a")
	expectOrder(t, order)
	expectText(t, output, "tasks.dale:6:10  error: MODE is dev or prod, and kind is a or b\n")
	expectText(t, output, "  Cause: MODE accepts dev, prod\n")
}

func TestTheOutputOfACommandReachesAFolderInItsBlock(t *testing.T) {
	s := newStage(t, `
task t {
  run act first {
    on error {
      in "." {
        run act failed ${@output}
      }
    }
    in "." {
      run act worked ${@output}
    }
  }
}
`)
	for code, want := range map[int]string{0: "worked it", 1: "failed it"} {
		c := s.start("t")
		s.next().end(code, "it\n")
		last := s.next()
		expectOrder(t, []string{last.words}, want)
		last.end(0, "")
		s.expect(c, 0)
	}
}
