package system

import (
	"io"
	"io/fs"
	"os"

	"github.com/is-equal/dale/internal/diagnostic"
)

// maxPipeText is the limit of every text of dale.
const maxPipeText = 16 << 20

// Pipe is what the shell connects to the input of dale: a pipe, or a file after <.
type Pipe struct{ File *os.File }

// Exists is false for a terminal and for /dev/null or NUL, where nothing comes.
func (p Pipe) Exists() bool {
	if p.File == nil {
		return false
	}
	info, err := p.File.Stat()
	return err == nil && info.Mode()&fs.ModeDevice == 0
}

// Text reads all that comes, without the line break at its end.
func (p Pipe) Text() (string, error) {
	data, err := io.ReadAll(io.LimitReader(p.File, maxPipeText+1))
	if err != nil {
		return "", refused(read, "", err)
	}
	if len(data) > maxPipeText {
		return "", failure(diagnostic.TooBig, "")
	}
	return textOf(data, "")
}

// HasLeft tells if something waits that no program read. It does not wait and reads nothing.
func (p Pipe) HasLeft() bool {
	if !p.Exists() {
		return false
	}
	info, err := p.File.Stat()
	if err != nil {
		return false
	}
	if info.Mode().IsRegular() {
		// In the middle of the file, another program reads it too, as in a loop of the shell.
		at, err := p.File.Seek(0, io.SeekCurrent)
		return err == nil && at == 0 && info.Size() > 0
	}
	return waiting(p.File) > 0
}
