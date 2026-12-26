//go:build unix

package system

import (
	"errors"

	"golang.org/x/sys/unix"
)

func otherDisk(err error) bool { return errors.Is(err, unix.EXDEV) }

// IsLinkLoop tells whether the links of a path lead only to each other, so for sure nothing is there.
func IsLinkLoop(err error) bool { return errors.Is(err, unix.ELOOP) }

// keepPrivate has nothing to do, because the mode of the copy is the mode of the source.
func keepPrivate(string, string) error { return nil }
