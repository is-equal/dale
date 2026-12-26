package jsondoc_test

import (
	"slices"
	"testing"

	"github.com/is-equal/dale/internal/language/jsondoc"
)

// The file of a service account has this form.
func TestEachTextOfAJSONSecretOfSeveralLinesIsHidden(t *testing.T) {
	pieces := jsondoc.Pieces("{\n  \"user\": \"admin\",\n  \"keys\": [\n    \"s3cret\"\n  ]\n}\n")
	for _, text := range []string{"admin", "s3cret"} {
		if !slices.Contains(pieces, text) {
			t.Errorf("%q is visible", text)
		}
	}
}
