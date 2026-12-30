package run_test

import "syscall"

// systemRefusals are the files that Linux does not start. Each is 126, because the file is there (language.md 3.11).
var systemRefusals = map[string]refusalCase{
	"a file that is open to write": startRefused(syscall.ETXTBSY, "Cause: "+syscall.ETXTBSY.Error(), 126),
}
