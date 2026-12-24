package process

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"syscall"
)

// The files that the copy of dale gets after the three of the program.
const (
	guardianFile = 3
	failureFile  = 4
)

// GuardianMain waits for the end of dale and gives back the exit code of the guardian. With a number
// and a program as arguments, it becomes that program.
func GuardianMain() int {
	if len(os.Args) > 3 {
		return becomeProgram(os.Args[2], os.Args[3], os.Args[4:])
	}
	guard()
	return 0
}

// ownSession takes the terminal away. A program that asks for a password then fails at once. With
// only a group of its own, the system would stop it, and dale would wait for ever.
func ownSession() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true} }

func (t *tree) startAlone(c Command, files [3]*os.File) error {
	if _, err := os.Stat(ownPath); err != nil {
		return t.startDirect(c, files)
	}
	p, err := startCopy(t.guardian, t.number, c, files)
	if err != nil {
		return err
	}
	t.process, t.group = p, p.Pid
	return nil
}

// startDirect is for a system without /proc. The guardian knows the program only after it runs, but a
// deploy that stops in the middle is worse.
func (t *tree) startDirect(c Command, files [3]*os.File) error {
	p, err := os.StartProcess(c.Path, append([]string{c.Path}, c.Args...), &os.ProcAttr{
		Dir: c.Dir, Env: c.Env, Files: files[:], Sys: ownSession(),
	})
	if err != nil {
		return err
	}
	t.process, t.group = p, p.Pid
	t.guardian.began(t)
	return nil
}

// startCopy starts a copy of dale that tells its pid to the guardian and then becomes the program.
// Go gives the pid to dale only when the program already runs, and somebody can kill dale before it
// tells the guardian.
func startCopy(g *guardian, number int, c Command, files [3]*os.File) (*os.Process, error) {
	read, write, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer read.Close()
	args := append([]string{ownPath, GuardianArg, strconv.Itoa(number), c.Path}, c.Args...)
	p, err := os.StartProcess(ownPath, args, &os.ProcAttr{
		Dir: c.Dir, Env: hide(c.Env), Files: append(files[:], g.pipe, write), Sys: ownSession(),
	})
	write.Close()
	if err != nil {
		return nil, startError(c, err)
	}
	// The pipe closes without a text when the copy becomes the program.
	failure, _ := io.ReadAll(read)
	if len(failure) == 0 {
		return p, nil
	}
	_, _ = p.Wait()
	numberOfError, _ := strconv.Atoi(string(failure))
	return nil, startError(c, syscall.Errno(numberOfError))
}

func startError(c Command, err error) error {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		err = errno
	}
	return &os.PathError{Op: "fork/exec", Path: c.Path, Err: err}
}

// becomeProgram runs in the copy. It gives back a code only if the program cannot start.
func becomeProgram(number, path string, args []string) int {
	// A program that holds the pipe of the guardian hides the end of dale from it.
	syscall.CloseOnExec(guardianFile)
	syscall.CloseOnExec(failureFile)
	// This fails only if somebody killed the guardian. dale still stops the programs itself.
	_, _ = syscall.Write(guardianFile, fmt.Appendf(nil, "began %s %d\n", number, os.Getpid()))
	err := syscall.Exec(path, append([]string{path}, args...), show(os.Environ()))
	var errno syscall.Errno
	errors.As(err, &errno)
	_, _ = syscall.Write(failureFile, []byte(strconv.Itoa(int(errno))))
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
