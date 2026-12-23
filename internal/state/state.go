// Package state keeps on disk what dale runs share: the history of the tasks, the claims of
// the running tasks and the named locks. Deleting its folder is safe.
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// version is in each file, because two versions of dale can run together.
const version = 1

type Store struct{ dir string }

// Open makes the folder and its parts, readable only by the user.
func Open(dir string) (*Store, error) {
	for _, part := range []string{"", "history", "claims", "locks"} {
		path := filepath.Join(dir, part)
		if err := os.MkdirAll(path, 0o700); err != nil {
			return nil, fmt.Errorf("make the state folder: %w", err)
		}
		if err := os.Chmod(path, 0o700); err != nil {
			return nil, fmt.Errorf("protect the state folder: %w", err)
		}
	}
	return &Store{dir: dir}, nil
}

// locked runs fn under the short lock of the user, over all dales.
func (s *Store) locked(fn func() error) error {
	f, err := openPrivate(filepath.Join(s.dir, "lock"))
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := lockFile(f, true); err != nil {
		return fmt.Errorf("lock the state folder: %w", err)
	}
	defer unlockFile(f)
	return fn()
}

func openPrivate(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
}

var errNewer = errors.New("written by a newer dale")

// decode reads a file of this version into data.
func decode(r io.Reader, data any) error {
	raw, err := io.ReadAll(io.LimitReader(r, 4<<20))
	if err != nil {
		return err
	}
	var header struct{ Version int }
	if err := json.Unmarshal(raw, &header); err != nil {
		return err
	}
	if header.Version > version {
		return errNewer
	}
	if header.Version != version {
		return fs.ErrInvalid
	}
	return json.Unmarshal(raw, data)
}

func decodeFile(path string, data any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return decode(f, data)
}

// rewrite changes a file in place, so that the lock on it stays.
func rewrite(f *os.File, data any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if err := f.Truncate(0); err != nil {
		return err
	}
	_, err = f.WriteAt(raw, 0)
	return err
}

// replace writes a file next to path and renames it, so that no reader sees half of it.
func replace(path string, data any) error {
	raw, err := json.Marshal(data)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "new-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // fails after the rename, which is fine
	_, writeErr := f.Write(raw)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
