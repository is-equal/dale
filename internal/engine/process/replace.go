package process

import (
	"errors"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
)

// replacement is a new file beside the old one. It takes the place of the old one at the end.
type replacement struct {
	file   *os.File
	target string // empty: the file is a device or a pipe, and the program writes in it
}

func replace(path string) (*replacement, error) {
	old, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return createBeside(path, 0o666)
	}
	if err != nil {
		return nil, err
	}
	if !old.Mode().IsRegular() {
		f, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err != nil {
			return nil, err
		}
		return &replacement{file: f}, nil
	}
	if path, err = filepath.EvalSymlinks(path); err != nil {
		return nil, err
	}
	r, err := createBeside(path, old.Mode().Perm())
	if err != nil {
		return nil, err
	}
	// The umask can take bits away that the old file has.
	if err := os.Chmod(r.file.Name(), old.Mode().Perm()); err != nil {
		r.discard()
		return nil, err
	}
	return r, nil
}

func createBeside(path string, mode fs.FileMode) (*replacement, error) {
	name := "." + filepath.Base(path) + ".dale-" + strconv.FormatUint(rand.Uint64(), 36)
	f, err := os.OpenFile(filepath.Join(filepath.Dir(path), name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return nil, err
	}
	return &replacement{file: f, target: path}, nil
}

func (r *replacement) save() error {
	if err := r.file.Close(); err != nil {
		r.discard()
		return err
	}
	if r.target == "" {
		return nil
	}
	if err := os.Rename(r.file.Name(), r.target); err != nil {
		r.discard()
		return err
	}
	return nil
}

func (r *replacement) discard() {
	r.file.Close()
	if r.target != "" {
		_ = os.Remove(r.file.Name()) // the failure that led here is the one to say
	}
}
