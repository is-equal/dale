package main

import (
	"strings"
	"testing"
)

func TestAPatternThatAValueBreaksShowsItsPlaceAndTheReason(t *testing.T) {
	for name, one := range map[string]struct{ pattern, want string }{
		"nothing in the brackets": {"/[${given}]/", "tasks.dale:5:26  error: this pattern is not valid\n\n    x = text given extract /[${given}]/\n                           ^^^^^^^^^^^^\n  Cause: missing closing ]: `[]`\n"},
		"nothing at all":          {"/${given}/", "tasks.dale:5:26  error: this pattern is empty\n"},
		"a secret":                {"/[v-${TOKEN}]/", "tasks.dale:5:26  error: this pattern is not valid\n\n    x = text given extract /[v-${TOKEN}]/\n                           ^^^^^^^^^^^^^^\n  Cause: invalid character class range\n"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newStage(t, "task a {\n  param given: text\n  env TOKEN: secret\n  print \"${given}${TOKEN}\"\n  x = text given extract "+one.pattern+"\n  run act ${x}\n}\n", "TOKEN="+token)
			output, order := s.perform(2, nil, "a", "--given=")
			expectOrder(t, order)
			expectText(t, output, one.want)
		})
	}
}

// In a pattern, a value has a \ before each sign, so the screen does not find the secret in it. The value here has the text
// of the secret and not its mark.
func TestAnErrorOfAPatternShowsNoValueFromOutside(t *testing.T) {
	const secret = "s3cr.t-t+ken"
	s := newStage(t, "task a {\n  param given: text\n  env TOKEN: secret\n  print \"${TOKEN}\"\n  x = text given extract /(?P<a${given}>b)/\n  run act ${x}\n}\n", "TOKEN="+secret)
	output, order := s.perform(2, nil, "a", "--given="+secret)
	expectOrder(t, order)
	expectText(t, output, "  Cause: invalid named capture\n")
	if strings.Contains(output, "s3cr") {
		t.Errorf("the secret is in the output:\n%s", output)
	}
}
