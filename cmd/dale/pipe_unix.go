//go:build unix

package main

import (
	"os"
	"os/signal"
	"syscall"
	"time"
)

// ignoreBrokenPipe lets dale clean up and give its own code when the program that reads its output ends first. A channel
// that nobody reads catches the signal, because an ignored one would stay ignored in the programs.
func ignoreBrokenPipe() { signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE) }

// settleSignal is one that no program sends to dale to stop it.
const settleSignal = syscall.SIGWINCH

func (s *signals) watchSettle() { signal.Notify(s.arrived, settleSignal) }

func isSettle(one os.Signal) bool { return one == settleSignal }

// settle sends dale a signal and waits for it. The system and Go give the lower number first, so a
// Ctrl-C that the terminal sent to dale and to a program that already ended was read before it.
func (s *signals) settle() {
	select {
	case <-s.settled: // of a window that changed its size
	default:
	}
	if syscall.Kill(os.Getpid(), settleSignal) != nil {
		return
	}
	select {
	case <-s.settled:
	case <-time.After(time.Second):
	}
}
