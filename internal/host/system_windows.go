package host

import (
	"fmt"
	"runtime"

	"golang.org/x/sys/windows"
)

func Detect() System {
	major, minor, build := windows.RtlGetNtVersionNumbers()
	return System{Name: "windows", Arch: machineArch(), Distro: "windows", Version: fmt.Sprintf("%d.%d.%d", major, minor, build)}
}

// The variable PROCESSOR_ARCHITECTURE says AMD64 in an emulated process on ARM. The system
// itself knows the machine.
func machineArch() string {
	var process, machine uint16
	if err := windows.IsWow64Process2(windows.CurrentProcess(), &process, &machine); err != nil {
		return goArch(runtime.GOARCH)
	}
	switch machine {
	case 0xAA64:
		return "arm64"
	case 0x8664:
		return "amd64"
	case 0x014C:
		return "x86"
	}
	return goArch(runtime.GOARCH)
}
