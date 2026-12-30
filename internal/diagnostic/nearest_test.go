package diagnostic

import "testing"

// The closest name has the same numbers, also when it only starts with the word, because v1 is no wrong v2
// (language.md 5.1).
func TestNearestNeverSuggestsANameWithOtherNumbers(t *testing.T) {
	known := []string{"stage-1", "deploy-v2", "production"}
	for word, want := range map[string]string{
		"stage": "", "stage-2": "", "deploy": "", "deploy-v3": "", "production-1": "",
		"stge-1": "stage-1", "prod": "production",
	} {
		if got := Nearest(word, known); got != want {
			t.Errorf("Nearest(%q) = %q, want %q", word, got, want)
		}
	}
}
