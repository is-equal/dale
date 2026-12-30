package main

import (
	"strings"
	"testing"
)

// docs/language.md, section 2.5: a variable that a called function declares secret is a secret in the caller too, from its
// first line on, also with a value of the file and also when the caller declares another type.
func TestAVariableThatACalledFunctionDeclaresSecretIsHiddenInTheCaller(t *testing.T) {
	const callee = "function f {\n  env TOKEN: secret\n  run act ok\n}\nfunction g {\n  run f\n}\n"
	const shown = "  print \"t=${TOKEN}\"\n  fail \"end ${TOKEN}\"\n}\n"
	for name, lines := range map[string]string{
		"a value of the file":         "  v = \"guest-pw\"\n  env TOKEN = \"${v}\"\n  run f\n",
		"through another function":    "  v = \"guest-pw\"\n  env TOKEN = \"${v}\"\n  run g\n",
		"a line below the first call": "  w = \"first-pw\"\n  env TOKEN = \"${w}\"\n  run f\n  v = \"guest-pw\"\n  env TOKEN = \"${v}\"\n  run f\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newStage(t, callee+"task a {\n"+lines+shown)
			plan, _ := s.perform(0, nil, "a", "--dry-run")
			output, _ := s.perform(1, nil, "a")
			for _, want := range []string{"t=${TOKEN}", "end ${TOKEN}"} {
				expectText(t, output, want)
			}
			for _, text := range []string{plan, output} {
				if strings.Contains(text, "guest-pw") {
					t.Errorf("the value appears:\n%s", text)
				}
			}
		})
	}
}

// Two type words with or are a choice of words, so a secret written so would show its value.
func TestATypeOfASecretWithAnotherTypeIsAnError(t *testing.T) {
	t.Setenv("TOKEN", "hunter2x")
	for _, typ := range []string{"secret or nil", "text or secret", "secret | nil"} {
		for _, call := range []string{"--check", "a"} {
			output, _ := newStage(t, "task a {\n  env TOKEN: "+typ+"\n  run act\n}\n").perform(2, nil, call)
			if strings.Contains(output, "hunter2x") || strings.Contains(output, "did you mean") {
				t.Errorf("%s: the output shows the value or a wrong suggestion:\n%s", typ, output)
			}
		}
	}
	newStage(t, "task a {\n  param kind: secret or public\n  run act ${kind}\n}\n").perform(0, nil, "--check")
}
