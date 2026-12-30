package main

import "testing"

// A value that the file gives to a secret becomes *** in the holes of an error, and never in the words of dale, also when
// the value is a common word of the error. The line is not shown: docs/language.md, section 2.5 items 9 and 10.
func TestWrittenSecretValueThatIsAWordOfTheErrorHidesOnlyItsValue(t *testing.T) {
	for value, message := range map[string]string{
		"a":     "error: $*** is not a value\n",
		"is":    "error: $*** is not a value\n",
		"not":   "error: $*** is not a value\n",
		"value": "error: $*** is not a value\n",
	} {
		t.Run(value, func(t *testing.T) {
			file := "task a {\n  env T: secret\n  if T is \"" + value + "\" { run $x }\n}\n"
			output, _ := newStage(t, file).perform(2, nil, "--check")
			expectOwnError(t, output, []string{`"` + value + `"`}, message)
		})
	}
	// The same word in a hole is the value, so it becomes ***, and the words of dale around it stay.
	output, _ := newStage(t, "task a {\n  env T: secret\n  if T is \"here\" here {\n    run act\n  }\n}\n").perform(2, nil, "--check")
	expectOwnError(t, output, []string{`"here"`, "here here"}, "error: *** is not expected here\n")
}
