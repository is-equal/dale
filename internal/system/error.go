// Package system is the computer that dale runs on: files, environment, PATH, folders of the user
// and the system. Its paths are absolute, and the ones it gives back have / on every system.
package system

import (
	"errors"
	"io/fs"
	"os"

	"github.com/is-equal/dale/internal/diagnostic"
)

// Error is one error of the specification as data. Path is the path as the caller gave it, so a
// caller with a secret in it shows its own masked form. Error() never has the path.
type Error struct {
	ID     diagnostic.ID
	Path   string
	Verb   string // for system-refused: read, written or deleted
	Folder string // never-delete: disk, home, temporary, cache or project. no-home: home, cache or temporary. outside-fixed: the fixed folder
	Line   int    // for env-file-line
	Err    error  // the reason of the system, without the path
}

func (e *Error) Error() string { return "system: " + string(e.ID) }

func (e *Error) Unwrap() error { return e.Err }

func failure(id diagnostic.ID, path string) *Error { return &Error{ID: id, Path: path} }

const (
	read    = "read"
	written = "written"
	deleted = "deleted"
)

func refused(verb, path string, err error) *Error {
	return &Error{ID: diagnostic.SystemRefused, Path: path, Verb: verb, Err: reason(err)}
}

// reason drops the paths of an error of the system, because a path can have a secret in it.
func reason(err error) error {
	if known, ok := errors.AsType[*Error](err); ok {
		return known.Err
	}
	if pathError, ok := errors.AsType[*fs.PathError](err); ok {
		return pathError.Err
	}
	if linkError, ok := errors.AsType[*os.LinkError](err); ok {
		return linkError.Err
	}
	return err
}
