//go:build darwin || linux

package sitetest

import (
	"io"
	"os/exec"
	"syscall"
	"time"
)

const hasTerminal = true

func ownGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGINT) }
}

// attachTerminal connects cmd to a new terminal. finish reads what is left and closes it.
func attachTerminal(cmd *exec.Cmd, out io.Writer) (keyboard io.Writer, finish func(), err error) {
	master, slave, err := openTerminal()
	if err != nil {
		return nil, nil, err
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGINT) }
	read := make(chan struct{})
	go func() {
		defer close(read)
		// It ends with an error when the last program closes the terminal.
		_, _ = io.Copy(out, master)
	}()
	return master, func() {
		slave.Close()
		select {
		case <-read:
		case <-time.After(time.Second):
		}
		master.Close()
	}, nil
}
