package check

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/is-equal/dale/internal/diagnostic"
)

// chain has tasks t0 to t(count-1), where each one needs the next.
func chain(count int) string {
	var source strings.Builder
	for i := range count {
		fmt.Fprintf(&source, "task t%d {\n", i)
		if i < count-1 {
			fmt.Fprintf(&source, "  needs t%d\n", i+1)
		}
		source.WriteString("  print \"x\"\n}\n")
	}
	return source.String()
}

func TestATaskThatNeedsMoreTasksThanAPlanHoldsIsAnErrorOfTheCheck(t *testing.T) {
	// t0 of 1500 reaches 1500 tasks, and t499 is the first one that reaches only 1001.
	for count, want := range map[int][]string{1000: nil, 1001: {"t0"}, 1500: {"t499"}} {
		_, found := Check(parse(t, "tasks.dale", chain(count)))
		var got []string
		for _, d := range found {
			if d.ID != diagnostic.PlanTooBig {
				t.Fatalf("%d tasks: %s", count, d.Message)
			}
			got = append(got, fmt.Sprintf("t%d", (d.Place.Line-1)/4))
		}
		if !slices.Equal(got, want) {
			t.Errorf("%d tasks: the errors are at %v, want %v", count, got, want)
		}
	}
}
