package schedule

import (
	"os"
	"runtime"
	"time"
)

func NewMachine(now func() time.Time) Machine {
	return &linuxMachine{root: os.DirFS("/"), now: now, cpus: runtime.NumCPU()}
}
