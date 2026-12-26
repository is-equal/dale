package system

import (
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
)

// Search is how the search for a tasks.dale ended.
type Search struct {
	Root string // the folder of the file, or empty if there is none
	Last string // the last folder that dale looked in
	// OtherOwner tells that the folder above Last belongs to another user, so dale did not look there.
	OtherOwner bool
}

// OtherOwnerError is the reason to refuse a tasks.dale of a folder above. It has the names of the two users.
type OtherOwnerError struct{ File, Folder string }

func (e *OtherOwnerError) Error() string {
	return "it belongs to " + e.File + ", and its folder to " + e.Folder
}

// ownerFunc gives the owner of what is at a path, or the one of the link itself.
type ownerFunc func(path string, ofLink bool) (string, error)

// FindRoot looks for the closest tasks.dale, in dir and in the folders above it. It ends before a folder of another
// owner, because the file of another user would run with the permissions of the person. It compares each folder with
// the one above, and a file that it finds above with its folder. It never compares with the person, because root in a
// container and sudo work in the folders of others.
func FindRoot(dir string) (Search, error) { return findRoot(dir, ownerOf) }

func findRoot(dir string, ownerOf ownerFunc) (Search, error) {
	for start := dir; ; {
		found, err := hasTasks(dir)
		if err != nil {
			return Search{}, err
		}
		search := Search{Last: filepath.ToSlash(dir)}
		if found && dir != start {
			err = checkOwner(dir, ownerOf)
		}
		if err != nil {
			return Search{}, err
		}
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

func ownersDiffer(a, b string, ownerOf ownerFunc) (bool, error) {
	first, err := ownerOf.ask(a, false)
	if err != nil {
		return false, err
	}
	second, err := ownerOf.ask(b, false)
	return first != second, err
}

// checkOwner refuses a tasks.dale of another owner than its folder, because every user can put one in a folder such as
// /tmp. For a link it looks at the link and at the file, because the owner of each one chooses what runs.
func checkOwner(dir string, ownerOf ownerFunc) error {
	folder, err := ownerOf.ask(dir, false)
	if err != nil {
		return err
	}
	path := filepath.Join(dir, "tasks.dale")
	for _, ofLink := range []bool{true, false} {
		file, err := ownerOf.ask(path, ofLink)
		if err != nil {
			return err
		}
		if file != folder {
			return refused(read, filepath.ToSlash(path), &OtherOwnerError{File: userName(file), Folder: userName(folder)})
		}
	}
	return nil
}

func (o ownerFunc) ask(path string, ofLink bool) (string, error) {
	owner, err := o(path, ofLink)
	if err != nil {
		return "", refused(read, filepath.ToSlash(path), fmt.Errorf("dale needs its owner: %w", reason(err)))
	}
	return owner, nil
}

// userName gives the id if the system has no name for it, as for a user of the host in a container.
func userName(id string) string {
	found, err := user.LookupId(id)
	if err != nil {
		return "the user " + id
	}
	return found.Username
}
