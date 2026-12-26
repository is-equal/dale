package system

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Search is how the search for a tasks.dale ended.
type Search struct {
	Root string // the folder of the file, or empty if there is none
	Last string // the last folder that dale looked in
	// OtherOwner tells that the folder above Last belongs to another user, so dale did not look there.
	OtherOwner bool
}

// FindRoot looks for the closest tasks.dale, in dir and in the folders above it. It ends before a folder of another
// owner, because the file of another user would run with the permissions of the person. It compares each folder with
// the one above and not with the person, because root in a container and sudo work in the folders of others.
func FindRoot(dir string) (Search, error) { return findRoot(dir, ownerOf) }

func findRoot(dir string, ownerOf func(folder string) (string, error)) (Search, error) {
	for {
		found, err := hasTasks(dir)
		if err != nil {
			return Search{}, err
		}
		search := Search{Last: filepath.ToSlash(dir)}
		if found {
			search.Root = search.Last
			return search, nil
		}
		above := filepath.Dir(dir)
		if above == dir {
			return search, nil
		}
		search.OtherOwner, err = ownersDiffer(dir, above, ownerOf)
		if err != nil || search.OtherOwner {
			return search, err
		}
		dir = above
	}
}

// hasTasks is an error for a tasks.dale that is no file, because the next one above is of another project.
func hasTasks(dir string) (bool, error) {
	path := filepath.ToSlash(filepath.Join(dir, "tasks.dale"))
	_, err := os.Lstat(path)
	if isMissing(err) {
		return false, nil
	}
	if err != nil {
		return false, refused(read, path, err)
	}
	_, found, err := look(path)
	if err == nil && !found {
		return false, refused(read, path, errors.New("it is a link to a file that does not exist"))
	}
	if err != nil {
		return false, err
	}
	return true, regularFile(path)
}

func ownersDiffer(a, b string, ownerOf func(folder string) (string, error)) (bool, error) {
	var owners [2]string
	for i, folder := range []string{a, b} {
		owner, err := ownerOf(folder)
		if err != nil {
			return false, refused(read, filepath.ToSlash(folder), fmt.Errorf("dale needs the owner of this folder: %w", reason(err)))
		}
		owners[i] = owner
	}
	return owners[0] != owners[1], nil
}
