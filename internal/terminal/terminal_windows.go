package terminal

import (
	"errors"
	"os"

	"golang.org/x/sys/windows"
)

const terminalPath = "CONIN$"

// enableCodes makes an old console read the control codes. It is false if the console cannot.
func enableCodes(f *os.File) bool {
	var mode uint32
	handle := windows.Handle(f.Fd())
	if err := windows.GetConsoleMode(handle, &mode); err != nil {
		return false
	}
	return windows.SetConsoleMode(handle, mode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING) == nil
}

// isReaderGone knows the two errors of a pipe: the reader closed its end, or closes it now.
func isReaderGone(err error) bool {
	return errors.Is(err, windows.ERROR_BROKEN_PIPE) || errors.Is(err, windows.ERROR_NO_DATA)
}

func hasNoReader(*os.File) bool { return false }

func inForeground(*os.File) bool { return true }

func dropKeys(in *os.File) { _ = windows.FlushConsoleInputBuffer(windows.Handle(in.Fd())) }

func hideKeys(in *os.File) (restore func()) {
	var mode uint32
	handle := windows.Handle(in.Fd())
	if err := windows.GetConsoleMode(handle, &mode); err != nil {
		return func() {}
	}
	_ = windows.SetConsoleMode(handle, mode&^windows.ENABLE_ECHO_INPUT)
	return func() { _ = windows.SetConsoleMode(handle, mode) }
}
