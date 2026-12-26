package system

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
)

// List gives the entries of a folder, without the hidden ones, each with the folder as written.
func List(root, folder string) ([]string, error) {
	return Glob(root, folder, "*")
}

// Glob finds the entries of a folder that match. * stands for any part of a name, and ** for any
// number of folders. A hidden name matches only a piece that starts with a dot.
func Glob(root, folder, pattern string) ([]string, error) {
	if strings.ContainsAny(pattern, "?[]{}") {
		return nil, failure(diagnostic.GlobSign, pattern)
	}
	start := Resolve(root, folder)
	if err := existingFolder(start); err != nil {
		err, _ := errors.AsType[*Error](err)
		err.Path = folder
		return nil, err
	}
	walk := walker{
		start:    start,
		segments: strings.FieldsFunc(filepath.ToSlash(pattern), func(r rune) bool { return r == '/' }),
		seen:     map[visit]bool{},
		found:    map[string]bool{},
	}
	if err := walk.match("", 0); err != nil {
		return nil, refused(read, folder, err)
	}
	found := []string{}
	for name := range walk.found {
		found = append(found, path.Join(filepath.ToSlash(folder), name))
	}
	slices.Sort(found)
	return found, nil
}

type visit struct {
	at      string
	segment int
}

type walker struct {
	start    string
	segments []string
	seen     map[visit]bool // two ** reach the same place in many ways
	found    map[string]bool
}

// match looks below at, a path from the start, for the pieces from the segment on.
func (w *walker) match(at string, segment int) error {
	if segment == len(w.segments) || w.seen[visit{at, segment}] {
		return nil
	}
	w.seen[visit{at, segment}] = true
	piece := w.segments[segment]
	last := segment == len(w.segments)-1
	if !strings.Contains(piece, "*") {
		name := path.Join(at, piece)
		_, err := os.Lstat(w.start + "/" + name)
		if errors.Is(err, fs.ErrPermission) {
			return err
		}
		if err != nil {
			return nil
		}
		return w.take(name, segment, last)
	}
	if piece == "**" {
		if err := w.match(at, segment+1); err != nil {
			return err
		}
	}
	entries, err := os.ReadDir(w.start + "/" + at)
	// A task in parallel can delete a folder during the walk.
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := w.entry(at, entry, segment, last); err != nil {
			return err
		}
	}
	return nil
}

func (w *walker) entry(at string, entry fs.DirEntry, segment int, last bool) error {
	piece := w.segments[segment]
	name := path.Join(at, entry.Name())
	if !matchesName(piece, entry.Name()) {
		return nil
	}
	if piece != "**" {
		return w.take(name, segment, last)
	}
	if last {
		w.found[name] = true
	}
	// ** does not follow a link, because a link can point to a folder above.
	if !entry.IsDir() {
		return nil
	}
	return w.match(name, segment)
}

func (w *walker) take(name string, segment int, last bool) error {
	if last {
		w.found[name] = true
		return nil
	}
	isFolder, err := FolderExists(w.start + "/" + name)
	if err != nil || !isFolder {
		return err
	}
	return w.match(name, segment+1)
}

func matchesName(pattern, name string) bool {
	if strings.HasPrefix(name, ".") && !strings.HasPrefix(pattern, ".") {
		return false
	}
	// Glob refused the other signs of path.Match, and a \ is a letter of a name.
	matched, _ := path.Match(strings.ReplaceAll(pattern, `\`, `\\`), name)
	return matched
}
