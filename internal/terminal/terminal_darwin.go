package terminal

import "golang.org/x/sys/unix"

// flushInput is tcflush. TIOCFLUSH takes FREAD of sys/fcntl.h for the input.
func flushInput(fd int) error {
	const fread = 1
	return unix.IoctlSetPointerInt(fd, unix.TIOCFLUSH, fread)
}
