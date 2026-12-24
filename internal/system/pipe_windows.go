package system

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

var peekNamedPipe = windows.NewLazySystemDLL("kernel32.dll").NewProc("PeekNamedPipe")

func waiting(pipe *os.File) int {
	var count uint32
	done, _, _ := peekNamedPipe.Call(pipe.Fd(), 0, 0, 0, uintptr(unsafe.Pointer(&count)), 0)
	if done == 0 {
		return 0
	}
	return int(count)
}
