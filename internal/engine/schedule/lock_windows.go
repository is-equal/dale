package schedule

import (
	"errors"
	"io/fs"
	"os"

	"golang.org/x/sys/windows"
)

// The lock of Windows stops reads of the locked bytes, so it takes one byte far after the
// content.
func farByte() *windows.Overlapped { return &windows.Overlapped{OffsetHigh: 0x7fffffff} }

// lockFile takes the only lock of a file, and gives false at once if it is not free. The system frees it
// when the process dies. Go opens files with handles that programs do not inherit.
func lockFile(f *os.File) (bool, error) {
	const flags = windows.LOCKFILE_EXCLUSIVE_LOCK | windows.LOCKFILE_FAIL_IMMEDIATELY
	err := windows.LockFileEx(windows.Handle(f.Fd()), flags, 0, 1, 0, farByte())
	if errors.Is(err, windows.ERROR_LOCK_VIOLATION) {
		return false, nil
	}
	return err == nil, err
}

// isPrivate is never true, because the mode of a folder says nothing about its users on Windows.
func isPrivate(fs.FileInfo, int) bool { return false }

func unlockFile(f *os.File) error {
	return windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 1, 0, farByte())
}
