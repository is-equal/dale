//go:build unix

package main

import (
	"os"
	"syscall"
)

// codeOf gives the code as a shell shows it, also for a program that a signal ended.
func codeOf(state *os.ProcessState) int {
	if status := state.Sys().(syscall.WaitStatus); status.Signaled() {
		return 128 + int(status.Signal())
	}
	return state.ExitCode()
}
