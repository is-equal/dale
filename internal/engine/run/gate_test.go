package run_test

import (
	"testing"
	"time"

	"github.com/is-equal/dale/internal/engine/process"
	"github.com/is-equal/dale/internal/engine/run"
	"github.com/is-equal/dale/internal/engine/schedule"
)

// container has 512 MB, so a task of 450 MB does not fit.
type container struct{}

func (container) Read() (schedule.Snapshot, error) {
	return schedule.Snapshot{Now: time.Unix(1000, 0), Total: 512 << 20, Free: 400 << 20, Cores: 2}, nil
}

func TestACallWarnsOfLowMemoryOnce(t *testing.T) {
	gate := &run.Gate{Machine: container{}, Now: time.Now}
	defer gate.Close()
	var warnings int
	for id := schedule.RequestID(1); id <= 3; id++ {
		r := schedule.Request{ID: id, Memory: 450 << 20, CPU: 1, Known: true}
		low, _ := gate.Enter(r, func() process.Usage { return process.Usage{} }, func(schedule.Reason) {}, func() {}, nil)
		if low.Kind == schedule.LowMemory {
			warnings++
		}
		gate.Leave(id)
	}
	if warnings != 1 {
		t.Fatalf("%d warnings", warnings)
	}
}
