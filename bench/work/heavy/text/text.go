// Package text makes documents with fixed pseudorandom words, so that each run does the same work.
package text

import (
	"math/rand/v2"
	"strings"
)

var syllables = strings.Fields("ba ce di fo gu la me ni po ru sa te vi zo mar len tis cor dun pel")

// Documents gives count documents, each with the given number of words.
func Documents(count, words int) []string {
	random := rand.New(rand.NewPCG(1, 2))
	documents := make([]string, count)
	for i := range documents {
		var document strings.Builder
		for range words {
			for range 2 + random.IntN(3) {
				document.WriteString(syllables[random.IntN(len(syllables))])
			}
			document.WriteByte(' ')
		}
		documents[i] = document.String()
	}
	return documents
}
