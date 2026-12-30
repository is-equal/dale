package main

import (
	"strings"
	"testing"
)

// Two names that only hold each other hold no text, so a default that is one of them has nothing to read.
func TestADefaultThatIsANameOfACircleGivesAnErrorAndNoCrash(t *testing.T) {
	for top, want := range map[string]string{"x = x\n": "x does not exist yet", "x = y\ny = x\n": "y does not exist yet"} {
		output, _ := newStage(t, top+"task a {\n  param p: yes or no = x\n  run act\n}\n").perform(2, nil, "--check")
		expectText(t, output, "tasks.dale:1:5  error: "+want+"\n")
	}
}

// docs/language.md, section 2.5 item 9: a new value of a name declared secret gives only the error of the secret, in each scope.
func TestANewWrittenValueOfASecretNameGivesOnlyTheErrorOfTheSecret(t *testing.T) {
	for _, file := range []string{
		"env T: secret\nfunction f {\n  param s: secret\n  s = `K3YVAL`\n  run act ${s}\n}\ntask a {\n  run f s=${T}\n}\n",
		"tok: secret = ``\ntok = `K3YVAL`\ntask a {\n  run act ${tok}\n}\n",
		"env TOK: secret\nenv TOK = `K3YVAL`\ntask a {\n  run act\n}\n",
		"task a {\n  x: secret = run act\n  x = 5\n  run act ${x}\n}\n",
	} {
		file = strings.ReplaceAll(file, "`", `"`)
		output, _ := newStage(t, file).perform(2, nil, "--check")
		if strings.Count(output, "error: ") != 1 || !strings.Contains(output, "error: a secret has no written value\n") {
			t.Errorf("want only the error of the secret:\n%s", output)
		}
		if strings.Contains(output, "K3YVAL") || strings.Contains(output, "= 5") {
			t.Errorf("the output shows the secret:\n%s", output)
		}
	}
}

// An empty text is no written secret, also with spaces around the =, so the call keeps its own error.
func TestAnEmptyTextOfASecretParamWithSpacesIsNoWrittenSecret(t *testing.T) {
	const f = "env T: secret\nfunction f {\n  param s: secret\n  run act ${s}\n}\n"
	for step, want := range map[string]string{
		"run f s = ``": "error: *** is not name=value\n",
	} {
		step, want = strings.ReplaceAll(step, "`", `"`), strings.ReplaceAll(want, "`", `"`)
		output, _ := newStage(t, f+"task a {\n  "+step+"\n}\n").perform(2, nil, "--check")
		expectText(t, output, want)
		if strings.Contains(output, "a secret has no written value") {
			t.Errorf("%s: the error is about a secret:\n%s", step, output)
		}
	}
}

// A file whose lines end only with a carriage return is one line, so an excerpt would show all of it, also a secret.
func TestAFileWithOnlyCarriageReturnsShowsNoLineOfIt(t *testing.T) {
	file := strings.ReplaceAll("tok: secret = run act\ntask a {\n  run act K3YVAL\n}\n", "\n", "\r")
	output, _ := newStage(t, file).perform(2, nil, "--check")
	expectText(t, output, "tasks.dale:1  error: an invisible character does not go here\n")
	if strings.Contains(output, "K3YVAL") {
		t.Errorf("the error shows the file:\n%s", output)
	}
}

// A text with an error after with leaves no piece in the tree, so the check of a written secret has nothing to read there.
func TestAPadWithoutItsTextGivesAnErrorAndNoCrash(t *testing.T) {
	for _, rest := range []string{"pad left 4", "pad left", "pad left 4 with", "pad left 4 woth \"0\""} {
		output, _ := newStage(t, "task a {\n  n = \"1\"\n  tag = text n "+rest+"\n  print \"${tag}\"\n}\n").perform(2, nil, "--check")
		expectText(t, output, "tasks.dale:3:")
	}
}
