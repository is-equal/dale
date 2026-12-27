package main

import (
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
