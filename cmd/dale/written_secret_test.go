package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// secretFunction has one param, of type secret, and gives a value, so that a capture of it is right.
const secretFunction = `function f {
  param token: secret
  run act ${token}
  return "ok"
}
`

// longToken has 70 characters, as a real token can have.
const longToken = "ghp_A1b2C3d4E5f6G7h8I9j0K1l2M3n4O5p6Q7r8S9t0U1v2W3x4Y5z6A7b8C9d0E1f2G3"

// The two texts of bad-default in internal/diagnostic/table.go.
var writtenSecretErrors = []string{"error: a secret has no written value\n", "error: a secret has no default\n"}

// expectOnlyWrittenSecret checks the rule of a file whose only wrong statement writes a secret and has a second
// error: the output shows no part of the secret, and only the error of the secret. today is the text of the second
// error, which the output has without the rule.
func expectOnlyWrittenSecret(t *testing.T, output string, hidden []string, today string) {
	t.Helper()
	for _, part := range hidden {
		if strings.Contains(output, part) {
			t.Errorf("the output shows %q of the secret:\n%s", part, output)
		}
	}
	secret := 0
	for _, text := range writtenSecretErrors {
		secret += strings.Count(output, text)
	}
	if all := strings.Count(output, "error: "); secret != 1 || all != 1 {
		t.Errorf("the output has %d errors and %d of the written secret, want only 1 of the secret:\n%s", all, secret, output)
	}
	expectLineNotShown(t, output)
	withoutNote := strings.ReplaceAll(output, lineNotShown, "")
	for _, other := range []string{today, "did you mean", "Next:"} {
		if strings.Contains(withoutNote, other) {
			t.Errorf("the output has %q beside the error of the secret:\n%s", other, output)
		}
	}
}

func TestWrittenSecretIsTheOnlyErrorOfItsStatementAlsoBeforeTheTypeCheck(t *testing.T) {
	const onError = ` on error { print "x" }`
	key := []string{"K3YVAL"}
	for name, one := range map[string]struct {
		file   string
		hidden []string
		today  string
	}{
		"a named param": {secretFunction + "task a {\n  run f token=\"K3YVAL\"" + onError + "\n}\n",
			key, "on error is outside a command"},
		"a named param with spaces around =": {secretFunction + "task a {\n  run f token = \"K3YVAL\"" + onError + "\n}\n",
			key, "on error is outside a command"},
		"a named param with a space after =": {secretFunction + "task a {\n  run f token= \"K3YVAL\"" + onError + "\n}\n",
			key, "on error is outside a command"},
		"the only param, by its place": {secretFunction + "task a {\n  run f \"K3YVAL\"" + onError + "\n}\n",
			key, "on error is outside a command"},
		"a param of a task in needs": {"task b {\n  param token: secret\n  run act ${token}\n}\ntask a {\n  needs b token=K3YVAL" + onError + "\n  run act\n}\n",
			key, "on is not expected here"},
		"a check with a timeout": {secretFunction + "task a {\n  check f token=\"K3YVAL\" on error {\n    timeout 5s\n  }\n}\n",
			key, "on error is outside a command"},
		"a capture": {secretFunction + "task a {\n  x = run f token=\"K3YVAL\"" + onError + "\n  print x\n}\n",
			key, "on error is outside a command"},
		"a value in single quotes": {secretFunction + "task a {\n  run f token='K3YVAL'" + onError + "\n}\n",
			key, "is not a quote in dale"},
		"a value without its closing quote": {secretFunction + "task a {\n  run f token=\"K3YVAL" + onError + "\n}\n",
			key, "has no closing"},
		"a value with escapes of $ and \\": {secretFunction + "task a {\n  run f token=\"Q7\\$Z9\\\\W8\"" + onError + "\n}\n",
			[]string{"Q7", "Z9", "W8"}, "on error is outside a command"},
		"a value with a $ that is not a variable": {secretFunction + "task a {\n  run f token=\"K3Y$VAL\"" + onError + "\n}\n",
			[]string{"K3Y", "VAL"}, "is not a value"},
		"a token of 70 characters": {secretFunction + "task a {\n  run f token=\"" + longToken + "\"" + onError + "\n}\n",
			[]string{longToken[:35], longToken[35:]}, "on error is outside a command"},
		"a function declared after its call": {"task a {\n  run f token=\"K3YVAL\"" + onError + "\n}\n" + secretFunction,
			key, "on error is outside a command"},
	} {
		t.Run(name, func(t *testing.T) {
			output, _ := newStage(t, one.file).perform(2, nil, "--check")
			expectOnlyWrittenSecret(t, output, one.hidden, one.today)
		})
	}
}

// The mask hides the value and not each letter of it, so the words of the other errors stay whole.
func TestWrittenSecretOfOneLetterLeavesTheWordsOfTheOtherErrorsWhole(t *testing.T) {
	const file = secretFunction + `task a {
  run f token="e" on error { print "x" }
}
task b {
  run act here on error { print "e" }
}
`
	output, _ := newStage(t, file).perform(2, nil, "--check")
	expectText(t, output, "error: a secret has no written value\n")
	expectText(t, output, `tasks.dale:10:16  error: on error is outside a command

    run act here on error { print "e" }
                 ^^^^^^^^
  Cause: open the { } of the command, and write on error { … } inside it
`)
}

func TestWrittenSecretOfOneLineLeavesTheErrorsOfOtherLinesAsToday(t *testing.T) {
	const file = secretFunction + `task a {
  run f token="0"
  run act 10 20 on error { print "x" }
}
`
	output, _ := newStage(t, file).perform(2, nil, "--check")
	expectText(t, output, "error: a secret has no written value\n")
	expectText(t, output, `tasks.dale:8:17  error: on error is outside a command

    run act 10 20 on error { print "x" }
                  ^^^^^^^^
  Cause: open the { } of the command, and write on error { … } inside it
`)
}

// The name of a callee can be wrong, so in a line with an error the name of any secret of the file counts. A right line
// with the text param of the same name shows its value.
func TestWrittenSecretParamHidesTheValuesOfTheSameNameOnlyInALineWithAnError(t *testing.T) {
	const file = secretFunction + `function g {
  param token: text
  run act ${token}
}
task a {
  run f token="K3YVAL" on error { print "x" }
}
task b {
  run g token="PLAIN1" on error { print "x" }
}
`
	output, _ := newStage(t, file).perform(2, nil, "--check")
	if strings.Contains(output, "K3YVAL") {
		t.Errorf("the output shows the secret:\n%s", output)
	}
	expectText(t, output, "error: a secret has no written value\n")
	expectText(t, output, "tasks.dale:14:24  error: on error is outside a command\n"+
		"  Cause: open the { } of the command, and write on error { … } inside it\n  "+lineNotShown+"\n")
	right := strings.NewReplacer("run f token=\"K3YVAL\" on error { print \"x\" }", "print \"x\"", " on error { print \"x\" }", "").Replace(file)
	output, _ = newStage(t, right).perform(0, nil, "b", "--dry-run")
	expectText(t, output, "PLAIN1")
}

// A file without a written secret keeps its own errors. A line that touches a secret is not shown, and has no suggestion.
func TestWrittenSecretRuleLeavesTheErrorsOfAFileWithoutAWrittenSecretAsToday(t *testing.T) {
	for name, one := range map[string]struct{ file, want string }{
		"a variable of a secret from itself in front of a program": {`env TOKEN: secret
task a {
  run TOKEN=${TOKEN} ./deploy
}
`, `File      1 problem

tasks.dale:3:7  error: *** is not a program
  Note: the line is not shown, because it names a secret
`},
		"an error in the block of a program that gives a secret": {`task a {
  token: secret = run act {
    on error {
      print 'x'
    }
  }
  run act ${token}
}
`, `File      1 problem

tasks.dale:4:13  error: ' is not a quote in dale

        print 'x'
              ^^^
  did you mean: "x"
`},
		"a text param in single quotes": {`function g {
  param token: text
  run act ${token}
}
task a {
  run g token='PLAIN1' on error { print "x" }
}
`, `File      1 problem

tasks.dale:6:15  error: ' is not a quote in dale

    run g token='PLAIN1' on error { print "x" }
                ^^^^^^^^
  did you mean: "PLAIN1"
`},
		"a text variable in front of a program": {`env TOKEN: text
task a {
  run TOKEN="PLAIN1" ./deploy
}
`, `File      1 problem

tasks.dale:3:7  error: TOKEN="PLAIN1" is not a program

    run TOKEN="PLAIN1" ./deploy
        ^^^^^^^^^^^^^^
  Cause: a variable of a program has its own line. Write env TOKEN = "PLAIN1" above, and then run with the program
`},
		"true and single quotes": {`task a {
  c = true
}
task b {
  run act 'x'
}
`, `File      2 problems

tasks.dale:2:7  error: true is not a value

    c = true
        ^^^^
  did you mean: yes

tasks.dale:5:11  error: ' is not a quote in dale

    run act 'x'
            ^^^
  did you mean: "x"
`},
	} {
		t.Run(name, func(t *testing.T) {
			output, _ := newStage(t, one.file).perform(2, nil, "--check")
			if output != one.want {
				t.Errorf("the output is\n%s\nwant\n%s", output, one.want)
			}
		})
	}
}

// twoParams has a text param before its secret one, so that a mistake can come before the secret in a call.
const twoParams = `function f {
  param msg: text = ""
  param token: secret
  run act ${token}
}
`

// q writes a file with ` in the place of each quote, so that the cases stay short.
func q(file string) string { return strings.ReplaceAll(file, "`", `"`) }

// The words of a call say which param each one goes to, so a written secret that dale read is the only error also beside another mistake:
// docs/language.md, section 2.5 item 9.
func TestWrittenSecretIsTheOnlyErrorOfItsStatementAlsoWhenItsEndIsNotClear(t *testing.T) {
	key, parts := []string{"K3YVAL"}, []string{"K3Y", "VAL"}
	for name, one := range map[string]struct {
		file   string
		hidden []string
		today  string
	}{
		"two words of a param":           {secretFunction + "task a {\n  run f token=K3Y VAL\n}\n", parts, "is not name=value"},
		"two texts joined by +":          {secretFunction + q("task a {\n  run f token=`K3Y` + `VAL`\n}\n"), parts, "is not name=value"},
		"a quote before the secret":      {twoParams + q("task a {\n  run f msg=it's token=`K3YVAL`\n}\n"), key, "is not a quote in dale"},
		"a quote before it in needs":     {q("task b {\n  param msg: text = ``\n  param token: secret\n  run act ${token}\n}\ntask a {\n  needs b msg=it's token=K3YVAL\n  run act\n}\n"), key, "is not a quote in dale"},
		"a | before the secret":          {twoParams + q("task a {\n  run f msg=a|b token=`K3YVAL`\n}\n"), key, "is not part of the language"},
		"a hidden sign before it":        {twoParams + q("task a {\n  run f msg=a"+string(rune(0xa0))+"b token=`K3YVAL`\n}\n"), key, "an invisible character"},
		"a lone backslash before it":     {twoParams + q("task a {\n  run f msg=a"+string(rune(92))+"b token=`K3YVAL`\n}\n"), key, "is not an escape"},
		"json on one line":               {q("task a {\n  x: secret = json { token = `K3YVAL` }\n  run act ${x}\n}\n"), key, "json comes in version"},
		"the item of a for over secrets": {q("task a {\n  xs: list of secret = []\n  for t in xs {\n    t = `K3YVAL`\n  }\n}\n"), key, "cannot change"},
		"two words for the only param":   {"function f {\n  param token: secret\n  run act ${token}\n}\ntask a {\n  run f K3Y VAL\n}\n", parts, "is not name=value"},
	} {
		t.Run(name, func(t *testing.T) {
			output, _ := newStage(t, one.file).perform(2, nil, "--check")
			expectOnlyWrittenSecret(t, output, one.hidden, one.today)
		})
	}
}

// A statement with an error of its own keeps that error, because "a secret has no written value" says nothing about it. Its
// values are hidden: docs/language.md, section 2.5 items 9 and 10.
func TestWrittenSecretOfAStatementWithAnErrorIsHiddenAndTheErrorStays(t *testing.T) {
	const onError = ` on error { print "x" }`
	key, parts := []string{"K3YVAL"}, []string{"K3Y", "VAL"}
	list := "task a {\n  xs: list of secret = []\n  %s\n  run act ${xs...}\n}\n"
	for name, one := range map[string]struct {
		file   string
		hidden []string
		own    string
	}{
		"a variable of a secret in front of a program": {"env TOKEN: secret\ntask a {\n  run TOKEN=\"K3YVAL\" ./deploy" + onError + "\n}\n",
			key, "is not a program"},
		"a name declared secret": {"task a {\n  x: secret = \"K3YVAL\"" + onError + "\n  run act ${x}\n}\n",
			key, "tasks.dale:2:24  error: on is not expected here"},
		"a new value of a secret name": {"task a {\n  x: secret = run act\n  x = \"K3YVAL\"" + onError + "\n  run act ${x}\n}\n",
			key, "tasks.dale:3:16  error: on is not expected here"},
		"a new value of a secret variable": {"env TOK: secret\ntask a {\n  env TOK = \"K3YVAL\"" + onError + "\n  run act\n}\n",
			key, "tasks.dale:3:22  error: on is not expected here"},
		"the default of a secret param": {"function f {\n  param t: secret = \"K3YVAL\"" + onError + "\n  run act ${t}\n}\ntask a {\n  run f\n}\n",
			key, "tasks.dale:2:30  error: on is not expected here"},
		"an item added to a list of secret": {"task a {\n  xs: list of secret = []\n  list xs add \"K3YVAL\"" + onError + "\n  run act ${xs...}\n}\n",
			key, "tasks.dale:3:24  error: on is not expected here"},
		"an item added to a list of secret without the word list": {"task a {\n  xs: list of secret = []\n  xs add \"K3YVAL\"" + onError + "\n  run act ${xs...}\n}\n",
			key, "tasks.dale:3:3  error: *** needs list before ***"},
		"an item of a list of secret in single quotes": {"task a {\n  xs: list of secret = [\"a\", 'K3YVAL']" + onError + "\n  run act ${xs...}\n}\n",
			key, "is not a quote in dale"},
		"a later line of a list of secret over several lines": {"task a {\n  xs: list of secret = [\n    \"a\",\n    \"K3YVAL\"" + onError + ",\n  ]\n  run act ${xs...}\n}\n",
			key, "tasks.dale:4:14  error: *** is not expected here"},
		"a choice": {"task a {\n  c = yes\n  x: secret = 'K3YVAL' if c else \"\"" + onError + "\n  run act ${x}\n}\n",
			key, "is not a quote in dale"},
		"two joined texts": {"task a {\n  x: secret = \"K3Y\" + \"V4L\"" + onError + "\n  run act ${x}\n}\n",
			[]string{"K3Y", "V4L"}, "tasks.dale:2:15  error: *** is not expected here"},
		"a text of three quotes whose line has a bad escape": {"task a {\n  x: secret = \"\"\"\n    K3YVAL \\q\n    \"\"\"\n  run act ${x}\n}\n",
			key, "is not an escape"},
		"two texts":                            {q("task a {\n  x: secret = `K3Y` `VAL`\n  run act ${x}\n}\n"), parts, "is not expected here"},
		"two texts of a default":               {q("function f {\n  param t: secret = `K3Y` `VAL`\n  run act ${t}\n}\ntask a {\n  run f\n}\n"), parts, "is not expected here"},
		"a * before the secret":                {twoParams + q("task a {\n  run f msg=*.txt token=`K3YVAL`\n}\n"), key, "does not work in run without quotes"},
		"a && before the secret":               {twoParams + q("task a {\n  run f msg=a && token=`K3YVAL`\n}\n"), key, "is not part of the language"},
		"default as a word":                    {q("function f {\n  param token: secret default `K3YVAL`\n  run act ${token}\n}\ntask a {\n  run f\n}\n"), key, "tasks.dale:2:23  error: default is not expected here"},
		"a default without =":                  {q("function f {\n  param token: secret `K3YVAL`\n  run act ${token}\n}\ntask a {\n  run f\n}\n"), key, "is not expected here"},
		"a name without =":                     {q("task a {\n  token: secret `K3YVAL`\n  run act ${token}\n}\n"), key, "is not expected here"},
		"let before a secret":                  {q("task a {\n  let token: secret = `K3YVAL`\n  run act\n}\n"), key, "tasks.dale:2:3  error: *** is not part of the language"},
		"a param at the top":                   {q("param token: secret = `K3YVAL`\ntask a {\n  run act\n}\n"), key, "tasks.dale:1:1  error: *** is not expected here"},
		"a param in a block":                   {q("task a {\n  if file `x` exists {\n    param token: secret = `K3YVAL`\n  }\n  run act\n}\n"), key, "tasks.dale:3:5  error: *** is not expected here"},
		"list append":                          {q(fmt.Sprintf(list, "list xs append `K3YVAL`")), key, "tasks.dale:3:11  error: *** is not an action of list"},
		"append without list":                  {q(fmt.Sprintf(list, "xs append `K3YVAL`")), key, "tasks.dale:3:3  error: *** is not a step"},
		"+= of a list":                         {q(fmt.Sprintf(list, "xs += [`K3YVAL`]")), key, "tasks.dale:3:6  error: *** is not part of the language"},
		"a text action of a written one":       {q("task a {\n  x: secret = text `K3YVAL` trim\n  run act ${x}\n}\n"), key, "is not expected here"},
		"a variable in single quotes":          {q("env TOK: secret\ntask a {\n  env TOK = 'K3YVAL'\n  run act\n}\n"), key, "is not a quote in dale"},
		"a name and then a text":               {q("task a {\n  a = `x`\n  t: secret = a `K3YVAL`\n  run act ${t}\n}\n"), key, "is not expected here"},
		"a text glued to a word":               {q("task a {\n  t: secret = K3Y`K3YVAL`\n  run act ${t}\n}\n"), key, "is not a value"},
		"a text after an action":               {q("task a {\n  a = `x`\n  t: secret = text a trim `K3YVAL`\n  run act ${t}\n}\n"), key, "is not expected here"},
		"a variable, a name and a text":        {q("env TOKEN: secret\ntask a {\n  a = `x`\n  env TOKEN = a `K3YVAL`\n  run act\n}\n"), key, "is not expected here"},
		"a new value, a name and a text":       {q("env TOKEN: secret\ntask a {\n  a = `x`\n  TOKEN = a `K3YVAL`\n  run act\n}\n"), key, "is not expected here"},
		"an item, a name and a text":           {q("task a {\n  a = `x`\n  xs: list of secret = []\n  list xs add a `K3YVAL`\n  run act ${xs...}\n}\n"), key, "is not expected here"},
		"a program without its run":            {"env RAW: secret\ntask a {\n  t: secret = fetch RAW\n  run act ${t}\n}\n", []string{"fetch"}, "a program needs run before its name"},
		"a form of a later version":            {"task a {\n  t: secret = response answer text\n  run act ${t}\n}\n", []string{"answer"}, "response comes in version"},
		"a word after a parenthesis":           {q("task a {\n  t: secret = (VALQ\n  run act ${t}\n}\n"), []string{"VALQ"}, "tasks.dale:2:15  error: *** is not expected here"},
		"a text after a name and a ${ }":       {q("task a {\n  a = `x`\n  t: secret = a ${a} `VALQ`\n  run act ${t}\n}\n"), []string{"VALQ"}, "is not expected here"},
		"a variable that is declared below it": {q("task a {\n  run TOKEN=`hunter2x` ./deploy\n  env TOKEN: secret\n}\n"), []string{"hunter2x"}, "is not a program"},
	} {
		t.Run(name, func(t *testing.T) {
			output, _ := newStage(t, one.file).perform(2, nil, "--check")
			expectNoWrittenSecret(t, output)
			expectOwnError(t, output, one.hidden, one.own)
		})
	}
}

// A name of a secret holds no text that an error of another statement can show.
func TestWrittenSecretAsTheDefaultOfAnotherParamAppearsInNoOtherError(t *testing.T) {
	output, _ := newStage(t, q("tok: secret = `K3YVAL`\ntask a {\n  param ci: yes or no = tok\n  run act\n}\n")).perform(2, nil, "--check")
	expectOnlyWrittenSecret(t, output, []string{"K3YVAL"}, "is not a value of")
}

// A warning of the statement of a secret could show its line too.
func TestWrittenSecretStatementHasNoWarning(t *testing.T) {
	output, _ := newStage(t, secretFunction+q("task a {\n  run f token=`K3YVAL` -- `~/x`\n}\n")).perform(2, nil, "--check")
	expectText(t, output, "error: a secret has no written value\n")
	if strings.Contains(output, "warning: ") || strings.Contains(output, "K3YVAL") {
		t.Errorf("the statement of the secret has a warning:\n%s", output)
	}
}

// A statement without another error has its error of the secret too when an error of another statement stops the check,
// because the parser decides each written secret.
func TestWrittenSecretOfEachCleanStatementHasItsErrorAlsoWhenTheCheckDoesNotRun(t *testing.T) {
	file := q(`env TOK: secret = ""
function f {
  param token: secret
  param fallback: secret = "K3YVAL"
  run act ${token} ${fallback}
}
task a {
  x: secret = "K3YVAL"
  x = "K3YVAL"
  env TOK = "K3YVAL"
  xs: list of secret = []
  list xs add "K3YVAL"
  run f token="K3YVAL"
  run act ${x} ${xs...}
}
task b {
  run act 'other'
}
`)
	output, _ := newStage(t, file).perform(2, nil, "--check")
	if got := strings.Count(output, "error: a secret has no written value\n") + strings.Count(output, "error: a secret has no default\n"); got != 6 {
		t.Errorf("%d errors of a secret, want one for each of the 6 statements:\n%s", got, output)
	}
	if strings.Contains(output, "K3YVAL") {
		t.Errorf("the output shows the secret:\n%s", output)
	}
}

// docs/language.md, section 2.5 item 9: a statement that names a secret, or a callee with a secret param, and has a written
// text, gives only the error of the secret. Which word calls a task
// or a function does not matter.
func TestWrittenSecretIsHiddenInEachStatementThatNamesASecretAndHasATextOrAnError(t *testing.T) {
	key := []string{"K3YVAL"}
	two := q("function f {\n  param a: text = ``\n  param token: secret\n  run act ${token}\n}\n")
	task := q("task b {\n  param token: secret\n  run act ${token}\n}\n")
	for name, one := range map[string]struct {
		file   string
		hidden []string
		today  string
	}{
		"two words by their place":        {two + q("task a {\n  run f `x` `K3YVAL`\n}\n"), key, "is not name=value"},
		"one word by its place":           {two + q("task a {\n  run f `K3YVAL`\n}\n"), key, "is not name=value"},
		"a named text, then a word":       {two + q("task a {\n  run f a=`x` `K3YVAL`\n}\n"), key, "is not name=value"},
		"a word, then a named text":       {two + q("task a {\n  run f `K3YVAL` a=`x`\n}\n"), key, "is not name=value"},
		"needs of a task":                 {task + q("task a {\n  needs b token=`K3YVAL`\n  run act\n}\n"), key, "is a task"},
		"needs of a function":             {secretFunction + q("task a {\n  needs f token=`K3YVAL`\n  run act\n}\n"), key, "is a function"},
		"a colon in the place of =":       {two + q("task a {\n  run f a=`x` token:`K3YVAL`\n}\n"), key, "is not name=value"},
		"a word after a named value":      {secretFunction + q("task a {\n  a = `x`\n  run f token=`${a}` `K3YVAL`\n  run act ${a}\n}\n"), key, "is not name=value"},
		"a variable with spaces around =": {q("env TOKEN: secret\ntask a {\n  run TOKEN =`K3YVAL` ./deploy\n}\n"), key, "is not a program"},
	} {
		t.Run(name, func(t *testing.T) {
			output, _ := newStage(t, one.file).perform(2, nil, "--check")
			expectOnlyWrittenSecret(t, output, one.hidden, one.today)
		})
	}
}

// The plan of a call never runs a file with a written secret, so it shows none either.
func TestWrittenSecretStopsADryRunOfATaskThatCallsAnotherOne(t *testing.T) {
	file := q("task b {\n  param token: secret\n  run act ${token}\n}\ntask deploy {\n  run b token=`K3YVAL`\n}\n")
	// run b starts the program b. With no program b, dale reads it as a call of the task, and shows no part of its line.
	output, _ := newStage(t, file).perform(2, nil, "deploy", "--dry-run")
	expectText(t, output, "error: *** is a task, not a program\n")
	expectValueHidden(t, output, []string{"K3YVAL"})
	if strings.Contains(output, "K3YVAL") {
		t.Errorf("the plan shows the secret:\n%s", output)
	}
}

// A ${ without its } is the name of a value, so the person gets its own error and not the one of a secret.
func TestWrittenSecretIsNoErrorForANameWithoutItsClosingBrace(t *testing.T) {
	output, _ := newStage(t, "env T: secret\n"+secretFunction+q("task a {\n  run f token=`${T`\n}\n")).perform(2, nil, "--check")
	expectText(t, output, "error: only a name goes inside ${ }\n")
	expectNoWrittenSecret(t, output)
}

// expectValueHidden checks the rule of a statement with an error that gives a written value to a secret: the output shows
// no part of the value, no line of the statement, and no suggestion or next step, which could copy it. The error is its own
// or the error of the secret, as docs/language.md, section 2.5 items 9 and 10 say.
func expectValueHidden(t *testing.T, output string, hidden []string) {
	t.Helper()
	for _, part := range hidden {
		if strings.Contains(output, part) {
			t.Errorf("the output shows %q of the secret:\n%s", part, output)
		}
	}
	expectLineNotShown(t, output)
	for _, other := range []string{"did you mean", "Next:"} {
		if strings.Contains(output, other) {
			t.Errorf("the output has %q beside a hidden value:\n%s", other, output)
		}
	}
}

// lineNotShown is the note of a problem whose statement touches a secret: docs/language.md, section 2.5.
const lineNotShown = "Note: the line is not shown, because it names a secret"

// expectLineNotShown checks that the output has a problem of a statement that touches a secret, and that each such problem
// has the note and no line of the file: no excerpt, no caret line, no suggestion and no next step.
func expectLineNotShown(t *testing.T, output string) {
	t.Helper()
	noted := 0
	for _, problem := range problemsOf(output) {
		if !strings.Contains(problem, lineNotShown) {
			continue
		}
		noted++
		// The excerpt comes after an empty line below the headline. Its lines start with 2 spaces at the top of the file.
		lines := slices.Collect(strings.Lines(problem))
		if len(lines) > 2 && strings.TrimSpace(lines[1]) == "" {
			t.Errorf("a problem without its line shows %q:\n%s", lines[2], output)
		}
		for _, line := range lines {
			if strings.HasPrefix(line, "    ") || strings.Contains(line, "did you mean") || strings.Contains(line, "Next:") {
				t.Errorf("a problem without its line shows %q:\n%s", line, output)
			}
		}
	}
	if noted == 0 {
		t.Errorf("no problem has the note %q:\n%s", lineNotShown, output)
	}
}

// problemsOf cuts the output of the check into its problems. Each one starts with its headline, as tasks.dale:3:7  error: …
func problemsOf(output string) []string {
	var problems []string
	for line := range strings.Lines(output) {
		isHeadline := !strings.HasPrefix(line, " ") && (strings.Contains(line, "  error: ") || strings.Contains(line, "  warning: "))
		if isHeadline || len(problems) == 0 {
			problems = append(problems, "")
		}
		problems[len(problems)-1] += line
	}
	return problems
}

// expectOwnError checks that a statement with an error keeps its own error, and that its line is not shown.
func expectOwnError(t *testing.T, output string, hidden []string, own string) {
	t.Helper()
	expectValueHidden(t, output, hidden)
	expectNoWrittenSecret(t, output)
	expectText(t, output, own)
}

func expectNoWrittenSecret(t *testing.T, output string) {
	t.Helper()
	for _, text := range writtenSecretErrors {
		if strings.Contains(output, text) {
			t.Errorf("the output has the error of a secret:\n%s", output)
		}
	}
}

// A statement that holds only names and ${ } writes no secret, so it keeps its own error, which shows no written value.
func TestWrittenSecretIsNoErrorOfAStatementWithOnlyNames(t *testing.T) {
	for name, one := range map[string]struct{ file, want string }{
		"a name with a typo in a text":  {q("env TOKEN: secret\ntask a {\n  api: secret = `Bearer ${TOKN}`\n  run act ${api}\n}\n"), "tasks.dale:3:25  error: *** does not exist\n"},
		"two names":                     {q("task a {\n  a = `x`\n  b = `y`\n  t: secret = a b\n  run act ${a} ${b} ${t}\n}\n"), "tasks.dale:4:17  error: *** is not expected here\n"},
		"a compared name":               {"env TOKEN: secret\n" + q("task a {\n  other = run act\n  if TOKEN is other && other {\n    run act\n  }\n}\n"), "tasks.dale:4:21  error: *** is not part of the language\n"},
		"a name and a text of a name":   {q("task a {\n  a = `x`\n  t: secret = a `${a}`\n  run act ${t}\n}\n"), "is not expected here"},
		"a param and a name in a spawn": {"env T: secret\n" + secretFunction + "task a {\n  spawn f token=${T}\n}\n", "error: spawn comes in version 0.2\n"},
	} {
		t.Run(name, func(t *testing.T) {
			output, _ := newStage(t, one.file).perform(2, nil, "--check")
			expectText(t, output, one.want)
			expectNoWrittenSecret(t, output)
			expectLineNotShown(t, output)
		})
	}
}

// A word that is not a known name can be the secret, also beside an error.
func TestWrittenSecretIsAWordThatIsNoKnownName(t *testing.T) {
	for name, file := range map[string]string{
		"a word after the value of the param": "env T: secret\n" + secretFunction + q("task a {\n  run f token=${T} extra\n}\n"),
	} {
		t.Run(name, func(t *testing.T) {
			output, _ := newStage(t, file).perform(2, nil, "--check")
			expectOnlyWrittenSecret(t, output, []string{"extra", "VALQ"}, "is not")
		})
	}
}

// A word that no line of the file gives a value is a word that the person wrote, so in the place of a secret it is the
// secret, wherever the statement is. A name of the file stays a name.
func TestWrittenSecretIsABareWordThatNoLineGivesAValue(t *testing.T) {
	word := []string{"hunter2x"}
	for name, file := range map[string]string{
		"a name":                   "task a {\n  t: secret = hunter2x\n  run act ${t}\n}\n",
		"a variable":               "env TOKEN: secret\ntask a {\n  env TOKEN = hunter2x\n  run act\n}\n",
		"a variable in a function": "env TOKEN: secret\nfunction f {\n  env TOKEN = hunter2x\n  run act\n}\ntask a {\n  run f\n}\n",
		"a name at the top":        "token: secret = hunter2x\ntask a {\n  run act ${token}\n}\n",
		"a new value":              q("task a {\n  t: secret = ``\n  t = hunter2x\n  run act ${t}\n}\n"),
		"an item that a list adds": "task a {\n  xs: list of secret = []\n  list xs add hunter2x\n  run act ${xs...}\n}\n",
		"the only item of a list":  "task a {\n  xs: list of secret = [hunter2x]\n  run act ${xs...}\n}\n",
		"what an action works on":  "task a {\n  t: secret = folder hunter2x exists\n  run act ${t}\n}\n",
		"a name in an on error":    "task a {\n  run act {\n    on error {\n      t: secret = hunter2x\n      run act ${t}\n    }\n  }\n}\n",
		"a name in a for":          q("task a {\n  for item in [`a`] {\n    t: secret = hunter2x\n    run act ${t} ${item}\n  }\n}\n"),
	} {
		t.Run(name, func(t *testing.T) {
			output, _ := newStage(t, file).perform(2, nil, "--check")
			expectOnlyWrittenSecret(t, output, word, "needs quotes")
		})
	}
	output, _ := newStage(t, "task a {\n  other = run act\n  t: secret = other\n  run act ${t}\n}\n").perform(0, nil, "--check")
	expectNoWrittenSecret(t, output)
}

// A form with an error leaves the value uncertain, so its texts are the secret too.
func TestWrittenSecretIsInAFormThatIsWrong(t *testing.T) {
	file := q("task a {\n  t: secret = now `K3YVAL`\n  run act ${t}\n}\n")
	output, _ := newStage(t, file).perform(2, nil, "--check")
	expectOnlyWrittenSecret(t, output, []string{"K3YVAL"}, "comes in version")
}

// The parser reads the whole tree of a form of a later version, so an argument of it is no written secret, and the form
// keeps its own error. Its line touches a secret, so it is not shown: docs/language.md, section 2.5.
func TestWrittenSecretIsNoArgumentOfAFormOfALaterVersion(t *testing.T) {
	for name, value := range map[string]string{
		"a split of 0.2":      "text x split `K3YVAL`",
		"a find":              "text x find `K3YVAL`",
		"a join":              "list xs join `K3YVAL`",
		"a bump with a label": "version v bump major with `K3YVAL`",
		"a sha256 of 0.2":     "file `K3YVAL` sha256",
		"a program of 0.3":    "program `K3YVAL` path default nil",
	} {
		t.Run(name, func(t *testing.T) {
			file := q("task a {\n  x = `a`\n  xs = [`a`]\n  v = `1.0.0`\n  t: secret = " + value + "\n  run act ${t} ${x} ${xs...} ${v}\n}\n")
			output, _ := newStage(t, file).perform(2, nil, "--check")
			expectNoWrittenSecret(t, output)
			expectText(t, output, "comes in version")
			expectValueHidden(t, output, []string{"K3YVAL"})
		})
	}
}

// dale passes the variables of a task to the functions that it calls, so a variable that one of them declares secret is a
// secret in the task too. A variable that gets a name or an output keeps its line.
func TestWrittenSecretIsAVariableThatACalledFunctionDeclaresSecret(t *testing.T) {
	const f = "function f {\n  env TOKEN: secret\n  run act\n}\nfunction g {\n  run f\n}\n"
	for name, call := range map[string]string{"a function": "run f", "a function through another one": "run g"} {
		t.Run(name, func(t *testing.T) {
			output, _ := newStage(t, f+q("task a {\n  env TOKEN = `K3YVAL`\n  "+call+"\n}\n")).perform(2, nil, "--check")
			expectOnlyWrittenSecret(t, output, []string{"K3YVAL"}, "did you mean")
		})
	}
	// The secret of the function wins over the type of the task.
	output, _ := newStage(t, f+q("task a {\n  env TOKEN: text = `K3YVAL`\n  run f\n}\n")).perform(2, nil, "--check")
	expectOnlyWrittenSecret(t, output, []string{"K3YVAL"}, "did you mean")
	output, _ = newStage(t, f+q("task a {\n  env TOKEN: text = ``\n  TOKEN = `K3YVAL`\n  run f\n}\n")).perform(2, nil, "--check")
	expectOnlyWrittenSecret(t, output, []string{"K3YVAL"}, "did you mean")
	// A variable of the top goes to each task, so the one that a task declares secret has no written value there.
	output, _ = newStage(t, q("env TOKEN = `K3YVAL`\ntask a {\n  env TOKEN: secret\n  run act\n}\n")).perform(2, nil, "--check")
	expectText(t, output, "tasks.dale:1:13  error: a secret has no written value\n")
	expectValueHidden(t, output, []string{"K3YVAL"})
	output, _ = newStage(t, f+"task a {\n  env TOKEN = run act\n  run f\n}\n").perform(0, nil, "--check")
	expectNoWrittenSecret(t, output)
}

// A name as the default of a secret writes no secret, so the error tells what the only default is, and not that the file
// keeps a secret.
func TestWrittenSecretIsNoNameAsTheDefault(t *testing.T) {
	output, _ := newStage(t, "env GH: text\ntask a {\n  param token: secret = GH\n  run act ${token}\n}\n").perform(2, nil, "--check")
	expectText(t, output, "tasks.dale:3:25  error: the only default of a secret is \"\"\n")
	expectNoWrittenSecret(t, output)
	expectLineNotShown(t, output)
	if strings.Contains(output, "it would keep the secret") {
		t.Errorf("the error says that the file keeps a secret:\n%s", output)
	}
}

// docs/language.md, section 2.5 item 9: a path or a search word of an action that reads or computes the value is no value.
func TestWrittenSecretIsNoArgumentOfAnActionThatReadsTheValue(t *testing.T) {
	for _, value := range []string{"file `token.txt` read", "text x contains `token`"} {
		output, _ := newStage(t, q("task a {\n  x = `a`\n  t: secret = "+value+"\n  run act ${t} ${x}\n}\n")).perform(0, nil, "--check")
		expectNoWrittenSecret(t, output)
	}
}

// loginFunction has a secret param and two text params, for the calls of the shapes below.
const loginFunction = "function login {\n  param token: secret\n  param other: text = \"\"\n  param b: text = \"\"\n  run act ${token}\n}\n"

// A statement with an error that the parser did not read shows no part of its line when it gives a value to a secret, in
// each shape of a mistake: docs/language.md, section 2.5 item 10.
func TestWrittenSecretIsHiddenInEachStatementWithAnErrorThatNamesASecret(t *testing.T) {
	const env = "env TOKEN: secret\n"
	hidden := []string{"hunter2x", "4242", "zz9q"}
	for name, file := range map[string]string{
		"a compared bare word":         env + "task a {\n  if TOKEN is hunter2x {\n    run act\n  }\n}\n",
		"a compared text and an error": env + "task a {\n  if TOKEN is \"hunter2x\" and nope {\n    run act\n  }\n}\n",
		"a text that it contains":      env + "task a {\n  if TOKEN contains \"hunter2x\" {\n    run act\n  }\n}\n",
		"a text before it":             env + "task a {\n  if \"hunter2x\" is TOKEN {\n    run act\n  }\n}\n",
		"three questions":              env + "task a {\n  if TOKEN is \"hunter2x\" and TOKEN is \"a\" or TOKEN is \"b\" {\n    run act\n  }\n}\n",
		"an if that is not closed":     env + "task a {\n  if TOKEN is \"hunter2x\" {\n    run act\n}\n",
		"==":                           env + "task a {\n  if TOKEN == \"hunter2x\" {\n    run act\n  }\n}\n",
		"a number":                     env + "task a {\n  if TOKEN is 4242 {\n    run act\n  }\n}\n",
		"a ) inside the value":         env + "task a {\n  if TOKEN is hunter2x)zz9qzz {\n    run act\n  }\n}\n",
		"a sign that cuts the value":   env + "task a {\n  if TOKEN < 4242,hunter2x {\n    run act\n  }\n}\n",
		"a number after >":             env + "task a {\n  if TOKEN > 4242 {\n    run act\n  }\n}\n",
		"a bare word after <":          env + "task a {\n  if TOKEN < hunter2x {\n    run act\n  }\n}\n",
		"a bare word before >=":        env + "task a {\n  if hunter2x >= TOKEN {\n    run act\n  }\n}\n",
		"while":                        env + "task a {\n  while TOKEN is \"hunter2x\" {\n    run act\n  }\n}\n",
		"a name before the text":       env + "task a {\n  a = run act\n  if TOKEN is ${a} or TOKEN is \"hunter2x\" and nope {\n    run act\n  }\n}\n",
		"a text on the next line":      env + "task a {\n  if TOKEN is 'x' \\\n    or TOKEN is \"hunter2x\" {\n    run act\n  }\n}\n",
		"a no-break space in the type": "task a {\n  t:\u00a0secret = \"hunter2x\"\n  run act ${t}\n}\n",
		"a no-break space first":       "task a {\n  \u00a0t: secret = \"hunter2x\"\n  run act ${t}\n}\n",
		"a zero-width space":           "task a {\n  t:\u200bsecret = \"hunter2x\"\n  run act ${t}\n}\n",
		"a vertical tab":               "task a {\n  t:\x0bsecret = \"hunter2x\"\n  run act ${t}\n}\n",
		"a form feed":                  "task a {\n  t:\x0csecret = \"hunter2x\"\n  run act ${t}\n}\n",
		"a control character first":    "task a {\n  \x01t: secret = \"hunter2x\"\n  run act ${t}\n}\n",
		"a variable":                   "task a {\n  env TOKEN:\u00a0secret = \"hunter2x\"\n  run act\n}\n",
		"a param":                      "function f {\n  param token:\u00a0secret = \"hunter2x\"\n  run act ${token}\n}\ntask a {\n  run f\n}\n",
		"a space after run":            loginFunction + "task a {\n  run\u00a0login token=\"hunter2x\"\n}\n",
		"a space after the callee":     loginFunction + "task a {\n  run login\u00a0token=\"hunter2x\"\n}\n",
		"a space before a variable":    env + "task a {\n  \u200bTOKEN = \"hunter2x\"\n  run act\n}\n",
		"a $ before the name":          "task a {\n  $t: secret = \"hunter2x\"\n  run act\n}\n",
		"a ` before the name":          "task a {\n  `t: secret = \"hunter2x\"\n  run act\n}\n",
		"no name":                      "task a {\n  : secret = \"hunter2x\"\n  run act\n}\n",
		"a [ before the name":          env + "task a {\n  [t: secret = \"x\" if TOKEN is \"a\" else \"hunter2x\"\n  run act\n}\n",
		"a \\ before the param":        "function f {\n  param \\token: secret = \"hunter2x\"\n  run act\n}\ntask a {\n  run f\n}\n",
		"a word by its place first":    loginFunction + "task a {\n  run login \"zz9q\" other=\"hunter2x\"\n}\n",
		"a word and a named value":     loginFunction + "task a {\n  run login a b=\"hunter2x\"\n}\n",
		"two named values":             loginFunction + "task a {\n  run login token=\"zz9q\" other=\"hunter2x\"\n}\n",
		"needs with a word first":      loginFunction + "task a {\n  needs login zz9q other=\"hunter2x\"\n  run act\n}\n",
		"a tab in the name":            loginFunction + "task a {\n  run login to\tken=\"hunter2x\"\n}\n",
		"a word after --":              loginFunction + "task a {\n  run login -- hunter2x\n}\n",
	} {
		t.Run(name, func(t *testing.T) {
			output, _ := newStage(t, file).perform(2, nil, "--check")
			expectValueHidden(t, output, hidden)
		})
	}
	output, _ := newStage(t, env+"task a {\n  if TOKEN is \"x\" {\n    run act\n  }\n}\n").perform(0, nil, "--check")
	expectNoWrittenSecret(t, output)
}

// A name of the file as the default of a secret is no written value, so its own errors stay.
func TestWrittenSecretIsNoNameOfTheTaskAsTheDefault(t *testing.T) {
	for file, want := range map[string]string{
		"task a {\n  env GH: text\n  param token: secret = GH\n  run act ${token}\n}\n": "error: the only default of a secret is \"\"\n",
		"task a {\n  param token: secret = GH\n  env GH: text\n  run act ${token}\n}\n": "error: *** does not exist yet\n",
	} {
		output, _ := newStage(t, file).perform(2, nil, "--check")
		expectText(t, output, want)
		expectNoWrittenSecret(t, output)
	}
}

// A value of a secret is hidden also after a {, in a list, in a question, in a call and in front of a program.
func TestWrittenSecretIsHiddenInEachPlaceOfAStatementWithAnError(t *testing.T) {
	const top = "env T: secret\n"
	const b = "task b {\n  param u: text = \"\"\n  param token: secret\n  run act ${token}\n}\n"
	const called = "function f {\n  env TOKEN: secret\n  print \"x\"\n}\n"
	for name, file := range map[string]string{
		"a { before the text":                 "task a {\n  t: secret = { \"hunter2x\" }\n  run act ${t}\n}\n",
		"a { glued to the text":               "task a {\n  t: secret = {\"hunter2x\"\n  run act ${t}\n}\n",
		"a { and a word":                      "task a {\n  t: secret = { hunter2x\n  run act ${t}\n}\n",
		"a { in a default":                    "function f {\n  param token: secret = { \"hunter2x\" }\n  run act ${token}\n}\ntask a {\n  run f\n}\n",
		"a { in a variable of the top":        "env T: secret = {\"hunter2x\"}\ntask a {\n  run act\n}\n",
		"a { in a new value":                  "task a {\n  t: secret = \"\"\n  t = { \"hunter2x\" }\n  run act ${t}\n}\n",
		"a { in a variable":                   top + "task a {\n  env T = { \"hunter2x\" }\n  run act\n}\n",
		"a { in a list":                       "task a {\n  t: list of secret = [{ \"hunter2x\" }]\n  run act ${t...}\n}\n",
		"a { in a question":                   "task a {\n  t: secret = run act\n  if t is { \"hunter2x\" } {\n    run act\n  }\n}\n",
		"a { after a text":                    "task a {\n  t: secret = \"\" { \"hunter2x\"\n  run act ${t}\n}\n",
		"a { after json":                      "task a {\n  t: secret = json { \"hunter2x\"\n  run act ${t}\n}\n",
		"a { after a callee":                  loginFunction + "task a {\n  run login { \"hunter2x\"\n}\n",
		"a word after a read in needs":        b + "task a {\n  t: secret = run act\n  needs b u=\"${t}\" hunter2x\n  run act\n}\n",
		"a word after a read in a call":       b + "task a {\n  t: secret = run act\n  run b \"${t}\" hunter2x\n}\n",
		"a param without its colon":           "function f {\n  param token secret = \"hunter2x\"\n  run act\n}\ntask a {\n  run f\n}\n",
		"a variable without its colon":        "task a {\n  env TOKEN secret = \"hunter2x\"\n  run act\n}\n",
		"a name without its colon":            "task a {\n  token secret = \"hunter2x\"\n  run act\n}\n",
		"the type after the =":                "task a {\n  token: = secret \"hunter2x\"\n  run act\n}\n",
		"a variable of a called function":     called + "task a {\n  run f TOKEN=\"hunter2x\"\n}\n",
		"a variable of a needed task":         "task t {\n  env TOKEN: secret\n  print \"x\"\n}\ntask a {\n  needs t TOKEN=\"hunter2x\"\n}\n",
		"a top variable for a task":           "env TOKEN = 'hunter2x'\ntask t {\n  env TOKEN: secret\n  print \"x\"\n}\n",
		"a top variable for a function":       called + "env TOKEN = \"hunter2x\"\ntask a {\n  run f\n}\n",
		"a variable of a task in a run":       "task t {\n  env TOKEN: secret\n  print \"x\"\n}\ntask a {\n  run t TOKEN=\"hunter2x\"\n}\n",
		"a value with the name of one":        called + "task a {\n  TOKEN = \"hunter2x\"\n  run f\n}\n",
		"a value before a spaced =":           top + "task a {\n  if T is hunter2x = {\n    print \"y\"\n  }\n}\n",
		"a block after a value of a variable": "env TOKEN: secret\ntask a {\n  auth: secret = \"Bearer ${TOKEN}\" on error { print \"hunter2x\" }\n  run act ${auth}\n}\n",
		"a call in a block after a call":      "env T: secret\n" + secretFunction + "task a {\n  run f token=${T} on error { run f token=\"hunter2x\" }\n}\n",
		"a variable in a run with a {":        top + "task a {\n  run act T=hunter2x {\n}\n",
		"a secret in a block of one line":     "task a {\n  if x { t: secret = \"hunter2x\" }\n  run act\n}\n",
	} {
		t.Run(name, func(t *testing.T) {
			output, _ := newStage(t, file).perform(2, nil, "--check")
			expectValueHidden(t, output, []string{"hunter2x"})
		})
	}
	// A file without a secret, and a question about one with no error, keep their lines.
	output, _ := newStage(t, "task a {\n  print hunter2x 'x'\n}\n").perform(2, nil, "--check")
	expectNoWrittenSecret(t, output)
	output, _ = newStage(t, top+"task a {\n  if T is \"hunter2x\" {\n    run act\n  }\n}\n").perform(0, nil, "--check")
	expectNoWrittenSecret(t, output)
	// A form of a later version beside a secret keeps its error, and its line is not shown.
	output, _ = newStage(t, top+"task a {\n  request POST T {\n    body \"x\"\n  }\n}\n").perform(2, nil, "--check")
	expectNoWrittenSecret(t, output)
	expectText(t, output, "error: request comes in version 0.3\n")
	expectLineNotShown(t, output)
}

// Shapes that a generator of mistakes found: a sign glued to the name, a word in the type, and a
// variable of a called function.
func TestWrittenSecretIsHiddenWhenASignTouchesTheMention(t *testing.T) {
	const top = "env T: secret\n"
	const called = "function g {\n  env TOKEN: secret\n  print \"x\"\n}\n"
	for name, file := range map[string]string{
		"an @ before the variable":         top + "task a {\n  env @T = \"hunter2x\"\n  run ls\n}\n",
		"an @ before the param":            "task a {\n  param token: secret\n  if @token is \"hunter2x\" {\n    print \"y\"\n  }\n}\n",
		"an @ before the type":             "task a {\n  t: @secret = \"\" if @system is macos else hunter2x\n  print t\n}\n",
		"a run before the type":            "task a {\n  param tok run en: secret = hunter2x\n  print \"x\"\n}\n",
		"a run in the type of a param":     "task a {\n  param token: run secret = hunter2x\n  print \"x\"\n}\n",
		"an = glued to a word in the type": "task a {\n  param token: run secret token= = hunter2x\n  print \"x\"\n}\n",
		"a sign before the value":          "task a {\n  param token: run secret = !hunter2x\n  print \"x\"\n}\n",
		"a run in the type of a name":      "task a {\n  x: run secret = hunter2x\n  print \"x\"\n}\n",
		"a space after the = in run":       top + "task a {\n  run T= hunter2x ls\n}\n",
		"a tab after the = in run":         top + "task a {\n  run T=\thunter2x ls\n}\n",
		"a variable that g declares":       called + "task a {\n  run g TOKEN=\"hunter2x\"\n}\n",
	} {
		t.Run(name, func(t *testing.T) {
			output, _ := newStage(t, file).perform(2, nil, "--check")
			expectValueHidden(t, output, []string{"hunter2x"})
		})
	}
	// A program whose name starts with the name of a secret gives no value to it.
	output, _ := newStage(t, top+"task a {\n  run T.sh\n}\n").perform(2, nil, "--check")
	expectNoWrittenSecret(t, output)
	expectText(t, output, "T.sh is not installed")
	output, _ = newStage(t, secretFunction+"task a {\n  run f.sh\n}\n").perform(2, nil, "--check")
	expectNoWrittenSecret(t, output)
	expectText(t, output, "f.sh is not installed")
	// A word of a path that is the name of a task with a secret touches that secret, so the line is not shown.
	output, _ = newStage(t, secretFunction+"task a {\n  run f/ token=x\n}\n").perform(2, nil, "--check")
	expectNoWrittenSecret(t, output)
	expectText(t, output, "f/ does not exist")
	output, _ = newStage(t, secretFunction+"task a {\n  run f.sh \"prod\"\n}\n").perform(2, nil, "--check")
	expectNoWrittenSecret(t, output)
	expectText(t, output, "f.sh is not installed")
	output, _ = newStage(t, "task deploy {\n  env TOKEN: secret\n  print \"x\"\n}\ntask a {\n  run ./scripts/deploy.sh --env \"prod\" 'x'\n}\n").perform(2, nil, "--check")
	expectNoWrittenSecret(t, output)
	expectLineNotShown(t, output)
	// After a program, NAME= is a word of the program.
	output, _ = newStage(t, top+"task a {\n  run ./x T= hunter2x\n}\n").perform(2, nil, "--check")
	expectNoWrittenSecret(t, output)
	// The value of a secret from a program keeps the error of its statement.
	output, _ = newStage(t, "task a {\n  t: secret = run act hunter2x ${nope}\n  print \"x\"\n}\n").perform(2, nil, "--check")
	expectNoWrittenSecret(t, output)
	// The name of a task in a text is no call.
	output, _ = newStage(t, "task invoice {\n  env API_TOKEN: secret\n  print \"build/invoice.pdf\" 'x'\n}\n").perform(2, nil, "--check")
	expectNoWrittenSecret(t, output)
	// A name that the block of a for creates does not exist after it, so the same name below is another one.
	output, _ = newStage(t, "task a {\n  for name in [\"a\", \"b\"] {\n    out: secret = run act ${name}\n    run act ${out}\n  }\n  out = \"done\"\n  print out\n}\n").perform(0, nil, "--check")
	expectNoWrittenSecret(t, output)
	// The first word of a run is a program, also with the name of a secret in its path. A value of a param of the callee goes
	// to that param, and not to the variable of the same name that another function declares secret.
	for file, code := range map[string]int{
		"task a {\n  param token: secret\n  run \"./token/deploy.sh\" ${token}\n}\n":                                                                                             2, // it does not exist
		"task a {\n  param token: secret\n  run ./token/\"deploy prod.sh\" ${token}\n}\n":                                                                                        2,
		"function g {\n  env npm_token: secret\n  run act\n}\nfunction f {\n  param npm_token: text\n  run g\n  run act ${npm_token}\n}\ntask a {\n  run f npm_token=\"x\"\n}\n": 0,
	} {
		output, _ := newStage(t, file).perform(code, nil, "--check")
		expectNoWrittenSecret(t, output)
	}
}

// In a statement with an error that touches a secret, dale shows no part of the line, because it does not guess which
// word goes to the secret. The error keeps its place and the words of dale: docs/language.md, section 2.5.
func TestABrokenLineThatTouchesASecretShowsNoPartOfIt(t *testing.T) {
	const file = "env T: secret\nfunction f {\n  param token: secret\n  param mode: text = \"m\"\n  run act ${token}\n}\n" +
		"task b {\n  param token: secret\n  print \"b\"\n}\ntask c {\n  env OTHER: secret\n  run act ${OTHER}\n}\ntask a {\n  "
	for name, one := range map[string]struct{ line, own string }{
		"a step word with a typo":                     {`rn f token="hunter2x"`, "tasks.dale:16:3  error: *** is not a step\n"},
		"the name of a secret":                        {`if T is hunter2x { print "a" }`, "error: "},
		"a task with a secret param":                  {`needs b, b token=hunter2x`, "error: "},
		"a callee with a typo":                        {`needs bb token=hunter2x`, "error: "},
		"the type word":                               {`t: secret = hunter2x more`, "error: "},
		"a function with a secret param":              {`f mode=vis`, "tasks.dale:16:3  error: *** is not a step\n"},
		"a read inside a text":                        {`rn "Bearer ${T} hunter2x"`, "tasks.dale:16:3  error: *** is not a step\n"},
		"a comparison over two lines":                 {"if (T is \"a\" or\n      \"hunter2x\") {\n    run act\n  }", "tasks.dale:17:7  error: *** is not a question\n"},
		"a text in three quotes":                      {"t: secret = \"\"\"\n    run hunter2x ${urll}\n    \"\"\"\n  run act ${t}", "tasks.dale:17:18  error: *** does not exist\n"},
		"a value in the line below":                   {"t: secret =\n  \"hunter2x\" 5", "error: "},
		"a type inside three quotes":                  {"token: \"\"\"secret\n    hunter2x\n    \"\"\"", "error: "},
		"a - before the name":                         {`-T = "hunter2x"`, "tasks.dale:16:3  error: *** is not expected here\n"},
		"a field of a json":                           {"x: secret = json {\n      api_key: \"hunter2x\"\n    }", "error: : does not go here\n"},
		"a value in another alphabet":                 {"t: secret = \u043f\u0430\u0440hunter2x\u043e\u043b\u044c", "is not expected here\n"},
		"a sign that has a word of dale":              {`if T = "a" {`, "error: = in a question is not part of the language\n"},
		"a part that is missing":                      {`t: secret = "value" if T else`, "error: the value is missing\n"},
		"a name with an accent":                       {"caf\u00e9: secret = \"name\"", "tasks.dale:16:3  error: *** cannot be a name\n"},
		"a \\ too many at the end of a line":          {"run f \\\\\n      token=\"hunter2x\"", "is not an escape\n"},
		"a { in a joined command":                     {"run act ${T} \\\n      -d { \\\n      -u admin:hunter2x", "tasks.dale:17:10  error: { is not expected here\n"},
		"a ${ without its }":                          {"run f token=${hunter2x", "error: only a name goes inside ${ }\n"},
		"a word of a question in the line below":      {"if T\n    is hunter2x {\n    run act\n  }", "error: "},
		"a form of json that reads":                   {`t: secret = json read "a.json"`, "error: json comes in version 0.3\n"},
		"digits of another alphabet":                  {"t: secret = \u0664\u0662\u0664\u0662", "error: "},
		"letters with marks":                          {"t: secret = \u092a\u093e\u0938\u0935\u0930\u094d\u0921", "error: "},
		"a version in the message":                    {"if T is \"2\" and @home is \"x\" {\n    run act\n  }", "tasks.dale:16:19  error: @home comes in version 0.2\n"},
		"a command without its \\":                    {"run act ${T}\n      -u ana:hunter2x", "tasks.dale:17:7  error: *** is not expected here\n"},
		"a secret in the line below":                  {"run act\n      -u ana:hunter2x\n    -H \"${T}\"", "tasks.dale:17:7  error: *** is not expected here\n"},
		"a variable of another task":                  {"needs c OTHER=${@os}", "tasks.dale:16:11  error: *** has no param ***\n"},
		"a block of one line after a question of two": {"if (T is \"\" or\n      pasword is \"hunter2x\") { fail \"no\" }", "error: *** does not exist\n"},
		"a print that has a word of the message":      {`print ${T} "old value"`, "error: a value in print has no ${ }\n"},
		"an invisible sign":                           {"if T is\u00a0\"a b\" {\n    run act\n  }", "Cause: it is a no-break space, U+00A0. Use a common space"},
		"a value with an @ in the line below":         {"x: secret = T\n    @hunter2x", "tasks.dale:17:5  error: *** is not a step\n"},
		"a quote too many":                            {`"rn f token="hunter2x"`, "error: "},
	} {
		t.Run(name, func(t *testing.T) {
			stage := newStage(t, file+one.line+"\n}\n")
			output, _ := stage.perform(2, nil, "--check")
			expectLineNotShown(t, output)
			expectText(t, output, one.own)
			plan, _ := stage.perform(2, nil, "a", "--dry-run")
			run, _ := stage.perform(2, nil, "a")
			for _, shown := range []string{output, plan, run} {
				if strings.Contains(shown, "hunter2x") {
					t.Errorf("the output shows the value:\n%s", shown)
				}
			}
		})
	}
	// A line that touches no secret keeps its excerpt.
	output, _ := newStage(t, file+"rn echo \"hello\"\n}\n").perform(2, nil, "--check")
	expectText(t, output, "error: rn is not a step\n\n    rn echo \"hello\"\n")
	if strings.Contains(output, lineNotShown) {
		t.Errorf("a line without a secret has the note:\n%s", output)
	}
}

// expectNoValueInEachCall checks that --check, --dry-run and the run of the task a show no line and no hunter2x.
func expectNoValueInEachCall(t *testing.T, file, own string) {
	t.Helper()
	for _, words := range [][]string{{"--check"}, {"a", "--dry-run"}, {"a"}} {
		output, _ := newStage(t, file).perform(2, nil, words...)
		expectValueHidden(t, output, []string{"hunter2x"})
		expectText(t, output, own)
	}
}

// Only the plan finds some mistakes of the file, as an env in a block that nothing reads. They follow the rule of the errors
// that the check finds: docs/language.md, section 2.5.
func TestAMistakeOfTheFileThatOnlyThePlanFindsShowsNoLineThatTouchesASecret(t *testing.T) {
	const env = "    env API_PASS: text = \"hunter2x\"\n    run act\n"
	const place = "error: env *** does not go inside this block\n"
	const publish = "task publish {\n  env API_PASS: secret\n  run act ${API_PASS}\n}\n"
	for name, one := range map[string]struct{ body, own string }{
		"in":                 {"  in \".\" {\n" + env + "  }\n", place},
		"for":                {"  for i in [\"b\"] {\n" + env + "    print i\n  }\n", place},
		"the block of a run": {"  run act {\n" + env + "  }\n", place},
		"on error":           {"  run act {\n    on error {\n" + env + "    }\n  }\n", place},
		"on exit":            {"  on exit {\n" + env + "  }\n  run act\n", place},
		"a word as the type": {"  in \".\" {\n    env API_PASS: hunter2x\n    run act\n  }\n", place},
		"a choice":           {"  in \".\" {\n    env API_PASS: abc or hunter2x\n    run act\n  }\n", place},
		"a text with the name of the secret": {"  in \".\" {\n    env API_PASS: text = \"a${API_PASS}hunter2x\"\n    run act\n  }\n",
			place},
		"a shell that a name holds": {"  shell = \"bash\"\n  run ${shell} -c \"API_PASS=hunter2x act\"\n",
			"error: run does not start a shell with a command inside\n"},
	} {
		t.Run(name, func(t *testing.T) {
			expectNoValueInEachCall(t, publish+"task a {\n"+one.body+"}\n", one.own)
		})
	}
	output, _ := newStage(t, publish+"task a {\n  in \".\" {\n    env MODE: text = \"b\"\n    run act\n  }\n}\n").perform(2, nil, "--check")
	expectText(t, output, "\n      env MODE: text = \"b\"\n")
}

// The excerpt shows the comment of a line, so a secret in it hides the line: docs/language.md, section 2.5. A comment on
// another line does not show, so it hides nothing.
func TestABrokenLineWhoseCommentTouchesASecretShowsNoPartOfIt(t *testing.T) {
	const file = "function signin-x {\n  param pw: secret\n  run act ${pw}\n}\ntask a {\n  env TOKEN: secret\n  run act ${TOKEN}\n  "
	for line, own := range map[string]string{
		"rn act # TOKEN was hunter2x":           "error: *** is not a step\n",
		"run # signin-x pw=hunter2x":            "error: ",
		"x = # TOKEN=\"hunter2x\"":              "error: ",
		"rn act \\\n    b # TOKEN was hunter2x": "error: *** is not a step\n",
		"run #signin-x pw=\"hunter2x\"":         "error: *** has no command\n",
		"t: #secret = \"hunter2x\"":             "error: ",
		"rn act a # signin-x pw=\"hunter2x\"":   "error: *** is not a step\n",
		"rn act a # TOKEN=hunter2x":             "error: *** is not a step\n",
		"run act ${TOKN} # TOKEN is hunter2x":   "error: *** does not exist\n",
	} {
		t.Run(line, func(t *testing.T) { expectNoValueInEachCall(t, file+line+"\n}\n", own) })
	}
	output, _ := newStage(t, file+"rn act # why\n  # TOKEN comes from the pipeline\n}\n").perform(2, nil, "--check")
	expectText(t, output, "error: rn is not a step\n\n    rn act # why\n")
}

// A block that dale goes over after its error is not read, so its declarations are not known. If it can declare a secret,
// no error of the file shows its line: docs/language.md, section 2.5.
func TestABlockThatDaleSkipsAndThatCanDeclareASecretHidesTheLineOfEachError(t *testing.T) {
	for name, file := range map[string]string{
		"a word of the top with a typo": "tsk shipit {\n  param token: secret\n  run ./shipit.sh ${token}\n}\ntask ci {\n  rn shipit token=\"hunter2x\"\n}\n",
		"a step at the top":             "run ./setup.sh {\n  param token: secret\n}\ntask ci {\n  rn shipit token=\"hunter2x\"\n}\n",
	} {
		t.Run(name, func(t *testing.T) {
			stage := newStage(t, file)
			output, _ := stage.perform(2, nil, "--check")
			expectLineNotShown(t, output)
			plan, _ := stage.perform(2, nil, "ci", "--dry-run")
			run, _ := stage.perform(2, nil, "ci")
			for _, shown := range []string{output, plan, run} {
				if strings.Contains(shown, "hunter2x") {
					t.Errorf("the output shows the value:\n%s", shown)
				}
			}
		})
	}
}

// The name of a call ends at the first sign that is not of a name, but a letter of another alphabet goes on in the raw word.
// So the error of the call itself hides the line, and the message has no piece of it.
func TestALetterGluedToTheNameOfACallWithASecretShowsNoPartOfTheLine(t *testing.T) {
	const declared = "function signin {\n  param token: secret\n  run ./signin.sh ${token}\n}\n"
	for _, glued := range []string{"\u00e4", "\u00e9x", "\u0436", "\u0301"} {
		t.Run(glued, func(t *testing.T) {
			output, _ := newStage(t, declared+"task ci {\n  run signin"+glued+"hunter2x\n}\n").perform(2, nil, "--check")
			expectLineNotShown(t, output)
			expectText(t, output, "tasks.dale:6:7  error: *** is not expected here\n")
			for _, part := range []string{"hunter2x", string([]rune(glued)[0])} {
				if strings.Contains(output, part) {
					t.Errorf("the output shows %q:\n%s", part, output)
				}
			}
		})
	}
}

// The name of a program appears in the plan, in an error and in the result, so a value in the same word would show there.
func TestAValueInTheWordOfTheCallNeverShows(t *testing.T) {
	declared := "function login {\n  param pw: secret\n  run act ${pw}\n}\ntask deploy {\n  param pw: secret\n  run act ${pw}\n}\n"
	for _, name := range []string{"login", "deploy"} {
		for _, rest := range []string{`(pw="K3YVAL")`, "(K3YVAL)", `(pw="K3YVAL", b=2)`, `("K3YVAL x")`, ":K3YVAL", ",pw=K3YVAL", ";K3YVAL", "=K3YVAL", "@K3YVAL", " pw=K3YVAL"} {
			call := name + rest
			if rest[0] == ' ' {
				call = `"` + call + `"`
			}
			for _, line := range []string{"run " + call, "check " + call + " {\n    timeout 1s\n  }", "x = run " + call} {
				for _, option := range []string{"--check", "--dry-run", "--plain"} {
					words := []string{"a", option}
					if option == "--check" {
						words = words[1:]
					}
					output, order := newStage(t, declared+"task a {\n  "+line+"\n}\n").perform(2, nil, words...)
					expectOrder(t, order)
					if strings.Contains(output, "K3YVAL") {
						t.Errorf("%s %s:\n%s", line, option, output)
					}
				}
			}
		}
	}
}

func TestAProgramKeepsANameThatStartsLikeACall(t *testing.T) {
	for name, file := range map[string]string{
		"with a secret":    "function login {\n  param pw: secret\n  run act ${pw}\n}\ntask a {\n  run ./login.sh\n  run login-all\n  run login.sh x:y\n}\n",
		"without a secret": "function build {\n  run act\n}\ntask a {\n  run build:all\n}\n",
	} {
		output, _ := newStage(t, file).perform(2, nil, "--check")
		if strings.Contains(output, "is not expected here") {
			t.Errorf("%s:\n%s", name, output)
		}
	}
}

// secret or nil is an error, and the param is still a secret for the other errors of the file.
func TestAWrongTypeOfASecretStillHidesItsValue(t *testing.T) {
	for _, typ := range []string{"secret or nil", "secret or text", "secret | nil", "nil or secret"} {
		output, _ := newStage(t, "function login {\n  param token: "+typ+"\n  run act ${token}\n}\ntask a {\n  rn login token=\"K3YVAL\"\n}\n").perform(2, nil, "--check")
		if strings.Contains(output, "K3YVAL") {
			t.Errorf("%s shows the value:\n%s", typ, output)
		}
	}
}
