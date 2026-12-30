package main

import "testing"

// The words after -- go only to a function that reads @args, as for a task, because dale never drops what the person wrote.
func TestTheWordsAfterDashesInTheCallOfAFunctionWithoutArgsAreAnError(t *testing.T) {
	s := newStage(t, "function f {\n  run act f\n}\n\ntask t {\n  run f -- --force\n}\n")
	for _, args := range [][]string{{"--check"}, {"t"}} {
		output, order := s.perform(2, nil, args...)
		expectOrder(t, order)
		expectText(t, output, "tasks.dale:6:9  error: f does not use @args\n")
		expectText(t, output, "Cause: no step of this function reads the words after --\n")
	}
}
