package eval

import (
	"time"

	"github.com/is-equal/dale/internal/language/value"
)

// askEvery is how often a work that runs apart asks if it must end.
const askEvery = 20 * time.Millisecond

// apart runs a search with a pattern, and gives up on it at the first error of over. The engine of Go cannot stop: it
// takes 7 s for /.{1000}z/ in 1 MB, and /a.*z|a/g takes the square of the size of the text.
//
// A search that dale gave up on uses a core until it ends, or until dale ends. It only reads its texts, which never
// change. It keeps its place, so that a loop of timeouts cannot leave more searches than cores.
func (w *World) apart(over func() error, search func() (value.Value, error)) (value.Value, error) {
	type result struct {
		value value.Value
		err   error
	}
	ended := make(chan result, 1)
	run := func() {
		defer func() { <-w.searches }()
		v, err := search()
		ended <- result{v, err}
	}
	ask := time.NewTicker(askEvery)
	defer ask.Stop()
	places := w.searches
	for {
		select {
		case places <- struct{}{}:
			places = nil // only once
			go run()
		case got := <-ended:
			return got.value, got.err
		case <-ask.C:
			if err := over(); err != nil {
				return value.Value{}, err
			}
		}
	}
}
