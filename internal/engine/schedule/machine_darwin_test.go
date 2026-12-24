package schedule

import "testing"

func TestARepeatedCountOfTheCPUKeepsTheLastResult(t *testing.T) {
	d := &darwinMachine{}
	d.share(cpuTicks{user: 100, idle: 100})
	if got := d.share(cpuTicks{user: 150, idle: 150}); got != 0.5 {
		t.Fatalf("got %v", got)
	}
	if got := d.share(cpuTicks{user: 150, idle: 150}); got != 0.5 {
		t.Fatalf("got %v for a repeated count", got)
	}
}
