package main

import (
	"fmt"
	"strings"
	"testing"
)

// docs/language.md 3.1 item 8: a call whose plan passes 1000 tasks names the task of the call, and not the task that the
// plan added last, because that task is small by itself.
func TestAPlanThatIsTooBigNamesTheTaskOfTheCall(t *testing.T) {
	var file strings.Builder
	for i := range 11 { // t0 has 2047 tasks in its plan, and t1 has 1023
		fmt.Fprintf(&file, "task t%d {\n  param n: text = \"0\"\n", i)
		if i < 10 {
			fmt.Fprintf(&file, "  needs t%d n=\"${n}a\"\n  needs t%d n=\"${n}b\"\n", i+1, i+1)
		} else {
			file.WriteString("\n\n") // each task has 6 lines, so t1 starts at line 7
		}
		file.WriteString("  print n\n}\n")
	}
	s := newStage(t, file.String())
	for _, call := range []struct {
		args  []string
		place string
	}{
		{[]string{"t0"}, "tasks.dale:1:6"},
		{[]string{"t0", "--dry-run"}, "tasks.dale:1:6"},
		{[]string{"t1"}, "tasks.dale:7:6"},
	} {
		output, _ := s.perform(2, nil, call.args...)
		expectText(t, output, call.place+"  error: the plan is too big\n")
		if strings.Contains(output, "task t10 {") {
			t.Errorf("dale %s names t10, which has one task:\n%s", strings.Join(call.args, " "), output)
		}
	}
}
