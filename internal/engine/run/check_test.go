package run_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/is-equal/dale/internal/engine/run"
	"github.com/is-equal/dale/internal/terminal"
)

// checking is a real screen that calls began when a check appears, and keeps what the screen hears of it.
type checking struct {
	terminal.Screen
	began func()
	heard *[]string // the item of each change
}

func (c checking) Update(t terminal.Task) {
	c.Screen.Update(t)
	if t.State == terminal.Running && t.Step.Kind == terminal.Check {
		*c.heard = append(*c.heard, t.Item.Text.String())
		c.began()
	}
}

// The file that the check waits for comes only after the check appears, so a check that nobody sees runs out of time. The
// screen hears of its begin and of its end, because each other change would hold back the line of every 30 s.
func TestACheckThatStartsNoProgramAppearsWhenItBeginsAndSaysItsTime(t *testing.T) {
	var heard []string
	code, text := runWith(t, `
task goal {
  for target in ["dev"] {
    check up {
      timeout 3s
      interval 1ms
    }
  }
}

function up {
  for part in ["a", "b"] {
    print part
  }
  check ready {
    timeout 5ms
    interval 1ms
  }
}

function ready {
  if file "ready" exists {
    return
  }
  fail "not yet"
}
`, func(o *run.Options) {
		ready := filepath.Join(o.Plan.World.Root, "ready")
		o.Screen = checking{o.Screen, sync.OnceFunc(func() {
			time.AfterFunc(20*time.Millisecond, func() {
				if err := os.WriteFile(ready, nil, 0o600); err != nil {
					t.Error(err)
				}
			})
		}), &heard}
	})
	if said := regexp.MustCompile(`dev  1 of 1\nReady after \ds, \d+ tr(y|ies) failed before: up \(out of time\)\n\n`); code != 0 || !said.MatchString(text) {
		t.Errorf("the code is %d, want 0 with %q in:\n%s", code, said, text)
	}
	if !slices.Equal(heard, []string{"dev", "dev"}) {
		t.Errorf("the screen heard of the check with the items %q, want dev twice", heard)
	}
}
