package diagnostic

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Nearest gives the known word that is closest to a word, for "did you mean". It gives "" if none is close. Two words with
// only one letter that is the same are not close, because b is no wrong x. Two words that start with another letter are
// close only with one wrong letter, as nuild and build, because uninstall is no wrong install, and disable is no wrong enable. Another
// number is another name, as stage-1 and stage-2.
func Nearest(word string, known []string) string {
	size := utf8.RuneCountInString(word)
	limit := max(1, size/3)
	best, bestDistance := "", limit+1
	for _, candidate := range known {
		if candidate == word || digitsOf(candidate) != digitsOf(word) {
			continue
		}
		// Each letter that is left over costs one, and a value from outside can have megabytes.
		other := utf8.RuneCountInString(candidate)
		if max(size-other, other-size) >= bestDistance {
			continue
		}
		distance := distanceOf(word, candidate)
		if isAlike := distance == 0 || max(size, other)-distance > 1 && (startAlike(word, candidate) || distance == 1 && size == other); isAlike && distance < bestDistance {
			best, bestDistance = candidate, distance
		}
	}
	if best != "" {
		return best
	}
	return completionOf(word, known)
}

func digitsOf(word string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return r
		}
		return -1
	}, word)
}

func startAlike(a, b string) bool {
	first, _ := utf8.DecodeRuneInString(a)
	other, _ := utf8.DecodeRuneInString(b)
	return unicode.ToLower(first) == unicode.ToLower(other)
}

// completionOf finds the only known word that starts with the word, such as production for prod.
func completionOf(word string, known []string) string {
	found := ""
	for _, candidate := range known {
		if len(word) < 3 || candidate == word || digitsOf(candidate) != digitsOf(word) || !strings.HasPrefix(strings.ToLower(candidate), strings.ToLower(word)) {
			continue
		}
		if found != "" {
			return ""
		}
		found = candidate
	}
	return found
}

// distanceOf counts the letters to add, remove, change or swap with the next one. A change of case is free.
func distanceOf(a, b string) int {
	from, to := []rune(strings.ToLower(a)), []rune(strings.ToLower(b))
	previous, current := make([]int, len(to)+1), make([]int, len(to)+1)
	for j := range current {
		current[j] = j
	}
	for i := 1; i <= len(from); i++ {
		beforePrevious := previous
		previous, current = current, make([]int, len(to)+1)
		current[0] = i
		for j := 1; j <= len(to); j++ {
			change := previous[j-1]
			if from[i-1] != to[j-1] {
				change++
			}
			current[j] = min(previous[j]+1, current[j-1]+1, change)
			if i > 1 && j > 1 && from[i-1] == to[j-2] && from[i-2] == to[j-1] {
				current[j] = min(current[j], beforePrevious[j-2]+1)
			}
		}
	}
	return current[len(to)]
}
