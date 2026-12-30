//go:build linux || darwin

package process

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// runCopy becomes the program if this process has the arguments of startCopy. isCopy is false for the guardian.
func runCopy() (code int, isCopy bool) {
	if len(os.Args) <= 5 {
		return 0, false
	}
	guardian, _ := strconv.Atoi(os.Args[3])
	failure, _ := strconv.Atoi(os.Args[4])
	return becomeProgram(os.Args[2], guardian, failure, os.Args[5], os.Args[6:]), true
}

// bearCopy starts a copy that becomes the program. A copy that did not say so before it ended never ran the program.
func (t *tree) bearCopy(c Command, files [3]*os.File) (*os.ProcessState, bool, error) {
	p, became, err := startCopy(t.guardian, t.number, c, files)
	if err != nil {
		return nil, false, err
	}
	t.process, t.group = p, p.Pid
	if became || !c.Cleanup {
		return nil, true, nil
	}
	state, err := p.Wait()
	if err != nil {
		return nil, false, startError(c, err)
	}
	return state, false, nil
}

// becomes is what the copy writes right before it becomes the program.
const becomes = "+"

// startCopy starts a copy of dale that tells its pid to the guardian and then becomes the program.
// Go gives the pid to dale only when the program already runs, and somebody can kill dale before it
// tells the guardian. became is false if something ended the copy before.
func startCopy(g *guardian, number int, c Command, files [3]*os.File) (p *os.Process, became bool, err error) {
	read, write, err := os.Pipe()
	if err != nil {
		return nil, false, err
	}
	defer read.Close()
	numbers := []uintptr{files[0].Fd(), files[1].Fd(), files[2].Fd()}
	numbers, guardianFile := addFile(numbers, g.pipe)
	numbers, failureFile := addFile(numbers, write)
	args := append([]string{ownPath, GuardianArg, strconv.Itoa(number), guardianFile, failureFile, c.Path}, c.Args...)
	// Its own session takes the terminal away. A program that asks for a password then fails at once. With
	// only a group of its own, the system would stop it, and dale would wait for ever. Go blocks the signals
	// in the child until after setsid, so a signal for the group of dale ends the copy before it writes
	// becomes, and never after (syscall/exec_libc2.go and exec_linux.go, runtime_AfterForkInChild).
	pid, _, err := syscall.StartProcess(ownPath, args, &syscall.ProcAttr{
		Dir: c.Dir, Env: hide(c.Env), Files: numbers, Sys: &syscall.SysProcAttr{Setsid: true},
	})
	runtime.KeepAlive(files)
	write.Close()
	if err != nil {
		return nil, false, startError(c, err)
	}
	p, _ = os.FindProcess(pid) // it never fails on Unix
	// The copy waits if the pipe of the guardian is full.
	defer g.watch()()
	// The pipe closes without a number when the copy becomes the program.
	text, _ := io.ReadAll(read)
	failure, became := strings.CutPrefix(string(text), becomes)
	if failure == "" {
		return p, became, nil
	}
	_, _ = p.Wait()
	numberOfError, _ := strconv.Atoi(failure)
	return nil, false, startError(c, syscall.Errno(numberOfError))
}

// addFile gives a file of dale the next number that is not of the shell, because the program gets the files
// that the shell gave to dale. Each file of dale closes on exec, and those of the shell do not.
func addFile(numbers []uintptr, f *os.File) ([]uintptr, string) {
	for {
		next := uintptr(len(numbers))
		flags, err := unix.FcntlInt(next, unix.F_GETFD, 0)
		if err != nil || flags&unix.FD_CLOEXEC != 0 {
			return append(numbers, f.Fd()), strconv.Itoa(len(numbers))
		}
		numbers = append(numbers, next)
	}
}

func startError(c Command, err error) error {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		err = errno
	}
	return &os.PathError{Op: "fork/exec", Path: c.Path, Err: err}
}

// becomeProgram runs in the copy. It gives back a code only if the program cannot start.
func becomeProgram(number string, guardian, failure int, path string, args []string) int {
	// A program that holds the pipe of the guardian hides the end of dale from it.
	syscall.CloseOnExec(guardian)
	syscall.CloseOnExec(failure)
	// This fails only if the guardian is dead. dale still stops the programs itself.
	_, _ = syscall.Write(guardian, fmt.Appendf(nil, "began %s %d\n", number, os.Getpid()))
	_, _ = syscall.Write(failure, []byte(becomes))
	err := syscall.Exec(path, append([]string{path}, args...), show(os.Environ()))
	var errno syscall.Errno
	errors.As(err, &errno)
	_, _ = syscall.Write(failure, []byte(strconv.Itoa(int(errno))))
	return 1
}

// hide puts a number before each variable, because the copy must not obey one that is for the
// program, for example GODEBUG. Go also drops a name that comes twice.
func hide(env []string) []string {
	hidden := make([]string, len(env))
	for i, variable := range env {
		hidden[i] = strconv.Itoa(i) + ":" + variable
	}
	return hidden
}

func show(hidden []string) []string {
	env := make([]string, len(hidden))
	for i, variable := range hidden {
		_, env[i], _ = strings.Cut(variable, ":")
	}
	return env
}
