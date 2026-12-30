package main

import (
	"strings"
	"testing"
)

// run NAME starts the program NAME and never calls the task NAME, so the words of the program are no values of the
// params of the task: docs/language.md, section 3.3.
func TestWrittenSecretRuleLeavesTheWordsOfAProgramWithTheNameOfATask(t *testing.T) {
	const file = "task act {\n  param token: secret\n  env GH_TOKEN = token\n  run act release create \"v1\"\n}\n"
	output, _ := newStage(t, file).perform(0, nil, "--check")
	expectNoWrittenSecret(t, output)
	if strings.Contains(output, "***") {
		t.Errorf("the output hides a word of the program:\n%s", output)
	}
}

// An argument of an action that computes the value is no written secret, also in a form of a later version, whose whole
// tree the parser reads. Its line has an error and touches a secret, so it is not shown: docs/language.md, section 2.5.
func TestWrittenSecretIsNoArgumentOfAnActionOnASecret(t *testing.T) {
	for _, step := range []string{`text RAW replace "-" with "_"`, `text RAW pad left 8 with "0"`} {
		output, _ := newStage(t, "env RAW: secret\ntask a {\n  t: secret = "+step+"\n  run act ${t}\n}\n").perform(2, nil, "--check")
		expectNoWrittenSecret(t, output)
		expectText(t, output, "comes in version ")
		expectLineNotShown(t, output)
	}
}

// A value of a secret is hidden wherever an error could copy it: on each side of a comparison, after a comma of needs,
// and after any word before the name of a callee with a secret param: docs/language.md, section 2.5 items 9 and 10.
func TestWrittenSecretIsHiddenInEachShapeThatAReviewFound(t *testing.T) {
	const env = "env TOKEN: secret\n"
	const callees = "function f {\n  param token: secret\n  param mode: text = \"m\"\n  run act ${token}\n}\n" +
		"task b {\n  param token: secret\n  print \"b\"\n}\n"
	for name, file := range map[string]string{
		"a secret in a text on the left":                        env + "task a {\n  if \"${TOKEN}\" is \"hunter2x\" {\n    run act\n  }\n}\n",
		"a value in ( ) on the left":                            env + "task a {\n  if (\"hunter2x\") is TOKEN {\n    run act\n  }\n}\n",
		"a sum on the left":                                     env + "task a {\n  if \"hunter\" + \"2x\" is TOKEN {\n    run act\n  }\n}\n",
		"a callee after a comma of needs":                       "task build {\n  print \"b\"\n}\n" + callees + "task a {\n  needs build, b tokn=hunter2x\n}\n",
		"the same callee after a comma":                         callees + "task a {\n  needs b, b token=hunter2x\n}\n",
		"a callee after a comma and a plain param of the first": callees + "task a {\n  needs f, b mode=hunter2x\n}\n",
		"a word after a comma":                                  callees + "task a {\n  needs b, x token=hunter2x\n}\n",
		"a step word with a typo":                               callees + "task a {\n  rn f token=\"hunter2x\"\n}\n",
		"a step word with a capital":                            callees + "task a {\n  Run f token=\"hunter2x\"\n}\n",
		"a step word with a letter more":                        callees + "task a {\n  runn f token=\"hunter2x\"\n}\n",
		"a word by its place after a typo":                      callees + "task a {\n  rnu f hunter2x\n}\n",
		"a needs with a typo":                                   callees + "task a {\n  neds b token=hunter2x\n}\n",
		"a needs with a capital":                                callees + "task a {\n  Needs b token=hunter2x\n}\n",
		"a call as a value":                                     callees + "task a {\n  x = f token=hunter2x\n  print x\n}\n",
		"a call by its place as a value":                        callees + "task a {\n  x = f hunter2x\n  print x\n}\n",
		"a call as a value with a type":                         callees + "task a {\n  x: text = f token=hunter2x\n  print x\n}\n",
		"a wrong step as a value":                               callees + "task a {\n  x = runn f token=hunter2x\n  print x\n}\n",
		"a typo after in":                                       callees + "task a {\n  in \"d\" rn f token=hunter2x\n}\n",
		"a typo in on exit":                                     callees + "task a {\n  on exit {\n    rn f token=\"hunter2x\"\n  }\n  print \"a\"\n}\n",
	} {
		t.Run(name, func(t *testing.T) {
			output, _ := newStage(t, file).perform(2, nil, "--check")
			expectValueHidden(t, output, []string{"hunter2x", "hunter", `"2x"`})
		})
	}
}

// A suggestion or a next step can copy a value from another line of the statement, so a problem whose statement hides a
// value shows neither of them, and its excerpt stops before the line of the value.
func TestWrittenSecretIsInNoSuggestionFromAnotherLineOfTheStatement(t *testing.T) {
	const f = "function f {\n  param token: secret\n  run act ${token}\n}\n"
	for name, one := range map[string]struct{ file, own string }{
		"a comparison": {"env TOKEN: secret\ntask a {\n  if not TOKEN is \\\n    \"hunter2x\" {\n    run act\n  }\n}\n", "error: not does not go before a comparison\n"},
		"a call":       {f + "task a {\n  rn f \\\n    token=hunter2x\n}\n", "error: *** is not a step\n"},
	} {
		t.Run(name, func(t *testing.T) {
			output, _ := newStage(t, one.file).perform(2, nil, "--check")
			expectText(t, output, one.own)
			expectLineNotShown(t, output)
			for _, hidden := range []string{"hunter", "did you mean", "Next:"} {
				if strings.Contains(output, hidden) {
					t.Errorf("the output shows %q:\n%s", hidden, output)
				}
			}
		})
	}
}

// A line with an error that touches a secret is not shown, also with a word of a program, a text of a block, a plain
// param, a sign of a shell or a comment: docs/language.md, section 2.5.
func TestWrittenSecretShowsNoPartOfALineThatTouchesASecret(t *testing.T) {
	const env = "env T: secret\n"
	const callees = "function f {\n  param token: secret\n  param mode: text = \"m\"\n  run act ${token}\n}\n" +
		"task b {\n  param token: secret\n  print \"b\"\n}\n"
	for name, file := range map[string]string{
		"a block after a question":      env + "task a {\n  if T is hunter2x { print \"a\" } else { print \"b\" }\n}\n",
		"a block with a run":            env + "task a {\n  if T is hunter2x { run act pl41n }\n}\n",
		"an or before the secret":       env + "task a {\n  if a is \"q\" or T is \"hunter2x\" { print \"z\" }\n}\n",
		"a block after a call":          callees + "task a {\n  run f token=\"hunter2x\" { on error { run f token=\"s3kr\" } }\n}\n",
		"a block of steps after a call": callees + "task a {\n  run f token=\"hunter2x\" { print \"pl41n\" }\n}\n",
		"an on error after a call":      callees + "task a {\n  run f token=\"hunter2x\" on error { print \"b\" }\n}\n",
		"a < of a shell":                env + "task a {\n  run cat < ${T}\n}\n",
		"a > of a shell":                env + "task a {\n  run echo ${T} > out.txt more\n}\n",
		"a comment":                     "task a {\n  t: secret = #hunter2x\n  run act ${t}\n}\n",
		"an invisible space":            "task a {\n  t\u00a0: secret = \"hunter2x\"\n  run act ${t}\n}\n",
		"a plain param without run":     callees + "task a {\n  f mode=pl41n\n}\n",
		"a secret param without run":    callees + "task a {\n  f token=hunter2x\n}\n",
		"a needs at the top":            callees + "needs b token=hunter2x\ntask a {\n  print \"a\"\n}\n",
	} {
		t.Run(name, func(t *testing.T) {
			output, _ := newStage(t, file).perform(2, nil, "--check")
			expectValueHidden(t, output, []string{"hunter", "s3kr", "pl41n", "out.txt"})
		})
	}
}

// A call that the grammar refused, as one without its step word or a spawn of 0.2, keeps its own error, and its line is
// not shown.
func TestWrittenSecretRuleKeepsTheErrorOfACallThatTheGrammarRefused(t *testing.T) {
	const callees = "function f {\n  param token: secret\n  param mode: text = \"m\"\n  run act ${token}\n}\n"
	for name, one := range map[string]struct{ file, own string }{
		"a plain param":   {callees + "task a {\n  f mode=vis\n}\n", "error: *** is not a step\n"},
		"a secret param":  {callees + "task a {\n  f token=hunter2x\n}\n", "error: *** is not a step\n"},
		"a spawn of 0.2":  {callees + "task a {\n  spawn f token=hunter2x\n}\n", "error: spawn comes in version 0.2\n"},
		"a needs too far": {"task b {\n  param token: secret\n  print \"b\"\n}\nneeds b token=hunter2x\ntask a {\n  print \"a\"\n}\n", "error: "},
	} {
		t.Run(name, func(t *testing.T) {
			output, _ := newStage(t, one.file).perform(2, nil, "--check")
			expectNoWrittenSecret(t, output)
			expectText(t, output, one.own)
			expectLineNotShown(t, output)
			if strings.Contains(output, "hunter") {
				t.Errorf("the output shows the value:\n%s", output)
			}
		})
	}
}

// The error of a written secret points at the first value that goes to a secret, not at a value of another word.
func TestWrittenSecretPointsAtTheValueOfTheSecret(t *testing.T) {
	output, _ := newStage(t, "task b {\n  param token: secret\n  print \"b\"\n}\ntask a {\n  needs b x=1 token=hunter2x\n}\n").
		perform(2, nil, "--check")
	expectText(t, output, "tasks.dale:6:21  error: a secret has no written value\n")
}

// A { or a } that no step follows can be a wrong sign inside a value, so the value goes on after it, in the error of the
// secret and in an own error.
func TestWrittenSecretGoesOnAfterABraceThatOpensNoBlock(t *testing.T) {
	const g = "function g {\n  env TOKEN: secret\n  print \"g\"\n}\nfunction f {\n  param token: secret\n  run act ${token}\n}\n"
	for name, line := range map[string]string{
		"a { in a call":                   "run g TOKEN=hunter { K3YVAL",
		"a { in a call with a wrong step": "rn f token=hunter { K3YVAL",
		"a } in a call with a wrong step": "rn f token=hunter } K3YVAL",
	} {
		t.Run(name, func(t *testing.T) {
			file := g + "task t {\n  param token: secret\n  print \"t\"\n}\ntask a {\n  " + line + "\n}\n"
			output, _ := newStage(t, file).perform(2, nil, "--check")
			expectValueHidden(t, output, []string{"hunter", "K3YVAL"})
		})
	}
}
