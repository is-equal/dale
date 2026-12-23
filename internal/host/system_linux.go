package host

import (
	"debug/elf"
	"os"
	"runtime"

	"golang.org/x/sys/unix"
)

func Detect() System {
	data, err := os.ReadFile("/etc/os-release")
	if err != nil {
		data, _ = os.ReadFile("/usr/lib/os-release")
	}
	distro, version := parseOSRelease(string(data))
	return System{Name: "linux", Arch: machineArch(), Distro: distro, Version: version}
}

// machineArch reads a program of the system, because the kernel can be 64-bit under a 32-bit
// system.
func machineArch() string {
	var u unix.Utsname
	_ = unix.Uname(&u)
	kernel := unix.ByteSliceToString(u.Machine[:])
	for _, program := range []string{"/bin/sh", "/usr/bin/env", "/sbin/init"} {
		file, err := elf.Open(program)
		if err != nil {
			continue
		}
		arch := linuxArch(file.Machine, file.Class, file.Data, kernel)
		file.Close()
		if arch != "" {
			return arch
		}
	}
	return goArch(runtime.GOARCH)
}
