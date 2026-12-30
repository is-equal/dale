package main

import "testing"

func TestCallWithAnUnknownOptionInAFileWithAnErrorGivesTheGeneralCause(t *testing.T) {
	s := newStage(t, "task a {\n  rn act\n}\n")
	output, order := s.perform(2, nil, "--zzzz", "a")
	expectOrder(t, order)
	expectText(t, output, "error: dale has no option --zzzz\n")
	expectText(t, output, "Cause: the options of a task come after its name, as in dale TASK --dry-run\n")
}
