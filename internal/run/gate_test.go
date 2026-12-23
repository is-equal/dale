package run_test

import (
	"testing"
	"time"

	"github.com/is-equal/dale/internal/proc"
	"github.com/is-equal/dale/internal/run"
	"github.com/is-equal/dale/internal/sched"
)

// container has 512 MB, so a task of 300 MB may not fit.
type container struct{}

func (container) Read() (sched.Snapshot, error) {
	return sched.Snapshot{Now: time.Unix(1000, 0), Total: 512 << 20, Free: 400 << 20, Cores: 2}, nil
}

func TestACallWarnsOfLowMemoryOnce(t *testing.T) {
	gate := &run.Gate{Machine: container{}, Now: time.Now}
	defer gate.Close()
	var warnings int
	for id := sched.RequestID(1); id <= 3; id++ {
		r := sched.Request{ID: id, Memory: 300 << 20, CPU: 1, Known: true}
		low, _ := gate.Enter(r, func() proc.Usage { return proc.Usage{} }, func(sched.Reason) {}, func() {}, nil)
		if low.Kind == sched.LowMemory {
			warnings++
		}
		gate.Leave(id)
	}
	if warnings != 1 {
		t.Fatalf("%d warnings", warnings)
	}
}
