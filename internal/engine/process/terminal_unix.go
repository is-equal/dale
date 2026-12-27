//go:build unix

package process

import (
	"os"
	"os/signal"

	"golang.org/x/sys/unix"
)

func isTerminal(f *os.File) bool {
	_, err := unix.IoctlGetTermios(int(f.Fd()), readTerminal)
	return err == nil
}

// terminalState is how the terminal was before a program. A nil state does nothing.
type terminalState struct {
	fd    int
	modes unix.Termios
	group int
}

// saveTerminal gives nothing if dale is in the background, because the terminal is then of another
// program.
func saveTerminal(f *os.File) *terminalState {
	fd := int(f.Fd())
	modes, err := unix.IoctlGetTermios(fd, readTerminal)
	if err != nil {
		return nil
	}
	group, err := unix.IoctlGetInt(fd, unix.TIOCGPGRP)
	if err != nil || group != unix.Getpgrp() {
		return nil
	}
	return &terminalState{fd: fd, modes: *modes, group: group}
}

// KeepTerminal remembers the mode of the terminal, for an end of dale that does not go through the screen. The
// restore does nothing in the background, because the system stops a process that changes the mode there.
func KeepTerminal(f *os.File) (restore func()) {
	s := saveTerminal(f)
	return func() {
		if s == nil {
			return
		}
		if group, err := unix.IoctlGetInt(s.fd, unix.TIOCGPGRP); err == nil && group == s.group {
			_ = unix.IoctlSetTermios(s.fd, writeTerminal, &s.modes)
		}
	}
}

// restore takes the terminal back from what the program left there. If a Ctrl-Z stopped dale while the program ran, it
// changes nothing while a living group of others has the terminal, because after bg that group is the shell.
func (s *terminalState) restore(ended *tree, wasPaused bool) {
	if s == nil {
		return
	}
	group, err := unix.IoctlGetInt(s.fd, unix.TIOCGPGRP)
	if err != nil {
		return
	}
	if group != s.group {
		if wasPaused && !ended.leftTerminalTo(group) {
			return
		}
		s.takeBack()
	}
	_ = unix.IoctlSetTermios(s.fd, writeTerminal, &s.modes)
}

// takeBack ignores SIGTTOU for a moment, because the system stops a process that takes the terminal
// from the background.
func (s *terminalState) takeBack() {
	signal.Ignore(unix.SIGTTOU)
	defer signal.Reset(unix.SIGTTOU)
	_ = unix.IoctlSetPointerInt(s.fd, unix.TIOCSPGRP, s.group)
}

// StopSignals are the signals to give to Interrupt. One that is ignored stays ignored, because nohup
// and a background job of a shell ask for that. Without SIGQUIT here, Go ends dale at once and on exit does not run.
func StopSignals() []os.Signal {
	stops := []os.Signal{unix.SIGTERM}
	for _, s := range []os.Signal{unix.SIGINT, unix.SIGHUP, unix.SIGQUIT} {
		if !signal.Ignored(s) {
			stops = append(stops, s)
		}
	}
	return stops
}

// OnPause calls before when Ctrl-Z stops dale, and after when it goes on.
func (p *Programs) OnPause(before, after func()) (stop func()) {
	presses := make(chan os.Signal, 1)
	signal.Notify(presses, unix.SIGTSTP)
	go func() {
		for range presses {
			before()
			p.paused.Store(true)
			_ = unix.Kill(os.Getpid(), unix.SIGSTOP)
			after()
		}
	}()
	return func() {
		signal.Stop(presses)
		close(presses)
	}
}
