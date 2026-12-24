//go:build unix

package schedule

import (
	"errors"
	"os"
	"syscall"
)

// lockFile takes the only lock of a file, and gives false at once if it is not free. The system frees it
// when the process dies. Go opens files with close-on-exec, so the programs that dale starts do not keep
// it.
func lockFile(f *os.File) (bool, error) {
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		switch {
		case err == nil:
			return true, nil
		case errors.Is(err, syscall.EWOULDBLOCK):
			return false, nil
		case !errors.Is(err, syscall.EINTR):
			return false, err
		}
	}
}

func unlockFile(f *os.File) error { return syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }
