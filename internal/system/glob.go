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
	return Glob(root, folder, "*", func() error { return nil })
}

// Glob finds the entries of a folder that match. * stands for any part of a name, and ** for any
// number of folders. A / at the end asks for only folders. A hidden name matches only a piece that starts with a dot. It asks over in each
// folder and ends at its first error, because the search of a whole disk takes minutes.
func Glob(root, folder, pattern string, over func() error) ([]string, error) {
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
		folder:      folder,
		over:        over,
		start:       start,
		segments:    strings.FieldsFunc(filepath.ToSlash(pattern), func(r rune) bool { return r == '/' }),
		onlyFolders: strings.HasSuffix(filepath.ToSlash(pattern), "/"),
		seen:        map[visit]bool{},
		found:       map[string]bool{},
	}
	if err := walk.match("", 0); err != nil {
		return nil, err
	}
	found := []string{}
	for name := range walk.found {
		found = append(found, below(folder, name))
	}
	slices.Sort(found)
	return found, nil
}

type visit struct {
	at      string
	segment int
}

type walker struct {
	folder   string // start as the caller wrote it
	over     func() error
	start    string
	segments []string
	// onlyFolders leaves the files out, as */ does in a shell, because rm -rf over the list would delete them.
	onlyFolders bool
	seen        map[visit]bool // two ** reach the same place in many ways
	found       map[string]bool
}

// match looks below at, a path from the start, for the pieces from the segment on.
func (w *walker) match(at string, segment int) error {
	if segment == len(w.segments) || w.seen[visit{at, segment}] {
		return nil
	}
	w.seen[visit{at, segment}] = true
	if err := w.over(); err != nil {
		return err
	}
	if err := w.enter(at); err != nil {
		return w.ignoreMissing(at, err)
	}
	piece := w.segments[segment]
	last := segment == len(w.segments)-1
	if !strings.Contains(piece, "*") {
		name := below(at, piece)
		if _, err := os.Lstat(w.start + "/" + name); err != nil {
			return w.ignoreMissing(name, err)
		}
		return w.take(name, segment, last)
	}
	if piece == "**" {
		if err := w.match(at, segment+1); err != nil {
			return err
		}
	}
	entries, err := os.ReadDir(w.start + "/" + at)
	if err != nil {
		return w.ignoreMissing(at, err)
	}
	for _, entry := range entries {
		if err := w.entry(at, entry, segment, last); err != nil {
			return err
		}
	}
	return nil
}

// enter is an error for a folder that shows its names and does not let dale use them, such as one with the mode 444.
func (w *walker) enter(at string) error {
	_, err := os.Lstat(w.start + "/" + at + "/.")
	return err
}

// ignoreMissing is for a name that is not there or whose links lead to nothing, and for a folder that a task in parallel deletes during the walk. Any
// other error ends the search with the path of the place, because the list would miss files in silence.
func (w *walker) ignoreMissing(at string, err error) error {
	if isMissing(err) || IsLinkLoop(err) {
		return nil
	}
	e := refused(read, w.folder, err)
	e.Folder = at
	return e
}

func (w *walker) entry(at string, entry fs.DirEntry, segment int, last bool) error {
	piece := w.segments[segment]
	name := below(at, entry.Name())
	if !matchesName(piece, entry.Name()) {
		return nil
	}
	if piece != "**" {
		return w.take(name, segment, last)
	}
	if last {
		if err := w.keep(name); err != nil {
			return err
		}
	}
	// ** does not follow a link, because a link can point to a folder above.
	if !entry.IsDir() {
		return nil
	}
	return w.match(name, segment)
}

func (w *walker) keep(name string) error {
	if w.onlyFolders {
		info, err := os.Stat(w.start + "/" + name)
		if err != nil {
			return w.ignoreMissing(name, err)
		}
		if !info.IsDir() {
			return nil
		}
	}
	w.found[name] = true
	return nil
}

func (w *walker) take(name string, segment int, last bool) error {
	if last {
		return w.keep(name)
	}
	info, err := os.Stat(w.start + "/" + name)
	if err != nil {
		return w.ignoreMissing(name, err)
	}
	if !info.IsDir() {
		return nil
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
