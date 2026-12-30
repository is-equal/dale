package system

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf8"

	"github.com/is-equal/dale/internal/diagnostic"
)

func FileExists(path string) (bool, error) {
	mode, found, err := look(path)
	return found && mode.IsRegular(), err
}

// Exists is also true for what is not a file or a folder, such as a named pipe.
func Exists(path string) (bool, error) {
	_, found, err := look(path)
	return found, err
}

// CanEnter tells whether a program can start in the folder.
func CanEnter(folder string) bool {
	_, err := os.Stat(folder + "/.")
	return err == nil
}

func FolderExists(path string) (bool, error) {
	mode, found, err := look(path)
	return found && mode.IsDir(), err
}

// look gives the type of what is at the path. If the system refuses to look, the answer is an error and not "no",
// because the file can be there.
func look(path string) (mode fs.FileMode, found bool, err error) {
	if path == "" {
		return 0, false, failure(diagnostic.EmptyPath, path)
	}
	info, err := os.Stat(path)
	if isMissing(err) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, refused(read, path, err)
	}
	return info.Mode(), true, nil
}

// isMissing is also true if a part of the path is a file, because a file has nothing below it.
func isMissing(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

// typeOfFile gives the type of what is at the path, and refuses a folder.
func typeOfFile(path string) (fs.FileMode, error) {
	mode, found, err := look(path)
	if err != nil {
		return 0, err
	}
	if !found {
		return 0, failure(diagnostic.FileMissing, path)
	}
	if mode.IsDir() {
		return 0, failure(diagnostic.IsFolder, path)
	}
	return mode.Type(), nil
}

// OpenToRead opens the input of a program. It takes a device such as /dev/null, and refuses a named pipe, because the
// open waits without end for a program that writes to it.
func OpenToRead(path string) (*os.File, error) {
	mode, err := typeOfFile(path)
	if err != nil {
		return nil, err
	}
	if mode&fs.ModeNamedPipe != 0 {
		return nil, refused(read, path, errors.New("it is a named pipe"))
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, refused(read, path, err)
	}
	return file, nil
}

// regularFile refuses a folder, and also a pipe or a device, which would never end.
func regularFile(path string) error {
	mode, err := typeOfFile(path)
	if err != nil {
		return err
	}
	if !mode.IsRegular() {
		return refused(read, path, errors.New("not a regular file"))
	}
	return nil
}

// maxFirstLine is more than Linux reads of the first line of a script, and as much as macOS does.
const maxFirstLine = 512

// Interpreter gives the program that the first line of a script asks for, with the \r of a CRLF that the system takes for
// a part of its name. It is empty if the file is no script or cannot be read.
func Interpreter(path string) string {
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	start, err := io.ReadAll(io.LimitReader(file, maxFirstLine))
	line, isScript := strings.CutPrefix(string(start), "#!")
	if err != nil || !isScript {
		return ""
	}
	line, _, _ = strings.Cut(line, "\n")
	program, _, _ := strings.Cut(strings.ReplaceAll(strings.TrimLeft(line, " \t"), "\t", " "), " ")
	return program
}

// IsText tells whether the start of a file is a text, and not a program of some system.
func IsText(path string) (isText, isEmpty bool) {
	file, err := os.Open(path)
	if err != nil {
		return false, false
	}
	defer file.Close()
	start, err := io.ReadAll(io.LimitReader(file, maxFirstLine))
	if err != nil {
		return false, false
	}
	return !strings.ContainsFunc(string(start), func(r rune) bool { return r < ' ' && !strings.ContainsRune("\t\r\n\f\x1b", r) }), len(start) == 0
}

// folderAbove is an error if the folder of a new file does not exist.
func folderAbove(path string) error {
	folder := filepath.ToSlash(filepath.Dir(path))
	found, err := FolderExists(folder)
	if err == nil && !found {
		return failure(diagnostic.FolderMissing, folder)
	}
	return err
}

// maxText is the limit of every text of dale.
const maxText = 16 << 20

// ReadText reads a file in UTF-8, without the line break at its end.
func ReadText(path string) (string, error) {
	if err := regularFile(path); err != nil {
		return "", err
	}
	file, err := os.Open(path)
	if err != nil {
		return "", refused(read, path, err)
	}
	defer file.Close()
	return textOf(file, path)
}

// textOf counts what comes and does not ask for the size, because it is 0 for a file of /proc and a file can grow.
func textOf(from io.Reader, path string) (string, error) {
	data, err := io.ReadAll(io.LimitReader(from, maxText+1))
	if err != nil {
		return "", refused(read, path, err)
	}
	if len(data) > maxText {
		return "", failure(diagnostic.TooBig, path)
	}
	if !utf8.Valid(data) {
		return "", failure(diagnostic.NotUTF8, path)
	}
	text, cut := strings.CutSuffix(string(data), "\n")
	if cut {
		text = strings.TrimSuffix(text, "\r")
	}
	return text, nil
}

// WriteText replaces the content of a file. With a secret in the text, only the user can read
// the file.
func WriteText(path, text string, secret bool) error {
	return put(path, text, secret, false)
}

func AppendText(path, text string, secret bool) error {
	return put(path, text, secret, true)
}

func put(path, text string, secret, atEnd bool) error {
	if err := canWrite(path); err != nil {
		return err
	}
	flags := os.O_WRONLY | os.O_CREATE
	if atEnd {
		flags |= os.O_APPEND
	}
	perm := fs.FileMode(0o666)
	if secret {
		perm = 0o600
	}
	// The file closes to others before the text goes in, so the truncation waits.
	file, err := os.OpenFile(path, flags, perm)
	if err != nil {
		return refused(written, path, err)
	}
	err = fill(file, path, text, secret, atEnd)
	if closing := file.Close(); err == nil {
		err = closing
	}
	if err != nil {
		return refused(written, path, err)
	}
	return nil
}

func fill(file *os.File, path, text string, secret, atEnd bool) error {
	if secret {
		if err := makePrivate(path); err != nil {
			return err
		}
	}
	if !atEnd {
		if err := file.Truncate(0); err != nil {
			return err
		}
	}
	_, err := file.WriteString(text)
	return err
}

func canWrite(path string) error {
	if err := folderAbove(path); err != nil {
		return err
	}
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return refused(written, path, err)
	}
	if info.IsDir() {
		return failure(diagnostic.IsFolder, path)
	}
	if !info.Mode().IsRegular() {
		return refused(written, path, errors.New("not a regular file"))
	}
	return nil
}

// CreateFolder also creates the folders above. A folder that exists is fine.
func CreateFolder(path string) error {
	isFile, err := FileExists(path)
	if err != nil {
		return err
	}
	if isFile {
		return failure(diagnostic.IsFile, path)
	}
	if err := os.MkdirAll(path, 0o777); err != nil {
		return refused(written, path, err)
	}
	return nil
}

// TemporaryFolder creates an empty folder that only the user can open.
func TemporaryFolder(base string) (string, error) {
	path, err := os.MkdirTemp(base, "dale-*")
	if err != nil {
		return "", refused(written, base, err)
	}
	if err := makePrivate(path); err != nil {
		return "", refused(written, path, err)
	}
	return filepath.ToSlash(path), nil
}
