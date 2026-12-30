package run_test

import "syscall"

// systemRefusals are the files that macOS does not start. Each is 126, because the file is there (language.md 3.11).
var systemRefusals = map[string]refusalCase{
	"a file that is open to write": startRefused(syscall.ETXTBSY, "Cause: "+syscall.ETXTBSY.Error(), 126),
	"a binary of another CPU":      startRefused(syscall.EBADARCH, "Cause: "+syscall.EBADARCH.Error(), 126),
	"a bad executable":             startRefused(syscall.EBADEXEC, "Cause: "+syscall.EBADEXEC.Error(), 126),
	"a Mach-O file that is broken": startRefused(syscall.EBADMACHO, "Cause: "+syscall.EBADMACHO.Error(), 126),
}
