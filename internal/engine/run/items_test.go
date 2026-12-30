package run_test

import (
	"strings"
	"testing"

	"github.com/is-equal/dale/internal/engine/run"
)

func TestEachItemOfALoopHasItsLineAlsoIfItLooksLikeTheLastOne(t *testing.T) {
	code, text := runWith(t, `
task goal {
  for target in ["dev", "prod"] {
    for app in ["web"] {
      print "${target} ${app}"
      print "again"
    }
  }
  for app in ["web"] {
    print "last"
  }
}
`, func(*run.Options) {})
	text = strings.ReplaceAll(text, "▸", ">") // the environment of the test decides between the two
	expectEnd(t, code, text, 0, "> dev  1 of 2\n> web  1 of 1\ndev web\nagain\n> prod  2 of 2\n> web  1 of 1\nprod web\nagain\n> web  1 of 1\nlast\n")
}
