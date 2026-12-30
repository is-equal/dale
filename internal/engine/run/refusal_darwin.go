package run

import "syscall"

// refusals of macOS, with the meaning that sys/errno.h gives. ETXTBSY is also in man 2 execve. The kernel gives EBADARCH,
// and not ENOEXEC, for a Mach-O file of another CPU.
var refusals = []refusal{
	{err: syscall.ETXTBSY},   // Text file busy: the file is open to write
	{err: syscall.EBADEXEC},  // Bad executable
	{err: syscall.EBADARCH},  // Bad CPU type in executable
	{err: syscall.EBADMACHO}, // Malformed Macho file
}
