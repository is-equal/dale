package terminal

import (
	"io/fs"
	"os"

	"github.com/charmbracelet/x/term"
)

// keyboardOf finds where the person types. When a pipe or a file takes the input of dale, it is the
// terminal itself. An input from /dev/null says that nobody answers.
func keyboardOf(in *os.File) (keyboard *os.File, found bool) {
	if term.IsTerminal(in.Fd()) {
		return in, true
	}
	info, err := in.Stat()
	if err != nil || info.Mode()&fs.ModeDevice != 0 {
		return in, false
	}
	keyboard, err = os.OpenFile(terminalPath, os.O_RDWR, 0)
	if err != nil {
		return in, false
	}
	return keyboard, true
}
