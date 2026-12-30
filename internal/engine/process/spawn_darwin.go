package process

import (
	"cmp"
	"os"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Go cannot start a program that waits, but the library of macOS can. spawn_darwin.s has the other half of
// these calls without cgo, as in schedule/machine_darwin.go.

//go:cgo_import_dynamic libc_posix_spawn posix_spawn "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic libc_posix_spawnattr_init posix_spawnattr_init "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic libc_posix_spawnattr_setflags posix_spawnattr_setflags "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic libc_posix_spawnattr_destroy posix_spawnattr_destroy "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic libc_posix_spawn_file_actions_init posix_spawn_file_actions_init "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic libc_posix_spawn_file_actions_adddup2 posix_spawn_file_actions_adddup2 "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic libc_posix_spawn_file_actions_addchdir_np posix_spawn_file_actions_addchdir_np "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic libc_posix_spawn_file_actions_destroy posix_spawn_file_actions_destroy "/usr/lib/libSystem.B.dylib"

//go:linkname syscall_syscall6 syscall.syscall6
func syscall_syscall6(fn, a1, a2, a3, a4, a5, a6 uintptr) (r1, r2 uintptr, err syscall.Errno)

var (
	spawnAddress                                                            uintptr
	attributesInitAddress, attributesFlagsAddress, attributesDestroyAddress uintptr
	actionsInitAddress, actionsDup2Address, actionsFolderAddress            uintptr
	actionsDestroyAddress                                                   uintptr
)

const spawnFlags = 0x0080 | 0x0400 // START_SUSPENDED and SETSID, sys/spawn.h

// GuardianMain waits for the end of dale and gives back the exit code of the guardian. With the arguments of
// startCopy, it becomes a program.
func GuardianMain() int {
	if code, isCopy := runCopy(); isCopy {
		return code
	}
	if closed := guard(); !closed {
		killPaused()
	}
	return 0
}

// killPaused is for the programs that dale started and did not tell to the guardian yet. Each one still waits
// for the signal of startAlone. The guardian is a child of dale too, so both have the same parent. An older
// child is not of dale: a script started it and then became dale with exec, which keeps the number.
func killPaused() {
	guardian, dale := numbersOf(os.Getpid())
	// By the real user, because the effective one of a program like sudo is root.
	infos, err := unix.SysctlKinfoProcSlice("kern.proc.ruid", os.Getuid())
	if err != nil || dale == 0 {
		return
	}
	for i := range infos {
		p, group := &infos[i].Proc, &infos[i].Eproc
		if p.P_stat != stoppedState || group.Flag&leadsSession == 0 {
			continue
		}
		if own, parent := numbersOf(int(p.P_pid)); parent == dale && own > guardian {
			_ = unix.Kill(int(p.P_pid), unix.SIGKILL)
		}
	}
}

// bear starts a program that waits, tells its group to the guardian, and then lets it run. A program of the cleanup starts
// as a copy, which is about 4 ms slower, because only the copy shows for sure that a Ctrl-C ended it before its birth. A copy
// from a file that an update changed is another version, so then the program of the cleanup starts here too.
func (t *tree) bear(c Command, files [3]*os.File) (*os.ProcessState, bool, error) {
	if c.Cleanup && t.guardian.isOwnFile() {
		return t.bearCopy(c, files)
	}
	pid, err := spawnPaused(c, files)
	if err != nil {
		return nil, false, startError(c, err)
	}
	t.process, _ = os.FindProcess(pid) // it never fails on Unix
	t.group = pid
	t.guardian.began(t) // with the same number, so it takes the place of a lost one
	_ = unix.Kill(pid, unix.SIGCONT)
	return nil, true, nil
}

func spawnPaused(c Command, files [3]*os.File) (int, error) {
	path, noPath := syscall.BytePtrFromString(c.Path)
	folder, noFolder := syscall.BytePtrFromString(c.Dir)
	args, noArgs := syscall.SlicePtrFromStrings(append([]string{c.Path}, c.Args...))
	env, noEnv := syscall.SlicePtrFromStrings(c.Env)
	if err := cmp.Or(noPath, noFolder, noArgs, noEnv); err != nil {
		return 0, err
	}
	limits := fileLimits()

	var attributes, actions uintptr // the library puts a pointer in each one
	defer func() {
		_ = call(actionsDestroyAddress, &actions, 0, 0)
		_ = call(attributesDestroyAddress, &attributes, 0, 0)
	}()
	err := cmp.Or(
		call(attributesInitAddress, &attributes, 0, 0),
		call(attributesFlagsAddress, &attributes, spawnFlags, 0),
		call(actionsInitAddress, &actions, 0, 0),
	)
	if c.Dir != "" {
		err = cmp.Or(err, call(actionsFolderAddress, &actions, uintptr(unsafe.Pointer(folder)), 0))
	}
	for number, file := range files {
		from := int(file.Fd())
		if uint64(from) > limits.program.Cur/2 {
			// dale has many programs at once. A higher limit for the next ones is better than a failure.
			_ = syscall.Setrlimit(syscall.RLIMIT_NOFILE, &limits.dale)
		}
		if from <= number {
			// An action before this one put another file in this number, or it is the number that the file
			// has already, and then it closes when the program starts.
			moved, failed := unix.FcntlInt(uintptr(from), unix.F_DUPFD_CLOEXEC, len(files))
			if failed != nil {
				return 0, failed
			}
			defer unix.Close(moved)
			from = moved
		}
		err = cmp.Or(err, call(actionsDup2Address, &actions, uintptr(from), uintptr(number)))
	}
	if err != nil {
		return 0, err
	}

	var pid int32
	// A new pipe of Go does not close in a program for a moment, and Go makes it with this lock.
	syscall.ForkLock.Lock()
	code, _, _ := syscall_syscall6(spawnAddress, uintptr(unsafe.Pointer(&pid)), uintptr(unsafe.Pointer(path)),
		uintptr(unsafe.Pointer(&actions)), uintptr(unsafe.Pointer(&attributes)),
		uintptr(unsafe.Pointer(&args[0])), uintptr(unsafe.Pointer(&env[0])))
	syscall.ForkLock.Unlock()
	runtime.KeepAlive(folder)
	runtime.KeepAlive(files)
	if code != 0 {
		return 0, syscall.Errno(code)
	}
	return int(pid), nil
}

// call is for the functions that change an object of the library.
func call(function uintptr, object *uintptr, a, b uintptr) error {
	code, _, _ := syscall_syscall6(function, uintptr(unsafe.Pointer(object)), a, b, 0, 0, 0)
	if code != 0 {
		return syscall.Errno(code)
	}
	return nil
}

// fileLimits gives the limit of open files that Go raised for dale and the one from before, and puts the last
// one back, because a program of posix_spawn gets the limit of dale. Go has no function for that, but it does
// so before it becomes another program, also if that fails, and a folder is never a program.
var fileLimits = sync.OnceValue(func() (limits struct{ dale, program syscall.Rlimit }) {
	_ = syscall.Getrlimit(syscall.RLIMIT_NOFILE, &limits.dale)
	_ = syscall.Exec("/", nil, nil)
	_ = syscall.Getrlimit(syscall.RLIMIT_NOFILE, &limits.program)
	return limits
})
