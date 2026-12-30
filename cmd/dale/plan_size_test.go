package main

import (
	"fmt"
	"strings"
	"testing"
)

// A chain of needs that no plan holds is an error of --check, and of each call that reaches it. Another task still runs.
func TestTheCheckFindsATaskThatNeedsMoreTasksThanAPlanHolds(t *testing.T) {
	var file strings.Builder
	for i := range 1001 {
		fmt.Fprintf(&file, "task t%d {\n", i)
		if i < 1000 {
			fmt.Fprintf(&file, "  needs t%d\n", i+1)
		}
		file.WriteString("  print \"x\"\n}\n")
	}
	file.WriteString("task other {\n  run act other\n}\n")
	s := newStage(t, file.String())
	for _, args := range []string{"--check", "t0"} {
		output, _ := s.perform(2, nil, args)
		expectText(t, output, "tasks.dale:1:6  error: the plan is too big\n")
		expectText(t, output, "Cause: a call runs up to 1000 tasks, and t0 needs more, with itself\n")
	}
	_, order := s.perform(0, nil, "other")
	expectOrder(t, order, "other")
}
