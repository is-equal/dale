package main

import (
	"fmt"
	"strings"
	"testing"
)

// docs/language.md 3.1 item 8: the same task with another value is another task of the plan, so --check counts the calls with
// their written values, as the call does. A task that only reaches a plan that is too big has no error of its own.
func TestTheCheckCountsTheSameTaskWithAnotherValueAsAnotherTask(t *testing.T) {
	list := func(count int, line string) string {
		var needs strings.Builder
		for i := range count {
			fmt.Fprintf(&needs, line, i)
		}
		return needs.String()
	}
	var tree strings.Builder
	for level := range 10 { // 1023 tasks, and a tree of 9 levels below the first one fits
		fmt.Fprintf(&tree, "task t%d {\n  param p: text = \"r\"\n", level)
		if level < 9 {
			fmt.Fprintf(&tree, "  needs t%d p=\"${p}0\"\n  needs t%d p=\"${p}1\"\n", level+1, level+1)
		}
		tree.WriteString("  print p\n}\n")
	}
	w := "task w {\n  param n: text\n  print n\n}\n"
	for name, one := range map[string]struct {
		file, task string
		fits       bool
	}{
		"a list of needs that fits":     {"task top {\n" + list(998, "  needs w n=\"%d\"\n") + "}\n" + w, "top", true},
		"a list of needs":               {"task top {\n" + list(1000, "  needs w n=\"%d\"\n") + "}\n" + w, "top", false},
		"a list of needs in a parallel": {"task top {\n  needs parallel {\n" + list(1000, "    w n=\"%d\"\n") + "  }\n}\n" + w, "top", false},
		"a tree of 10 levels":           {tree.String(), "t0", false},
	} {
		t.Run(name, func(t *testing.T) {
			// all and the task of the first line fill a plan of 1000 tasks in the case that fits.
			s := newStage(t, one.file+"task all {\n  needs "+one.task+"\n}\n")
			if one.fits {
				s.perform(0, nil, "--check")
				s.perform(0, nil, one.task)
				return
			}
			output, _ := s.perform(2, nil, "--check")
			expectText(t, output, "tasks.dale:1:6  error: the plan is too big\n")
			expectText(t, output, "Cause: a call runs up to 1000 tasks, and the same task with another value is another one\n")
			if errors := strings.Count(output, "error: the plan is too big"); errors != 1 {
				t.Errorf("--check gives %d errors, and only the task of the first line is too big by itself:\n%s", errors, output)
			}
			output, _ = s.perform(2, nil, one.task)
			expectText(t, output, "error: the plan is too big\n")
		})
	}
}
