package host

import (
	"debug/elf"
	"strings"
)

// System is what @system, @system_arch, @system_name and @system_version hold.
type System struct {
	Name    string // macos, linux or windows
	Arch    string // of the machine, not of the dale binary
	Distro  string // @system_name
	Version string // empty when the system has none, which is nil
}

// goArch names an architecture of Go as dale does. Go has one arm for every version of it.
func goArch(arch string) string {
	switch arch {
	case "386":
		return "x86"
	case "arm":
		return "armv7"
	}
	return arch
}

// linuxArch names the architecture of the programs of a Linux, from the ELF header of one of
// them and from uname -m. A 32-bit system on a 64-bit kernel gives the 32-bit name.
func linuxArch(machine elf.Machine, class elf.Class, data elf.Data, uname string) string {
	little := data == elf.ELFDATA2LSB
	switch machine {
	case elf.EM_X86_64:
		return "amd64"
	case elf.EM_AARCH64:
		return "arm64"
	case elf.EM_386:
		return "x86"
	case elf.EM_ARM:
		// On a 64-bit kernel, uname does not name the version of a 32-bit ARM.
		for _, version := range []string{"armv5", "armv6"} {
			if strings.HasPrefix(uname, version) {
				return version
			}
		}
		return "armv7"
	case elf.EM_RISCV:
		return "riscv64"
	case elf.EM_LOONGARCH:
		return "loong64"
	case elf.EM_S390:
		return "s390x"
	case elf.EM_PPC64:
		if little {
			return "ppc64le"
		}
		return "ppc64"
	case elf.EM_MIPS:
		name := "mips"
		if class == elf.ELFCLASS64 {
			name = "mips64"
		}
		if little {
			name += "le"
		}
		return name
	}
	return ""
}

// parseOSRelease gives the ID and the VERSION_ID of /etc/os-release.
func parseOSRelease(data string) (distro, version string) {
	for line := range strings.SplitSeq(data, "\n") {
		name, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok {
			continue
		}
		if len(value) > 1 && (value[0] == '"' || value[0] == '\'') {
			value = strings.Trim(value, value[:1])
		}
		switch name {
		case "ID":
			distro = value
		case "VERSION_ID":
			version = numbers(value)
		}
	}
	if distro == "" {
		distro = "linux"
	}
	return distro, version
}

// numbers keeps the numbers at the start of a version, such as 24.04 of "24.04-rc".
func numbers(version string) string {
	end := len(version) - len(strings.TrimLeft(version, "0123456789."))
	return strings.Trim(version[:end], ".")
}
