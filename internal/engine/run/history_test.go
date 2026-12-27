package run_test

import (
	"sync"
	"testing"
	"time"

	"github.com/is-equal/dale/internal/engine/process"
	"github.com/is-equal/dale/internal/engine/run"
	"github.com/is-equal/dale/internal/engine/schedule"
)

// measured is the programs of a system where each one used 1 MB.
type measured struct{ refusing }

func (m measured) Start(process.Command, process.UnitID) (process.Running, error) { return m, nil }

func (measured) Wait() (process.Exit, process.Usage) {
	return process.Exit{}, process.Usage{Peak: 1 << 20}
}

// kept is a history that keeps the runs of a call.
type kept struct {
	mu   sync.Mutex
	runs map[string]schedule.PastRun
}

func (*kept) Forecasts(keys []schedule.TaskKey) []schedule.Forecast {
	return make([]schedule.Forecast, len(keys))
}

func (k *kept) Record(key schedule.TaskKey, ran schedule.PastRun) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.runs[key.Task] = ran
	return nil
}

func TestATaskWithNoWorkBelowItsNeedsWritesNoDurationToTheHistory(t *testing.T) {
	history := &kept{runs: map[string]schedule.PastRun{}}
	code, text := runWith(t, "task goal {\n  tag = run go\n  print tag\n  needs a\n}\ntask a {\n  run go\n}\n", func(o *run.Options) {
		now := time.Now()
		o.Now = func() time.Time {
			now = now.Add(time.Second)
			return now
		}
		o.Programs, o.History = measured{}, history
	})
	expectEnd(t, code, text, 0, "goal   done\n")
	if got := history.runs["goal"]; got.Memory == 0 || got.Duration != 0 {
		t.Errorf("goal wrote %+v", got)
	}
	if got := history.runs["a"].Duration; got <= 0 || got > time.Minute {
		t.Errorf("a wrote the duration %v", got)
	}
}
