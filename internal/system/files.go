package system

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/is-equal/dale/internal/diagnostic"
)

func FileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func FolderExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// regularFile refuses a folder, and also a pipe or a device, which would never end.
func regularFile(path string) (fs.FileInfo, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, failure(diagnostic.FileMissing, path)
	}
	if err != nil {
		return nil, refused(read, path, err)
	}
	if info.IsDir() {
		return nil, failure(diagnostic.IsFolder, path)
	}
	if !info.Mode().IsRegular() {
		return nil, refused(read, path, errors.New("not a regular file"))
	}
	return info, nil
}

func FileSize(path string) (int64, error) {
	info, err := regularFile(path)
	if err != nil {
		return 0, err
	}
	return info.Size(), nil
}

// ReadText reads a file in UTF-8, without the line break at its end.
func ReadText(path string) (string, error) {
	if _, err := regularFile(path); err != nil {
		return "", err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", refused(read, path, err)
	}
	return textOf(data, path)
}

func textOf(data []byte, path string) (string, error) {
	if !utf8.Valid(data) {
		return "", failure(diagnostic.NotUTF8, path)
	}
	text, cut := strings.CutSuffix(string(data), "\n")
	if cut {
		text = strings.TrimSuffix(text, "\r")
	}
	return text, nil
}

func SHA256(path string) (string, error) {
	if _, err := regularFile(path); err != nil {
		return "", err
	}
	file, err := os.Open(path)
	if err != nil {
		return "", refused(read, path, err)
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", refused(read, path, err)
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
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
	if !FolderExists(filepath.Dir(path)) {
		return failure(diagnostic.FolderMissing, filepath.ToSlash(filepath.Dir(path)))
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
	if FileExists(path) {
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
