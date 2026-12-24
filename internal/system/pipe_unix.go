//go:build unix

package system

import (
	"os"

	"golang.org/x/sys/unix"
)

func waiting(pipe *os.File) int {
	count, err := unix.IoctlGetInt(int(pipe.Fd()), countWaiting)
	if err != nil {
		return 0
	}
	return count
}
