package terminal

import "golang.org/x/sys/unix"

// flushInput is tcflush.
func flushInput(fd int) error { return unix.IoctlSetInt(fd, unix.TCFLSH, unix.TCIFLUSH) }
