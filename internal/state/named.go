package state

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Holder tells who holds a named lock.
type Holder struct {
	Task  string
	Dir   string // the project
	Since time.Time
	PID   int
}

type holderFile struct {
	Version int
	Holder
}

// BusyError says that another task holds the lock. The holder is empty while it writes it.
type BusyError struct{ Holder Holder }

func (e *BusyError) Error() string { return "the lock is in use by " + e.Holder.Task }

// NamedLock is a held `lock` of the language. It is one for all projects of the user.
type NamedLock struct{ file *os.File }

// Lock takes the lock or returns a BusyError at once. The caller waits and tries again.
func (s *Store) Lock(name string, holder Holder) (*NamedLock, error) {
	// The hash keeps a name inside the folder, and keeps "db" and "DB" apart on every disk.
	sum := sha256.Sum256([]byte(name))
	f, err := openPrivate(filepath.Join(s.dir, "locks", hex.EncodeToString(sum[:16])))
	if err != nil {
		return nil, fmt.Errorf("open lock %s: %w", name, err)
	}
	free, err := lockFile(f, false)
	if err == nil && free {
		if err = rewrite(f, holderFile{version, holder}); err == nil {
			return &NamedLock{f}, nil
		}
	}
	defer f.Close()
	if err != nil {
		return nil, fmt.Errorf("take lock %s: %w", name, err)
	}
	var held holderFile
	if decode(f, &held) != nil {
		held = holderFile{}
	}
	return nil, &BusyError{held.Holder}
}

// File is for a process that must keep the lock while it lives: on unix, a process that
// inherits the file holds the lock too.
func (l *NamedLock) File() *os.File { return l.file }

// Release frees the lock, also for the processes that inherited the file.
func (l *NamedLock) Release() error {
	err := l.file.Truncate(0)
	if unlockErr := unlockFile(l.file); unlockErr != nil {
		err = unlockErr
	}
	if closeErr := l.file.Close(); err == nil {
		err = closeErr
	}
	return err
}
