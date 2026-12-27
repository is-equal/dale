package main

import (
	"testing"
)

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
