package eval

import (
	"errors"
	"runtime"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/is-equal/dale/internal/language/value"
	"github.com/is-equal/dale/internal/system"
)

func TestTheSearchesThatDaleGaveUpOnUseAtMostEachCoreAndGiveItBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := NewWorld(nil, "", system.Info{}, nil, nil)
		cores, late := runtime.GOMAXPROCS(0), errors.New("late")
		var began atomic.Int32
		free := make(chan struct{})
		for range 2 * cores {
			_, err := w.apart(func() error { return late }, func() (value.Value, error) {
				began.Add(1)
				<-free
				return value.Value{}, nil
			})
			if !errors.Is(err, late) {
				t.Fatalf("the search gave %v", err)
			}
		}
		if got := int(began.Load()); got != cores {
			t.Errorf("%d searches run on %d cores", got, cores)
		}
		close(free)
		for range 2 * cores {
			if got, err := w.apart(NeverOver, func() (value.Value, error) { return value.NewText("found"), nil }); err != nil || got.Reveal() != "found" {
				t.Fatalf("the search gave %q, %v", got.Reveal(), err)
			}
		}
	})
}
