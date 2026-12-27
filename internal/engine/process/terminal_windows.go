package process

import (
	"os"

	"golang.org/x/sys/windows"
)

func isTerminal(f *os.File) bool {
	var mode uint32
	return windows.GetConsoleMode(windows.Handle(f.Fd()), &mode) == nil
}

// terminalState is how the console was before a program. A nil state does nothing.
type terminalState struct{ consoles []console }

type console struct {
	handle windows.Handle
	mode   uint32
}

// saveTerminal also keeps the modes of the outputs, because Windows has one mode for each.
func saveTerminal(f *os.File) *terminalState {
	s := &terminalState{}
	for _, file := range []*os.File{f, os.Stdout, os.Stderr} {
		c := console{handle: windows.Handle(file.Fd())}
		if windows.GetConsoleMode(c.handle, &c.mode) == nil {
			s.consoles = append(s.consoles, c)
		}
	}
	return s
}

// KeepTerminal remembers the modes of the console, for an end of dale that does not go through the screen.
func KeepTerminal(f *os.File) (restore func()) {
	s := saveTerminal(f)
	return func() { s.restore(nil, false) }
}

// restore does not need the program that ended, because a console has no group in the foreground.
func (s *terminalState) restore(*tree, bool) {
	if s == nil {
		return
	}
	for _, c := range s.consoles {
		_ = windows.SetConsoleMode(c.handle, c.mode)
	}
}

// StopSignals are the signals to give to Interrupt. SIGTERM is what Go makes of a closed window, a
// logoff and a shutdown.
func StopSignals() []os.Signal { return []os.Signal{os.Interrupt, windows.SIGTERM} }

// OnPause does nothing on Windows, which has no Ctrl-Z.
func (p *Programs) OnPause(before, after func()) (stop func()) { return func() {} }
