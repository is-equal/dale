package run

import "syscall"

// refusals of Linux, with the meaning that man 2 execve gives.
var refusals = []refusal{
	{err: syscall.ETXTBSY}, // the file is open to write by a process
}
