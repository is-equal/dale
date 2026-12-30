package main

import (
	"strings"
	"testing"
)

func TestAQuestionOverSeveralLinesHasItsWholeTextInThePlanAndNoSecret(t *testing.T) {
	s := newStage(t, `
task a {
  env TOKEN: secret
  day = run act day
  if (
    day is "mon" # not the end of the week
    and (TOKEN is "guest-pw"
      or day is not "fri")
  ) {
    run act go
  }
  kind = "x" if (day is "mon" and
    TOKEN is not "guest-pw") else "y"
  run act ${kind}
}
`, "TOKEN="+token)
	output, _ := s.perform(0, nil, "a", "--dry-run")
	expectText(t, output, `if day is "mon" and (TOKEN is *** or day is not "fri")`+"\n")
	expectText(t, output, `kind = "x" if day is "mon" and TOKEN is not *** else "y"`+"\n")
	if strings.Contains(output, "guest-pw") {
		t.Errorf("the plan has what the file compares with a secret:\n%s", output)
	}
	c := s.start("a")
	s.next().end(0, "mon\n")
	for _, want := range []string{"go", "x"} {
		r := s.next()
		expectOrder(t, []string{r.words}, want)
		r.end(0, "")
	}
	s.expect(c, 0)
}

func TestANameThatDependsOnAQuestionOfSeveralLinesSaysItsLine(t *testing.T) {
	output, _ := newStage(t, "task a {\n  param b: yes or no\n  param c: yes or no\n  if (b and\n    c) {\n    d = \"1\"\n  }\n  run act ${d}\n}\n").perform(2, nil, "--check")
	expectText(t, output, "d gets a value only if the answer of line 4 is yes")
}

func TestTheCommentAfterAQuestionInParenthesesStaysOutOfThePlan(t *testing.T) {
	for _, end := range []string{" # note\n  ", "  \n  ", "\n    # note\n  "} {
		file := "task a {\n  day = run act day\n  if (day is \"mon\" and day is not \"fri\"" + end + ") {\n    run act go\n  }\n}\n"
		output, _ := newStage(t, file).perform(0, nil, "a", "--dry-run")
		expectText(t, output, "if day is \"mon\" and day is not \"fri\"\n")
	}
}
