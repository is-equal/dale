package docstest

import (
	"errors"
	"io"
	"os/exec"
)

const hasTerminal = false

func ownGroup(*exec.Cmd) {}

func attachTerminal(*exec.Cmd, io.Writer) (io.Writer, func(), error) {
	return nil, nil, errors.New("the runner has no terminal on Windows")
}
