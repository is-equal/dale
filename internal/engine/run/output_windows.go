package run

import (
	"os"

	"golang.org/x/sys/windows"
)

// https://learn.microsoft.com/en-us/windows/win32/api/handleapi/nf-handleapi-compareobjecthandles
var compareObjectHandles = windows.NewLazySystemDLL("kernelbase.dll").NewProc("CompareObjectHandles")

// sameOutput tells whether two outputs go to the same place. It is false if dale does not know.
//
// Only a file has a number on Windows. For os.SameFile, all pipes, consoles and NUL are the same file, because Go gives
// each of them the number 0 (statHandle in os/stat_windows.go).
func sameOutput(a, b *os.File) bool {
	first, errA := a.Stat()
	second, errB := b.Stat()
	if errA != nil || errB != nil {
		return false
	}
	if first.Mode().IsRegular() && second.Mode().IsRegular() {
		return os.SameFile(first, second)
	}
	return isConsole(a) && isConsole(b) || sameObject(a, b)
}

// isConsole is enough to compare two outputs, because a process has at most one console:
// https://learn.microsoft.com/en-us/windows/console/allocconsole#remarks
func isConsole(f *os.File) bool {
	var mode uint32
	return windows.GetConsoleMode(windows.Handle(f.Fd()), &mode) == nil
}

// sameObject is true for the two handles that 2>&1 gives.
func sameObject(a, b *os.File) bool {
	if compareObjectHandles.Find() != nil {
		return false
	}
	same, _, _ := compareObjectHandles.Call(a.Fd(), b.Fd())
	return same != 0
}
