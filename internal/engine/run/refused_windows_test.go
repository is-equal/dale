package run_test

import "golang.org/x/sys/windows"

// systemRefusals are the files that Windows does not start. Each is 126, because the file is there (language.md 3.11).
// The words of Windows have %1 in the place of the file, so dale says it.
var systemRefusals = map[string]refusalCase{
	"a file of a bad format":               startRefused(windows.ERROR_BAD_FORMAT, "Cause: the file cannot run on this system", 126),
	"a file without the mark of a program": startRefused(windows.ERROR_INVALID_EXE_SIGNATURE, "Cause: the file cannot run on this system", 126),
	"a program marked invalid":             startRefused(windows.ERROR_EXE_MARKED_INVALID, "Cause: the file cannot run on this system", 126),
	"a file that is not a program":         startRefused(windows.ERROR_BAD_EXE_FORMAT, "Cause: the file cannot run on this system", 126),
	"a program of another CPU":             startRefused(windows.ERROR_EXE_MACHINE_TYPE_MISMATCH, "Cause: the file cannot run on this system", 126),
}
