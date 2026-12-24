package diagnostic

import "strings"

// Nearest gives the known word that is closest to a word, for "did you mean". It gives "" if none is close.
func Nearest(word string, known []string) string {
	limit := max(1, len([]rune(word))/3)
	best, bestDistance := "", limit+1
	for _, candidate := range known {
		if candidate == word {
			continue
		}
		if distance := distanceOf(word, candidate); distance < bestDistance {
			best, bestDistance = candidate, distance
		}
	}
	if best != "" {
		return best
	}
	return completionOf(word, known)
}

// completionOf finds the only known word that starts with the word, such as production for prod.
func completionOf(word string, known []string) string {
	found := ""
	for _, candidate := range known {
		if len(word) < 3 || candidate == word || !strings.HasPrefix(strings.ToLower(candidate), strings.ToLower(word)) {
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
