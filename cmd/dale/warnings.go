package main

import (
	"slices"

	"github.com/is-equal/dale/internal/plan"
	"github.com/is-equal/dale/internal/screen"
)

// noteWarnings points to dale --check. It counts only what the read of the file already found, so that a small
// call stays fast.
func (p *project) noteWarnings(view screen.Screen, planned *plan.Plan) {
	count := 0
	for _, d := range p.warnings {
		if slices.ContainsFunc(planned.Tasks, func(t *plan.Task) bool { return t.Check.Uses(d.Place) }) {
			count++
		}
	}
	if count == 0 {
		return
	}
	them := "it"
	if count > 1 {
		them = "them"
	}
	view.Note(counted(count, "warning") + " in the tasks of this call. To see " + them + ", run \"dale --check\"")
}
