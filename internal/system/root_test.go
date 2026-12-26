package system

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/is-equal/dale/internal/diagnostic"
)

// oneOwner is another one than the person who runs the test, as in a folder that a container mounts.
func oneOwner(string, bool) (string, error) { return "somebody", nil }

func TestTheRootIsTheNearestFolderWithTasks(t *testing.T) {
	root := temporary(t)
	files(t, root, "tasks.dale", "web/tasks.dale", "web/src/", "api/src/")
	for from, want := range map[string]string{"/web/src": root + "/web", "/web": root + "/web", "/api/src": root, "": root} {
		if got, err := findRoot(filepath.FromSlash(root+from), oneOwner); err != nil || got.Root != want {
			t.Errorf("from %q: %+v, %v", from, got, err)
		}
	}
}

func TestTheSearchOfTheRootEndsBeforeAFolderOfAnotherOwner(t *testing.T) {
	root := temporary(t)
	files(t, root, "tasks.dale", "mine/sub/deep/")
	owners := func(folder string, _ bool) (string, error) {
		if filepath.ToSlash(folder) == root {
			return "another", nil
		}
		return "somebody", nil
	}
	got, err := findRoot(filepath.FromSlash(root+"/mine/sub/deep"), owners)
	if err != nil || got != (Search{Last: root + "/mine", OtherOwner: true}) {
		t.Errorf("%+v, %v", got, err)
	}
}

// In a folder such as /tmp every user can put a file, and the folders below can have the same owner as it.
func TestAFileOfAFolderAboveIsRefusedIfItsOwnerIsNotTheOneOfItsFolder(t *testing.T) {
	root := temporary(t)
	files(t, root, "tasks.dale", "sub/")
	for name, c := range map[string]struct {
		link, file, from string
		isRefused        bool
	}{
		"all of one user":              {"root", "root", "/sub", false},
		"a file of another user":       {"eve", "eve", "/sub", true},
		"a link of another user":       {"eve", "root", "/sub", true},
		"a link to another user":       {"root", "eve", "/sub", true},
		"the folder where a person is": {"eve", "eve", "", false},
	} {
		owners := func(path string, ofLink bool) (string, error) {
			if filepath.ToSlash(path) != root+"/tasks.dale" {
				return "root", nil
			}
			if ofLink {
				return c.link, nil
			}
			return c.file, nil
		}
		got, err := findRoot(filepath.FromSlash(root+c.from), owners)
		if _, isRefused := errors.AsType[*OtherOwnerError](err); isRefused != c.isRefused || (got.Root == root) == c.isRefused {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}

func TestTheOwnerOfALinkIsNotTheOneOfItsFile(t *testing.T) {
	if os.Getenv("SystemRoot") != "" || os.Geteuid() == 0 {
		t.Skip("the test needs a file of another user, and has none")
	}
	path := temporary(t) + "/link"
	link(t, "/etc/hosts", path)
	mine, err := ownerOf(path, true)
	theirs, errs := ownerOf(path, false)
	if err != nil || errs != nil || mine == theirs {
		t.Errorf("the link belongs to %q, %v, and the file to %q, %v", mine, err, theirs, errs)
	}
}

func TestAnOwnerThatCannotBeReadIsAnErrorWithItsFolder(t *testing.T) {
	root := temporary(t)
	files(t, root, "tasks.dale", "sub/")
	_, err := findRoot(filepath.FromSlash(root+"/sub"), func(folder string, _ bool) (string, error) {
		if filepath.ToSlash(folder) == root {
			return "", &fs.PathError{Path: folder, Err: fs.ErrPermission}
		}
		return "somebody", nil
	})
	if e, ok := errors.AsType[*Error](err); !ok || e.Path != root || !errors.Is(err, fs.ErrPermission) {
		t.Errorf("%+v", err)
	}
}

func TestTheClosestTasksDaleDecidesAlsoIfItIsNoFile(t *testing.T) {
	for want, spoil := range map[diagnostic.ID]func(path string) error{
		diagnostic.IsFolder:      func(path string) error { return os.Mkdir(path, 0o755) },
		diagnostic.SystemRefused: func(path string) error { link(t, "gone", path); return nil },
	} {
		root := temporary(t)
		files(t, root, "tasks.dale", "web/src/")
		if err := spoil(root + "/web/tasks.dale"); err != nil {
			t.Fatal(err)
		}
		got, err := findRoot(filepath.FromSlash(root+"/web/src"), oneOwner)
		if e, ok := errors.AsType[*Error](err); !ok || e.ID != want || e.Path != root+"/web/tasks.dale" {
			t.Errorf("%s: %+v, %+v", want, got, err)
		}
	}
}

func TestAFolderThatDaleCannotEnterEndsTheSearchWithAnError(t *testing.T) {
	root := temporary(t)
	files(t, root, "tasks.dale")
	closeFolder(t, root+"/closed", 0)
	if got, err := findRoot(root+"/closed", oneOwner); errorID(err) != diagnostic.SystemRefused {
		t.Errorf("%+v, %v", got, err)
	}
}

func TestTheOwnerOfAFolderIsTheOneOfTheSystem(t *testing.T) {
	root := temporary(t)
	files(t, root, "sub/")
	other := filepath.VolumeName(root) + string(filepath.Separator)
	if windows := os.Getenv("SystemRoot"); windows != "" {
		other = windows
	} else if os.Geteuid() == 0 {
		t.Skip("root owns all these folders")
	}
	mine, err := ownersDiffer(root, root+"/sub", ownerOf)
	if err != nil || mine {
		t.Errorf("two folders of one user: %v, %v", mine, err)
	}
	theirs, err := ownersDiffer(root, other, ownerOf)
	if err != nil || !theirs {
		t.Errorf("a folder of the system: %v, %v", theirs, err)
	}
}
