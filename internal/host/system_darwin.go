package host

import (
	"runtime"

	"golang.org/x/sys/unix"
)

func Detect() System {
	version, _ := unix.Sysctl("kern.osproductversion")
	return System{Name: "macos", Arch: machineArch(), Distro: "macos", Version: numbers(version)}
}

// Under Rosetta the binary and uname say amd64, and only this flag says that the chip is ARM.
func machineArch() string {
	if arm, err := unix.SysctlUint32("hw.optional.arm64"); err == nil && arm == 1 {
		return "arm64"
	}
	return goArch(runtime.GOARCH)
}
