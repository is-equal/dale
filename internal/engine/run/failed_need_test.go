package run_test

import (
	"strings"
	"testing"

	"github.com/is-equal/dale/internal/engine/run"
)

// docs/language.md, section 3.4 item 3: only a need that failed makes the task that asked fail. A need that a Ctrl-C stopped
// leaves the task that asked as skipped, because the call stopped and nothing failed.
func TestANeedThatACtrlCStoppedMakesNoFailureOfTheTaskThatAsked(t *testing.T) {
	code, text := runWith(t, "task goal {\n  needs a\n  print \"y\"\n}\ntask a {\n  print \"x\"\n  print \"z\"\n}\n", func(o *run.Options) {
		o.Screen = watched{Screen: o.Screen, printed: ctrlC(o)}
	})
	expectEnd(t, code, text, 130, "goal   skipped")
	if strings.Contains(text, "because a failed") {
		t.Errorf("the task that asked failed because of a Ctrl-C:\n%s", text)
	}
}
