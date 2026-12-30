package index

import (
	"slices"
	"strings"
	"testing"

	"bench/work/text"
)

func TestFindGivesEachDocumentWithTheWords(t *testing.T) {
	documents := text.Documents(6000, 400)
	x := New(documents)
	for i := 0; i < len(documents); i += 20 {
		words := strings.Fields(documents[i])[:3]
		if !slices.Contains(x.Find(words...), i) {
			t.Fatalf("document %d has %q, and Find does not give it", i, words)
		}
	}
}

func TestFindOfAnUnknownWordIsEmpty(t *testing.T) {
	if found := New(text.Documents(10, 10)).Find("unknown"); len(found) != 0 {
		t.Errorf("found %v", found)
	}
}
