package text

import (
	"slices"
	"strings"
	"testing"
)

func TestTheSameSizeGivesTheSameDocuments(t *testing.T) {
	first := Documents(4000, 400)
	if !slices.Equal(first, Documents(4000, 400)) {
		t.Error("two calls gave different documents")
	}
	if got := len(strings.Fields(first[0])); got != 400 {
		t.Errorf("a document has %d words, want 400", got)
	}
}
