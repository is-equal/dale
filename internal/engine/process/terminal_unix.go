//go:build unix

package process

import (
	"os"
	"os/signal"
	"time"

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

// restore takes the terminal back from what the program left there. After a Ctrl-Z without a fg, it changes
// nothing while a living group of others has the terminal, because after bg that group is the shell.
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

// pauseLimit is how long dale waits for the system to stop it.
const pauseLimit = 200 * time.Millisecond

// OnPause calls before when Ctrl-Z stops dale, and after when it goes on. The pause ends only with fg, because after bg
// the terminal is of the shell. A shell gives the terminal first and then sends SIGCONT, also for a fg after a bg.
func (p *Programs) OnPause(before, after func()) (stop func()) {
	signals, resumed := make(chan os.Signal, 8), make(chan os.Signal, 8)
	signal.Notify(signals, unix.SIGTSTP)
	signal.Notify(resumed, unix.SIGCONT)
	ended := make(chan struct{})
	endPause := func() {
		if hasTerminal := saveTerminal(p.options.Keyboard) != nil; hasTerminal {
			p.paused.Store(false)
		}
	}
	go func() {
		for {
			select {
			case <-ended:
				return
			case <-resumed:
				endPause()
			case <-signals:
				before()
				p.paused.Store(true)
				if stopSelf(resumed) {
					endPause()
				} else {
					p.paused.Store(false)
				}
				after()
			}
		}
	}()
	return func() {
		signal.Stop(signals)
		signal.Stop(resumed)
		close(ended)
	}
}

// stopSelf stops dale until a SIGCONT, and tells whether that happened. The system ignores a SIGTTIN if no shell is there
// to continue dale, as in "docker run -it" or in a script. After a SIGSTOP, dale would stay there for ever, and a Ctrl-C
// would do nothing. A SIGTSTP follows the same rule, but Go never gives it back to the system after a Notify.
func stopSelf(resumed <-chan os.Signal) bool {
	_ = unix.Kill(os.Getpid(), unix.SIGTTIN)
	// The first limit can pass while dale is stopped, and then the SIGCONT comes in the second one.
	for range 2 {
		select {
		case <-resumed:
			return true
		case <-time.After(pauseLimit):
		}
	}
	return false
}
