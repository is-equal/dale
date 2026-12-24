package terminal

import (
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
