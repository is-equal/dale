//go:build unix

package main

import (
	"os"
	"os/signal"
	"syscall"
	"time"
)

// endByCtrlC ends dale by the signal itself. A shell shows the code 130 for it too, but only this end tells a script such
// as "dale test; dale deploy" to stop. For the first process of a container, which no signal ends, Go exits with 130 itself.
func endByCtrlC() {
	signal.Reset(os.Interrupt)
	if syscall.Kill(os.Getpid(), syscall.SIGINT) == nil {
		time.Sleep(time.Second)
	}
}
