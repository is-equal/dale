package run_test

import (
	"strings"
	"testing"

	"github.com/is-equal/dale/internal/engine/run"
)

// A fail with only an empty secret must not say that its text is empty, because a yes or no about a secret is a secret.
// dale shows the name in the place of the value, as language.md 2.5 says.
func TestAFailWithAnEmptySecretShowsItsNameAndNotThatItIsEmpty(t *testing.T) {
	source := "task goal {\n  x: secret = run go\n  fail \"${x}\"\n}\n"
	code, text := runWith(t, source, func(o *run.Options) { o.Programs = refusing{} })
	if code != 1 || !strings.Contains(text, "error: ${x}") || strings.Contains(text, "empty") {
		t.Errorf("the code is %d, and the output tells more than the name of the secret:\n%s", code, text)
	}
}
