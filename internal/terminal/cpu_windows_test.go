package terminal

import (
	"testing"
	"time"
)

func cpuTime(t *testing.T) time.Duration {
	t.Helper()
	t.Skip("Windows counts the time of a process in steps longer than the work, and the code is the same on each system")
	return 0
}
