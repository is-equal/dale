package store

import (
	"errors"
	"slices"
	"testing"

	"bench/work/text"
)

func TestUnpackGivesWhatPackGot(t *testing.T) {
	documents := text.Documents(5000, 400)
	packed, hash, err := Pack(documents)
	if err != nil {
		t.Fatal(err)
	}
	found, err := Unpack(packed, hash)
	if err != nil || !slices.Equal(found, documents) {
		t.Errorf("the documents changed, error %v", err)
	}
	packed[0]++
	if _, err := Unpack(packed, hash); !errors.Is(err, ErrChanged) {
		t.Errorf("a changed content gave the error %v", err)
	}
}
