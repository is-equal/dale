package schedule

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"
)

// version is in each file, because two versions of dale can run together.
const version = 1

const (
	// A dale holds the short lock for some milliseconds. A longer wait means that it cannot go on, for
	// example because a Ctrl-Z came at that moment.
	longestLockWait = 2 * time.Second
	// After a Ctrl-C, the last writes can still meet another dale that is only busy.
	lastLockWait = 100 * time.Millisecond
)

var (
	ErrBusy    = errors.New("another dale keeps the lock of the folder, so this one does not see its tasks")
	ErrStopped = errors.New("dale stops")
)

type Store struct {
	dir  string
	stop <-chan struct{}
	// stuck is true after a wait for the short lock that did not work. Until the lock is free, dale then
	// tries only once, because each task would wait again.
	stuck atomic.Bool
}

// OpenStore makes the folder and its parts, readable only by the user. After stop closes, nothing waits
// long for another dale.
func OpenStore(dir string, stop <-chan struct{}) (*Store, error) {
	for _, part := range []string{"", "history", "claims", "locks"} {
		path := filepath.Join(dir, part)
		// dale changes the mode of a part, and a link can point to a folder of the person. On Windows a junction has the
		// mode of no folder and no link.
		if info, err := os.Lstat(path); part != "" && err == nil && !info.IsDir() {
			return nil, &fs.PathError{Op: "open", Path: path, Err: errors.New("it is a link or a file, and dale needs a folder of its own")}
		}
		if err := os.MkdirAll(path, 0o700); err != nil {
			return nil, fmt.Errorf("make the state folder: %w", err)
		}
		if info, err := os.Stat(path); err == nil && isPrivate(info, os.Geteuid()) {
			continue
		}
		if err := os.Chmod(path, 0o700); err != nil {
			return nil, fmt.Errorf("protect the state folder: %w", err)
		}
	}
	return &Store{dir: dir, stop: stop}, nil
}

// locked runs fn under the short lock of the user, over all dales. fn must not wait for anything but the
// disk, because all the dales of the user wait for it. The error is ErrBusy or ErrStopped if the lock does
// not come free in time.
func (s *Store) locked(fn func() error) error {
	f, err := openPrivate(filepath.Join(s.dir, "lock"))
	if err != nil {
		return err
	}
	defer f.Close()
	if err := s.lock(f); err != nil {
		return fmt.Errorf("lock the state folder: %w", err)
	}
	defer func() { _ = unlockFile(f) }() // the close of the file frees the lock too
	return fn()
}

// lock asks again and again, because no system can end a blocking wait for a file lock from outside.
func (s *Store) lock(f *os.File) error {
	limit, stop := time.After(longestLockWait), s.stop
	for pause := time.Millisecond; ; pause = min(2*pause, 20*time.Millisecond) {
		free, err := lockFile(f)
		if err != nil {
			return err
		}
		if free {
			s.stuck.Store(false)
			return nil
		}
		if s.stuck.Load() {
			return s.refusal()
		}
		select {
		case <-limit:
			s.stuck.Store(true)
		case <-stop:
			limit, stop = time.After(lastLockWait), nil
		case <-time.After(pause):
		}
	}
}

func (s *Store) refusal() error {
	select {
	case <-s.stop:
		return ErrStopped
	default:
		return ErrBusy
	}
}

// written gives the files of a part that a dale wrote: the regular ones whose name has its form. dale removes no other.
func written(dir string, hasForm func(name string) bool) ([]os.DirEntry, error) {
	entries, err := os.ReadDir(dir)
	return slices.DeleteFunc(entries, func(e os.DirEntry) bool { return !e.Type().IsRegular() || !hasForm(e.Name()) }), err
}

// isOf tells whether a text has letters, and only these.
func isOf(text, letters string) bool { return text != "" && strings.Trim(text, letters) == "" }

// openPrivate opens a file that dale writes in, and never what a link in its place leads to, because dale empties the
// file.
func openPrivate(path string) (*os.File, error) {
	folder, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	defer folder.Close()
	name := filepath.Base(path)
	// Two calls and not O_CREATE alone, because openat of macOS says that the file does not exist when two dales create it
	// together: https://go.dev/issue/81246
	file, err := folder.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		file, err = folder.OpenFile(name, os.O_RDWR, 0)
	}
	// After the open, so that a link that comes and goes does not pass. The root lets in a link to a file beside this one.
	if info, lookErr := folder.Lstat(name); lookErr == nil && !info.Mode().IsRegular() {
		if err == nil {
			file.Close()
		}
		return nil, &fs.PathError{Op: "open", Path: path, Err: errors.New("it is a link or a folder, and dale needs a file of its own")}
	}
	if refused, ok := errors.AsType[*fs.PathError](err); ok {
		refused.Path = path // the root gives only the name
	}
	return file, err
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

// isPlainFile comes before an open, because a named pipe in the place of a file holds dale until somebody writes to it.
func isPlainFile(path string) error {
	info, err := os.Stat(path)
	if err == nil && !info.Mode().IsRegular() {
		return fs.ErrInvalid
	}
	return err
}

func decodeFile(path string, data any) error {
	if err := isPlainFile(path); err != nil {
		return err
	}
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
	defer func() { _ = os.Remove(f.Name()) }() // fails after the rename, which is fine
	_, writeErr := f.Write(raw)
	if err := errors.Join(writeErr, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
