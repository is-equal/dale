package main

import (
	"strings"
	"testing"
)

// What stands next to a secret in a comparison can be the secret, on each side of the sign.
func TestAValueComparedWithASecretIsHiddenInBothOrders(t *testing.T) {
	s := newStage(t, "task a {\n  env PASS: secret\n  env KIND: text\n  if KIND is PASS {\n    run act x\n  }\n}\n"+
		"task b {\n  env PASS: secret\n  env KIND: text\n  if PASS is KIND {\n    run act x\n  }\n}\n", "PASS="+token, "KIND=written")
	for task, name := range map[string]string{"a": "KIND", "b": "PASS"} {
		output, _ := s.perform(0, nil, task)
		expectText(t, output, "1 step skipped: "+name+" ")
		expectText(t, output, map[string]string{"a": `is "***", not "${PASS}"`, "b": `is "${PASS}", not "***"`}[task])
		if strings.Contains(output, "written") {
			t.Errorf("the value beside the secret is in the output:\n%s", output)
		}
	}
}

func TestAFailWithAnEmptyTextSaysSo(t *testing.T) {
	output, _ := newStage(t, "task a {\n  m = \"\"\n  fail \"${m}\"\n}\n").perform(1, nil, "a")
	expectText(t, output, "error: fail has an empty text\n")
}

func TestAnUnknownOptionIsNeverShownAsAnOptionOfATask(t *testing.T) {
	const general = "Cause: the options of a task come after its name, as in dale TASK --dry-run\n"
	s := newStage(t, "task t {\n  run act\n}\n")
	for _, words := range [][]string{{"--jobs"}, {"--jobs", "4"}, {"--jobs=4", "t"}, {"-f", "x", "t"}} {
		output, order := s.perform(2, nil, words...)
		expectOrder(t, order)
		if strings.Contains(output, "TASK --jobs") || strings.Contains(output, "TASK --f") {
			t.Errorf("%q: the cause has an option that does not exist:\n%s", words, output)
		}
		if len(words) > 1 {
			expectText(t, output, general)
		}
	}
}

// --token= alone gives an error with no reason, so dale never suggests it for an empty secret.
func TestAnEmptySecretHasNoSuggestion(t *testing.T) {
	s := newStage(t, "task a {\n  param token: secret\n  param msg: text = \"\"\n  run act ${msg} {\n    stdin token\n  }\n}\n")
	for _, word := range []string{"token=", "-token=", "--tokn="} {
		output, _ := s.perform(2, nil, "a", word)
		expectText(t, output, "Next: write your value right after the =, as in --token=VALUE\n")
		if strings.Contains(output, "did you mean") {
			t.Errorf("%s has a suggestion:\n%s", word, output)
		}
	}
	output, _ := s.perform(2, nil, "a", "msg=")
	expectText(t, output, "did you mean: --msg=\n")
}
