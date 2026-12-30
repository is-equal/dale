package schedule

import (
	"testing"
	"time"
)

func TestARepeatedCountOfTheCPUKeepsItsMoment(t *testing.T) {
	noon := time.Unix(1000, 0)
	d := &darwinMachine{}
	d.add(cpuTicks{user: 100, idle: 4294967290}, noon)
	before := d.used
	d.add(cpuTicks{user: 150, idle: 40}, noon.Add(time.Second)) // the idle count started again at 0
	d.add(cpuTicks{user: 150, idle: 40}, noon.Add(2*time.Second))
	if d.used-before != 500*time.Millisecond || !d.usedAt.Equal(noon.Add(time.Second)) {
		t.Fatalf("got %v at %v", d.used-before, d.usedAt)
	}
}
