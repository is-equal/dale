package system

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/is-equal/dale/internal/diagnostic"
)

// DeleteFile removes a file, or a link without its target. A file that is missing is fine.
func DeleteFile(d Deletion) error { return d.remove(false) }

// DeleteFolder removes a folder with its content, or a link without its target.
func DeleteFolder(d Deletion) error { return d.remove(true) }

func (d Deletion) remove(folder bool) error {
	parent, name, err := d.openParent()
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return refused(deleted, d.Path, err)
	}
	defer parent.Close()
	info, err := parent.Lstat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return refused(deleted, d.Path, err)
	}
	link := isLink(info, name, parent.Readlink)
	if !link && info.IsDir() != folder {
		if folder {
			return failure(diagnostic.IsFile, d.Path)
		}
		return failure(diagnostic.IsFolder, d.Path)
	}
	erase := parent.Remove
	if folder && !link {
		erase = parent.RemoveAll
	}
	if err := erase(name); err != nil {
		return refused(deleted, d.Path, err)
	}
	return nil
}

// openParent opens the folder that has the path, and gives the last name too. JudgeDelete left no
// link in the path, so a link here is new: a person can take minutes to answer the question. The
// open folder stays the same one if the path changes again.
func (d Deletion) openParent() (*os.Root, string, error) {
	rest, err := filepath.Rel(d.base, filepath.FromSlash(d.Path))
	if err != nil {
		return nil, "", err
	}
	parent, err := os.OpenRoot(d.base)
	if err != nil {
		return nil, "", err
	}
	all := names(rest)
	last := len(all) - 1
	for _, name := range all[:last] {
		child, err := openChild(parent, name)
		parent.Close()
		if err != nil {
			return nil, "", err
		}
		parent = child
	}
	return parent, all[last], nil
}

// openChild opens first and compares after, so that a link that comes and goes does not pass.
func openChild(parent *os.Root, name string) (*os.Root, error) {
	child, err := parent.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	opened, openedErr := child.Stat(".")
	entry, entryErr := parent.Lstat(name)
	if openedErr != nil || entryErr != nil || !os.SameFile(opened, entry) {
		child.Close()
		return nil, errors.New("the path changed after the check")
	}
	return child, nil
}

// isLink is also true for a junction of Windows, which Go does not report as a symbolic link.
func isLink(info fs.FileInfo, path string, readlink func(string) (string, error)) bool {
	if info.Mode()&fs.ModeSymlink != 0 {
		return true
	}
	if info.Mode()&fs.ModeIrregular == 0 {
		return false
	}
	_, err := readlink(path)
	return err == nil
}
