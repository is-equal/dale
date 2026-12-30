// Package index finds the documents that have a word.
package index

import (
	"slices"
	"strings"
	"sync"
)

// Index has the places of each word. Its methods are safe for several goroutines.
type Index struct {
	mu     sync.RWMutex
	places map[string][]int
}

// New reads the documents in parts, one goroutine for each part.
func New(documents []string) *Index {
	x := &Index{places: map[string][]int{}}
	const part = 250
	var group sync.WaitGroup
	for start := 0; start < len(documents); start += part {
		group.Add(1)
		go func() {
			defer group.Done()
			for i := start; i < min(start+part, len(documents)); i++ {
				x.add(i, documents[i])
			}
		}()
	}
	group.Wait()
	for _, places := range x.places {
		slices.Sort(places)
	}
	return x
}

func (x *Index) add(place int, document string) {
	words := strings.Fields(document)
	slices.Sort(words)
	words = slices.Compact(words)
	x.mu.Lock()
	defer x.mu.Unlock()
	for _, word := range words {
		x.places[word] = append(x.places[word], place)
	}
}

// Find gives the places of the documents that have every word.
func (x *Index) Find(words ...string) []int {
	x.mu.RLock()
	defer x.mu.RUnlock()
	var found []int
	for i, word := range words {
		places := x.places[word]
		if i == 0 {
			found = slices.Clone(places)
			continue
		}
		found = slices.DeleteFunc(found, func(place int) bool {
			_, has := slices.BinarySearch(places, place)
			return !has
		})
	}
	return found
}
