package main

import (
	"strings"
	"testing"
)

// A person writes what dale suggests, so a suggestion never does the opposite or something else.
func TestTheSuggestionOfAnOptionNeverDoesTheOpposite(t *testing.T) {
	s := newStage(t, "task a {\n  param push: yes or no = no\n  param notes: text = \"\"\n  run act ${push} ${notes}\n}\n")
	for option, want := range map[string]string{
		"--no-push": "did you mean: --push=no\n", "--nopush": "did you mean: --push=no\n", "--no-confirm": "", "--noconfirm": "",
		"--pus=no": "did you mean: --push=no\n", "--no-push=no": "", "--confrim=no": "", "--note=a b": "did you mean: " + inShell("--notes=a b") + "\n",
		"--pus": "did you mean: --push\n", "--note": "did you mean: --notes\n",
	} {
		output, _ := s.perform(2, nil, "a", option)
		name, _, _ := strings.Cut(option, "=")
		expectText(t, output, "a has no param "+name+"\n")
		if want == "" && strings.Contains(output, "did you mean") || !strings.Contains(output, want) {
			t.Errorf("%s: want the suggestion %q:\n%s", option, want, output)
		}
	}
}

func TestTheSuggestionOfANameNeverChangesAnotherValue(t *testing.T) {
	output, _ := newStage(t, "task a {\n  out_dir = \"build\"\n  outDir = \"src\"\n  run act ${outDir} ${out_dir}\n}\n").perform(2, nil, "--check")
	if strings.Contains(output, "did you mean: out_dir") {
		t.Errorf("the suggestion is the name of another value:\n%s", output)
	}
	output, _ = newStage(t, "task a {\n  output = \"build\"\n  if run act is \"\" {\n    run act\n  }\n  run act ${output}\n}\n").perform(2, nil, "--check")
	expectText(t, output, "my_output = run act")
}

// A line that dale cuts has no suggestion, because the person would run it without its end, such as --dry-run.
func TestASuggestionIsNeverCut(t *testing.T) {
	long := strings.Repeat("build/", 15)
	for file, want := range map[string]string{
		"task a {\n  run: act " + long + " --dry-run\n}\n":  "did you mean: run act " + long + " --dry-run\n",
		"task a {\n  run act \"" + long + "\n}\n":           "did you mean: \"" + long + "\"\n",
		"task a {\n  let x = \"" + long + "\"\n}\n":         "did you mean: x = \"" + long + "\"\n",
		"task a {\n  x = " + long + "\n  run act ${x}\n}\n": "error: ",
	} {
		output, _ := newStage(t, file).perform(2, nil, "--check")
		expectText(t, output, want)
		for line := range strings.Lines(output) {
			if strings.Contains(line, "did you mean") && strings.Contains(line, "…") {
				t.Errorf("the suggestion is cut:\n%s", output)
			}
		}
	}
}

// A value needs no space around its =, so only a name in capitals can be the variable of a command.
func TestAValueWithoutSpacesAroundItsSignIsRight(t *testing.T) {
	for _, line := range []string{"y=run act a b", "y=\"b\"", "y=x", "y=x if x is \"a\" else x", "y=text x contains \"a\""} {
		output, _ := newStage(t, "task a {\n  x = \"a\"\n  "+line+"\n  run act ${x} ${y}\n}\n").perform(0, nil, "--check")
		if strings.Contains(output, "error: ") {
			t.Errorf("%s has an error:\n%s", line, output)
		}
	}
	output, _ := newStage(t, "env MODE: text = \"a\"\ntask a {\n  MODE=run act\n  run act ${MODE}\n}\n").perform(0, nil, "--check")
	if strings.Contains(output, "error: ") {
		t.Errorf("MODE=run act has an error:\n%s", output)
	}
}

// A name that the block of a for creates ends with the block, also the second time and in a for inside another one.
func TestANameOfAForEndsWithEachBlock(t *testing.T) {
	const loop = "for i in [\"a\"] {\nout: secret = run act ${i}\nrun act ${out}\n}\n"
	list := "xs: list of secret = []\nfor out in xs {\nrun act ${out}\n}\n"
	for _, steps := range []string{list, loop + loop, "for j in [\"b\"] {\nrun act ${j}\n" + loop + "out = \"x\"\nrun act ${out}\n}\n"} {
		output, _ := newStage(t, "task a {\n"+steps+"out = \"done\"\nrun act ${out}\n}\n").perform(0, nil, "--check")
		if strings.Contains(output, "error: ") {
			t.Errorf("a right file has an error:\n%s", output)
		}
	}
}

func TestTheTwoLinesOfAChoiceKeepTheWholeStep(t *testing.T) {
	output, _ := newStage(t, "task a {\n  b = yes\n  l = [\"a\"]\n  list l add \"p\" if b else \"q\"\n  run act ${l...}\n}\n").perform(2, nil, "--check")
	expectText(t, output, "list l add result\n")
}

// The line that looks for the files goes above the run. In the place of the word, rm -rf would delete the whole folder.
func TestTheAdviceForAStarIsNeverALineInThePlaceOfAWord(t *testing.T) {
	folders := map[string]string{"src/*.o": `folder "src" glob "*.o"`, "*": `folder "." glob "*"`, "/tmp/a/**/*.log": `folder "/tmp/a" glob "**/*.log"`, "/*.log": `folder "/" glob "*.log"`}
	for word, want := range folders {
		output, _ := newStage(t, "task a {\n  run act "+word+"\n}\n").perform(2, nil, "--check")
		expectText(t, output, "Write files = "+want+" in the line above, and ${files...} here.")
		if strings.Contains(output, "did you mean") {
			t.Errorf("the advice goes in the place of the word:\n%s", output)
		}
	}
}

// The words of a run can hold what keeps it from doing harm, so the advice never shows the run without some of them.
func TestTheAdviceForAVariableOfTheTopNeverCutsARun(t *testing.T) {
	for line, want := range map[string]string{
		"env V = run act --no-publish": "Cause: to change it in this task, write the same line without env\n",
		"env V = \"b\"":                "Cause: to change it in this task, write V = \"b\"\n",
	} {
		output, _ := newStage(t, "env V: text = \"a\"\ntask a {\n  "+line+"\n  run act ${V}\n}\n").perform(2, nil, "--check")
		expectText(t, output, want)
	}
}

// The name of a function in quotes is a text, and a person who follows that advice gets the name and not the result.
func TestAFunctionWithoutRunIsNeverATextInTheAdvice(t *testing.T) {
	output, _ := newStage(t, "function who {\n  return \"ana\"\n}\ntask a {\n  v = who\n  run act ${v}\n}\n").perform(2, nil, "--check")
	expectText(t, output, "Cause: who is a function, and run calls it, as in result = run who\n")
	if strings.Contains(output, "did you mean") {
		t.Errorf("the advice is the name as a text:\n%s", output)
	}
}

// In the place of the whole line, the line of the variable alone would end the task without the program.
func TestTheAdviceForAVariableOfAProgramKeepsTheProgram(t *testing.T) {
	for _, line := range []string{"run MODE=fast act", "MODE=fast act"} {
		output, _ := newStage(t, "task a {\n  "+line+"\n}\n").perform(2, nil, "--check")
		expectText(t, output, "Cause: a variable of a program has its own line. Write env MODE = \"fast\" above, and then run with the program\n")
		if strings.Contains(output, "did you mean") {
			t.Errorf("the advice loses the program:\n%s", output)
		}
	}
	output, _ := newStage(t, "env TOKEN: secret\ntask a {\n  run MODE=fast act ${TOKEN}\n}\n").perform(2, nil, "--check")
	if strings.Contains(output, `"***"`) {
		t.Errorf("the advice has *** as a value to copy:\n%s", output)
	}
}

// The name in the advice can have a value that a line below still uses.
func TestTheAdviceForAStarNeverTakesANameOfTheTask(t *testing.T) {
	output, _ := newStage(t, "task a {\n  files = [\"old.log\"]\n  run act src/*.ts\n  run act ${files...}\n}\n").perform(2, nil, "--check")
	expectText(t, output, `Write my_files = folder "src" glob "*.ts" in the line above, and ${my_files...} here.`)
}

// Only secret or nil and secret or text look like a secret that can be missing.
func TestAChoiceCanHaveTheWordSecret(t *testing.T) {
	for _, choice := range []string{"json or secret", "secret or public", "text or json or secret", "dev or secret or nil"} {
		output, _ := newStage(t, "task a {\n  param kind: "+choice+" = secret\n  run act ${kind}\n}\n").perform(0, nil, "--check")
		if strings.Contains(output, "error: ") {
			t.Errorf("%s has an error:\n%s", choice, output)
		}
	}
}

func TestTheAdviceForQuietNeverLosesAPartOfTheLine(t *testing.T) {
	for _, line := range []string{`in "web" run quiet act`, "v = run quiet act\n  run act ${v}", "run quiet act {\n    timeout 5m\n  }"} {
		output, _ := newStage(t, "task a {\n  "+line+"\n}\n").perform(2, nil, "--check")
		expectText(t, output, "Cause: quiet comes before run, as in quiet run npm test\n")
		if strings.Contains(output, "did you mean") {
			t.Errorf("the advice loses a part of %s:\n%s", line, output)
		}
	}
}

func TestTheAdviceKeepsTheWordsAndTheNumbersOfThePerson(t *testing.T) {
	for line, want := range map[string]string{
		"make clean":                                      "did you mean: run make …\n",
		"make":                                            "did you mean: run make\n",
		"x = git tag\n  print x":                          "did you mean: run git …\n",
		"run act ${nam}":                                  "did you mean: ${name}\n",
		"run act a {\n    timeout 5 min\n  }":             "did you mean: 5m\n",
		"check run act {\n    timeout 5s\n  }":            "Cause: the program comes right here, as in run npm test or check npm test\n",
		"not file \"n\" exists {\n    run act\n  }":       "Cause: a question comes after if, as in if not ready {\n",
		"content = \"x\"\n  print @pipe\n  print content": "did you mean: my_content = @pipe\n",
		"Run: act x":                                      "A step has no : after its word\n",
	} {
		output, _ := newStage(t, "task a {\n  name = \"x\"\n  print name\n  "+line+"\n}\n").perform(2, nil, "--check")
		expectText(t, output, want)
	}
	for _, line := range []string{"print hello \\\n  world", "x = name-1\n  print x", "run ls ${folder \"d\" glob \"*\"...}", "cd {"} {
		output, _ := newStage(t, "task a {\n  name = \"x\"\n  print name\n  "+line+"\n}\n").perform(2, nil, "--check")
		for _, bad := range []string{"did you mean: \"hello", "did you mean: name\n", "no block is open here", "in \"{\""} {
			if strings.Contains(output, bad) {
				t.Errorf("%s:\n%s", line, output)
			}
		}
	}
}

func TestAnOptionWithTheNameSecretIsNoSecret(t *testing.T) {
	output, _ := newStage(t, "task a {\n  param m: secret or public = publc\n  run act ${m}\n}\n").perform(2, nil, "--check")
	expectText(t, output, "publc is not a value of param m")
	expectText(t, output, "did you mean: public\n")
}
