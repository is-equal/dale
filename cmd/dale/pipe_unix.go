//go:build unix

package main

import (
	"os"
	"os/signal"
	"syscall"
)

// ignoreBrokenPipe lets dale clean up when the program that reads its output ends first. A channel
// that nobody reads catches the signal, because an ignored one would stay ignored in the programs.
func ignoreBrokenPipe() { signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE) }
