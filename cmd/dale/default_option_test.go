package main

import "testing"

const optionDefaultFile = `
env X: staging or demo = demo

task t {
  param target: staging or production = X
  run act ${target}
}

function f {
  env Y: staging or production = X
  run act ${Y}
}

task u {
  run f
}
`

// --check warns about each option of the name that a call stops at, because without X the call of t and of u stops.
func TestTheCheckWarnsAboutAnOptionOfTheDefaultThatTheParamDoesNotAccept(t *testing.T) {
	s := newStage(t, optionDefaultFile)
	output, _ := s.perform(0, nil, "--check")
	expectText(t, output, "tasks.dale:5:41  warning: X can be \"demo\", which target does not accept\n")
	expectText(t, output, "tasks.dale:10:34  warning: X can be \"demo\", which Y does not accept\n")
	for _, task := range []string{"t", "u"} {
		_, order := s.perform(2, nil, task)
		expectOrder(t, order)
	}
}

func TestTheCheckWarnsAboutAnOptionThatTheEnvironmentCanGive(t *testing.T) {
	s := newStage(t, "env X: staging or demo = staging\n\ntask t {\n  param target: staging or production = X\n  run act ${target}\n}\n")
	output, _ := s.perform(0, nil, "--check")
	expectText(t, output, "warning: X can be demo, which target does not accept\n  Cause: if X is demo, the call stops")
}

// The warning and the error of the call say the same forms, because the person reads one and then the other.
func TestTheWarningOfADefaultSaysWhatTheCallAccepts(t *testing.T) {
	s := newStage(t, "env CI: text = \"maybe\"\n\ntask t {\n  param ci: yes or no = CI\n  run act ${ci}\n}\n")
	accepts := "ci accepts yes, no, true, false, 1, 0\n"
	output, _ := s.perform(0, nil, "--check")
	expectText(t, output, "the call stops, because "+accepts)
	output, _ = s.perform(2, nil, "t")
	expectText(t, output, "Cause: "+accepts)
}
