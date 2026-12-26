package system

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
)

// CopyFile copies to a path that does not exist, in a folder that exists.
func CopyFile(from, to string) error {
	if err := canPlaceFile(from, to); err != nil {
		return err
	}
	return copyFile(from, to)
}

// CopyFolder takes the hidden files too, and a link in the folder stays a link.
func CopyFolder(from, to string) error {
	if err := canPlaceFolder(from, to); err != nil {
		return err
	}
	return copyTree(resolveLinks(from, true), to)
}

func MoveFile(from Deletion, to string) error {
	if err := canPlaceFile(from.Path, to); err != nil {
		return err
	}
	return from.move(to, copyFile, DeleteFile)
}

func MoveFolder(from Deletion, to string) error {
	if err := canPlaceFolder(from.Path, to); err != nil {
		return err
	}
	return from.move(to, copyTree, DeleteFolder)
}

func (d Deletion) move(to string, copy func(string, string) error, erase func(Deletion) error) error {
	parent, _, err := d.openParent()
	if err != nil {
		return refused(deleted, d.Path, err)
	}
	parent.Close()
	err = os.Rename(d.Path, to)
	if err == nil {
		return nil
	}
	if !otherDisk(err) {
		return refused(written, to, err)
	}
	if err := copy(d.Path, to); err != nil {
		return err
	}
	return erase(d)
}

func canPlaceFile(from, to string) error {
	if err := regularFile(from); err != nil {
		return err
	}
	return canPlace(to)
}

func canPlaceFolder(from, to string) error {
	if err := existingFolder(from); err != nil {
		return err
	}
	if err := canPlace(strings.TrimRight(to, "/")); err != nil {
		return err
	}
	if holds(resolveLinks(from, true), resolveLinks(to, true)) {
		return refused(written, to, errors.New("the destination is inside the folder"))
	}
	return nil
}

func existingFolder(path string) error {
	mode, found, err := look(path)
	if err != nil {
		return err
	}
	if !found {
		return failure(diagnostic.FolderMissing, path)
	}
	if !mode.IsDir() {
		return failure(diagnostic.IsFile, path)
	}
	return nil
}

func canPlace(to string) error {
	_, err := os.Lstat(to)
	if err == nil {
		return failure(diagnostic.ExistsAlready, to)
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return refused(written, to, err)
	}
	return folderAbove(to)
}

func copyFile(from, to string) error {
	source, err := os.Open(from)
	if err != nil {
		return refused(read, from, err)
	}
	defer source.Close()
	info, err := source.Stat()
	if err != nil {
		return refused(read, from, err)
	}
	target, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return refused(written, to, err)
	}
	// The copy closes to others before the content goes in.
	err = keepPrivate(from, to)
	if err == nil {
		_, err = io.Copy(target, source)
	}
	if closing := target.Close(); err == nil {
		err = closing
	}
	if err != nil {
		_ = os.Remove(to) // the failure of the copy is the one to say
		return refused(written, to, err)
	}
	return nil
}

func copyTree(from, to string) error {
	info, err := os.Lstat(from)
	if err != nil {
		return refused(read, from, err)
	}
	if isLink(info, from, os.Readlink) {
		return copyLink(from, to)
	}
	if info.Mode().IsRegular() {
		return copyFile(from, to)
	}
	if !info.IsDir() {
		return refused(read, from, errors.New("not a file, a folder or a link"))
	}
	if err := os.Mkdir(to, 0o700); err != nil {
		return refused(written, to, err)
	}
	if err := copyContent(from, to, info.Mode().Perm()); err != nil {
		_ = os.RemoveAll(to)
		return err
	}
	return nil
}

func copyContent(from, to string, mode fs.FileMode) error {
	if err := keepPrivate(from, to); err != nil {
		return refused(written, to, err)
	}
	entries, err := os.ReadDir(from)
	if err != nil {
		return refused(read, from, err)
	}
	for _, entry := range entries {
		if err := copyTree(filepath.Join(from, entry.Name()), filepath.Join(to, entry.Name())); err != nil {
			return err
		}
	}
	// The mode goes last, because a folder that cannot be written takes no content.
	if err := os.Chmod(to, mode); err != nil {
		return refused(written, to, err)
	}
	return nil
}

func copyLink(from, to string) error {
	target, err := os.Readlink(from)
	if err != nil {
		return refused(read, from, err)
	}
	if err := os.Symlink(target, to); err != nil {
		return refused(written, to, err)
	}
	return nil
}
