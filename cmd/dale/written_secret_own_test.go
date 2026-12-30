package main

import "testing"

// A statement with an error that the parser could not read keeps its own error and its place, and shows no part of its
// line: docs/language.md, section 2.5.
func TestWrittenSecretStatementWithAnErrorKeepsItsOwnError(t *testing.T) {
	const login = "function login {\n  param token: secret\n  param other: text = \"\"\n  run act ${token}\n}\n"
	for name, one := range map[string]struct{ file, own string }{
		"a text in a ${ }": {"task a {\n  t: secret = ${ \"hunter2x\" }\n  run act ${t}\n}\n",
			"tasks.dale:2:15  error: only a name goes inside ${ }\n"},
		"a word in the type": {"task a {\n  param token: run secret = hunter2x\n  print \"x\"\n}\n",
			"tasks.dale:2:20  error: *** is not expected here\n"},
		"a type without its colon": {"task a {\n  env TOKEN secret = \"hunter2x\"\n  run act\n}\n",
			"tasks.dale:2:13  error: *** is not expected here\n"},
		"the type after the =": {"task a {\n  token: = secret \"hunter2x\"\n  run act\n}\n",
			"tasks.dale:2:8  error: *** has no type\n"},
		"a value that the error quotes": {"env TOKEN: secret\ntask a {\n  if \"hunter2x\" is TOKEN {\n    run act\n  }\n}\n",
			"tasks.dale:3:6  error: *** is not expected here\n"},
		"a name that is no param": {login + "task a {\n  run login other=\"plain1\" tokn=\"hunter2x\" nope=${x}\n}\n",
			"tasks.dale:7:28  error: *** has no param ***\n"},
		"a name in upper case": {login + "task a {\n  run login TOKEN=\"hunter2x\" nope=${x}\n}\n",
			"tasks.dale:7:13  error: *** has no param ***\n"},
		"a question after the value": {"env TOKEN: secret\ntask a {\n  if TOKEN is \"hunter2x\" and nope {\n    run act\n  }\n}\n",
			"tasks.dale:3:30  error: *** does not exist\n"},
		"a word after --": {login + "task a {\n  run login -- hunter2x\n}\n",
			"Cause: no step of this function reads the words after --\n"},
		"an option for a variable": {"function g {\n  env TOKEN: secret\n  print \"x\"\n}\ntask a {\n  run g --token=\"hunter2x\" nope=${x}\n}\n",
			"tasks.dale:6:33  error: *** does not exist\n"},
	} {
		t.Run(name, func(t *testing.T) {
			output, _ := newStage(t, one.file).perform(2, nil, "--check")
			expectOwnError(t, output, []string{"hunter2x"}, one.own)
		})
	}
	// The mask hides a value of one letter, and not the letter inside the words of the error.
	output, _ := newStage(t, "task a {\n  [t: secret = \"e\"\n  run act\n}\n").perform(2, nil, "--check")
	expectOwnError(t, output, nil, "error: *** is not expected here\n")
	// No word of dale becomes ***, because the gap says what the value is.
	output, _ = newStage(t, "task a {\n  [t: secret = \"starts\"\n  run act\n}\n").perform(2, nil, "--check")
	expectOwnError(t, output, []string{"starts", "*** with a word"}, "error: *** is not expected here\n")
	output, _ = newStage(t, "function f {\n  param token: secret\n  param mode: text\n  run act\n}\ntask a {\n  run f mode=\"param\"\n}\n").perform(2, nil, "--check")
	expectOwnError(t, output, nil, "error: *** needs the param ***\n")
	// An error can quote a part of a value that a sign cuts, or the start of a long one.
	output, _ = newStage(t, "env TOKEN: secret\ntask a {\n  if TOKEN is hunter2x[zz9qzz {\n    run act\n  }\n}\n").perform(2, nil, "--check")
	expectOwnError(t, output, []string{"hunter2x", "zz9qzz"}, "error: [ is not expected here\n")
	output, _ = newStage(t, "env TOKEN: secret\ntask a {\n  if (TOKEN is "+longToken+"\U0001F600x\n    run act\n  }\n}\n").perform(2, nil, "--check")
	expectOwnError(t, output, []string{longToken[:8]}, "error: *** is not a value\n")
	// A type that dale corrects to secret holds a secret, so its value is hidden.
	for _, typ := range []string{"SECRET", "secrets"} {
		output, _ := newStage(t, "task a {\n  t: "+typ+" = \"hunter2x\"\n  run act ${t}\n}\n").perform(2, nil, "--check")
		expectValueHidden(t, output, []string{"hunter2x"})
	}
	// A line with an error that touches a secret and writes no value is not shown either.
	for file, own := range map[string]string{
		"env T: secret\ntask a {\n  run curl -H \"Accept: json\" -H \"Authorization: ${T}\" ${urll}\n}\n": "error: *** does not exist\n",
		"env TOKEN: secret\ntask a {\n  docker login -p ${TOKEN}\n}\n":                                    "error: *** is not a step\n",
	} {
		output, _ := newStage(t, file).perform(2, nil, "--check")
		expectOwnError(t, output, []string{"Accept", "json", "login"}, own)
	}
}
