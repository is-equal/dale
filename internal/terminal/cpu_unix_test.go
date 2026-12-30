//go:build unix

package terminal

import (
	"syscall"
	"testing"
	"time"
)

// cpuTime gives the time that the processors spent on this process. Other programs do not change it, as they change the
// time of the clock while they take the processors.
func cpuTime(t *testing.T) time.Duration {
	t.Helper()
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		t.Fatal(err)
	}
	return time.Duration(usage.Utime.Nano() + usage.Stime.Nano())
}
