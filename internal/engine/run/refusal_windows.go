package run

import "golang.org/x/sys/windows"

// refusals of Windows, with the number and the text of
// https://learn.microsoft.com/en-us/windows/win32/debug/system-error-codes--0-499-
var refusals = []refusal{
	{windows.ERROR_BAD_FORMAT, true},                // 11: An attempt was made to load a program with an incorrect format.
	{windows.ERROR_INVALID_EXE_SIGNATURE, true},     // 191: Cannot run %1 in Win32 mode.
	{windows.ERROR_EXE_MARKED_INVALID, true},        // 192: The operating system cannot run %1.
	{windows.ERROR_BAD_EXE_FORMAT, true},            // 193: %1 is not a valid Win32 application.
	{windows.ERROR_EXE_MACHINE_TYPE_MISMATCH, true}, // 216: This version of %1 is not compatible with the version of Windows
}
