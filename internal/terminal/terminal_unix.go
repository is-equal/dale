//go:build unix

package terminal

import (
	"errors"
	"os"

	"github.com/charmbracelet/x/termios"
	"golang.org/x/sys/unix"
)

const terminalPath = "/dev/tty"

func enableCodes(*os.File) bool { return true }

func isReaderGone(err error) bool { return errors.Is(err, unix.EPIPE) }

// inForeground is false for "dale build &". The system stops a background program that changes the
// mode of the terminal.
func inForeground(in *os.File) bool {
	group, err := unix.IoctlGetInt(int(in.Fd()), unix.TIOCGPGRP)
	return err == nil && group == unix.Getpgrp()
}

func dropKeys(in *os.File) {
	if inForeground(in) {
		_ = flushInput(int(in.Fd()))
	}
}

// hideKeys stops only the echo, so Ctrl-C still works.
func hideKeys(in *os.File) (restore func()) {
	if !inForeground(in) {
		return func() {}
	}
	fd := int(in.Fd())
	now, err := termios.GetTermios(fd)
	if err != nil {
		return func() {}
	}
	restore = keepKeys(in)
	noEcho := map[termios.L]bool{termios.ECHO: false}
	_ = termios.SetTermios(fd, uint32(now.Ispeed), uint32(now.Ospeed), nil, nil, nil, nil, noEcho)
	return restore
}
