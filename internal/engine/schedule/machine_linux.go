package schedule

import (
	"os"
	"runtime"
	"time"

	"golang.org/x/sys/unix"
)

func NewMachine(now func() time.Time) Machine {
	var allowed unix.CPUSet
	// Without an answer the set is empty, and then a dale in a cpuset sees no other program.
	_ = unix.SchedGetaffinity(0, &allowed)
	return &linuxMachine{root: os.DirFS("/"), now: now, cpus: runtime.NumCPU(), canUse: allowed.IsSet}
}
