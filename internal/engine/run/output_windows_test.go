package run

import (
	"os"
	"testing"

	"golang.org/x/sys/windows"
)

// cmd gives dale a second handle of the same pipe for 2>&1.
func TestAPipeAndItsSecondHandleAreOneOutput(t *testing.T) {
	pipe := pipeOf(t)
	var second windows.Handle
	me := windows.CurrentProcess()
	if err := windows.DuplicateHandle(me, windows.Handle(pipe.Fd()), me, &second, 0, false, windows.DUPLICATE_SAME_ACCESS); err != nil {
		t.Fatal(err)
	}
	again := os.NewFile(uintptr(second), "again")
	t.Cleanup(func() { _ = again.Close() }) // the test writes nothing
	if !sameOutput(pipe, again) {
		t.Error("two handles of one pipe are two outputs")
	}
}

// A console and NUL are both a device without a number. The test makes a console of its own, because a service has none.
func TestTheConsoleIsOneOutputAndNULIsAnother(t *testing.T) {
	_, _, _ = windows.NewLazySystemDLL("kernel32.dll").NewProc("AllocConsole").Call()
	console, again, null := opened(t, "CONOUT$"), opened(t, "CONOUT$"), opened(t, os.DevNull)
	if !sameOutput(console, again) {
		t.Error("the console opened twice is two outputs")
	}
	if sameOutput(null, console) || sameOutput(console, null) {
		t.Error("NUL and the console are one output")
	}
}
