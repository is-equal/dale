package system

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/is-equal/dale/internal/diagnostic"
)

// computer is a small disk: a home with a project, and folders outside the project.
func computer(t *testing.T) (Folders, string) {
	t.Helper()
	disk := temporary(t)
	files(t, disk, "home/project/dist/app", "home/project/backups/may/dump", "home/project/keys/id",
		"home/other/file", "tmp/work/x", "cache/")
	return Folders{Root: disk + "/home/project", Home: disk + "/home", Temp: disk + "/tmp", Cache: disk + "/cache"}, disk
}

func TestWhatCanBeDeleted(t *testing.T) {
	f, disk := computer(t)
	for _, c := range []struct {
		path, fixed string
		id          diagnostic.ID
		folder      string
		ask         bool
	}{
		{path: "dist"},
		{path: "not-there"},
		{path: "backups/may", fixed: "backups/"},
		{path: "dist/app-1", fixed: "dist/app-"},
		{path: "build-1", fixed: "build-"},
		{path: disk + "/home/other", ask: true},
		{path: "../other/file", ask: true},
		{path: "dist/../../other", ask: true},
		{path: disk + "/tmp/work", ask: true},
		{path: disk + "/home/other", fixed: disk + "/home/", ask: true},

		{path: "", id: diagnostic.EmptyPath},
		{path: "/", id: diagnostic.NeverDelete, folder: "disk"},
		{path: "../../../../../../../../../../..", id: diagnostic.NeverDelete, folder: "disk"},
		{path: disk + "/home", id: diagnostic.NeverDelete, folder: "home"},
		{path: disk + "/home/", id: diagnostic.NeverDelete, folder: "home"},
		{path: "..", id: diagnostic.NeverDelete, folder: "home"},
		{path: disk, id: diagnostic.NeverDelete, folder: "home"},
		{path: disk + "/tmp", id: diagnostic.NeverDelete, folder: "temporary"},
		{path: disk + "/cache/.", id: diagnostic.NeverDelete, folder: "cache"},
		{path: ".", id: diagnostic.NeverDelete, folder: "project"},
		{path: "dist/..", id: diagnostic.NeverDelete, folder: "project"},

		{path: "backups/../keys", fixed: "backups/", id: diagnostic.OutsideFixed, folder: "backups/"},
		{path: "backups/", fixed: "backups/", id: diagnostic.OutsideFixed, folder: "backups/"},
		{path: "backups/.", fixed: "backups/", id: diagnostic.OutsideFixed, folder: "backups/"},
		{path: "backups/may/../../keys", fixed: "backups/", id: diagnostic.OutsideFixed, folder: "backups/"},
		{path: "dist/other", fixed: "dist/app-", id: diagnostic.OutsideFixed, folder: "dist/"},
		{path: "keys", fixed: "build-", id: diagnostic.OutsideFixed, folder: ""},
	} {
		got, err := f.JudgeDelete(c.path, c.fixed, nil)
		if e, ok := errors.AsType[*Error](err); ok {
			if e.ID != c.id || e.Folder != c.folder {
				t.Errorf("%q fixed %q: %s %q", c.path, c.fixed, e.ID, e.Folder)
			}
			continue
		}
		if c.id != "" || got.Ask != c.ask {
			t.Errorf("%q fixed %q = %+v, want %q ask %v", c.path, c.fixed, got, c.id, c.ask)
		}
	}
}

// A value that is absolute is joined to the fixed part, so it cannot leave it.
func TestAnAbsoluteValueStaysInsideTheFixedPart(t *testing.T) {
	f, disk := computer(t)
	got, err := f.JudgeDelete("backups/"+disk+"/home/other", "backups/", nil)
	if err != nil || got.Ask || !strings.HasPrefix(got.Path, f.Root+"/backups/") {
		t.Errorf("%+v, %v", got, err)
	}
}

func TestATemporaryFolderOfTheCallAsksNothing(t *testing.T) {
	f, disk := computer(t)
	for _, path := range []string{disk + "/tmp/work", disk + "/tmp/work/x"} {
		if got, err := f.JudgeDelete(path, "", []string{disk + "/tmp/work"}); err != nil || got.Ask {
			t.Errorf("%q = %+v, %v", path, got, err)
		}
	}
}

func TestDeleteFollowsTheLinksOfThePathButNotTheLastOne(t *testing.T) {
	f, disk := computer(t)
	link(t, disk+"/home/other", f.Root+"/out")
	link(t, disk+"/home", f.Root+"/to-home")
	link(t, "../keys", f.Root+"/backups/sly")
	link(t, f.Root+"/dist", disk+"/home/back")
	for _, c := range []struct {
		path, fixed string
		id          diagnostic.ID
		path2       string
		ask         bool
	}{
		{path: "out", path2: f.Root + "/out"},
		{path: "to-home", path2: f.Root + "/to-home"},
		{path: "out/file", path2: disk + "/home/other/file", ask: true},
		{path: "out/../project/dist", path2: f.Root + "/dist"},
		{path: "out/..", id: diagnostic.NeverDelete},
		{path: "to-home/project", id: diagnostic.NeverDelete},
		{path: disk + "/home/back/app", path2: f.Root + "/dist/app"},
		{path: "backups/sly/id", fixed: "backups/", id: diagnostic.OutsideFixed},
		{path: "backups/sly", fixed: "backups/", path2: f.Root + "/backups/sly"},
	} {
		got, err := f.JudgeDelete(c.path, c.fixed, nil)
		if errorID(err) != c.id || got.Path != c.path2 || got.Ask != c.ask {
			t.Errorf("%q = %+v, %v", c.path, got, err)
		}
	}
}

func TestAProtectedFolderThatIsALinkIsKept(t *testing.T) {
	f, disk := computer(t)
	link(t, disk+"/home", disk+"/ana")
	f.Home = disk + "/ana"
	for _, path := range []string{disk + "/ana", disk + "/home"} {
		if _, err := f.JudgeDelete(path, "", nil); errorID(err) != diagnostic.NeverDelete {
			t.Errorf("%q: %v", path, err)
		}
	}
}

func TestALinkThatLeadsToAProtectedFolderIsKept(t *testing.T) {
	f, disk := computer(t)
	link(t, disk+"/home", disk+"/users")
	f.Root = disk + "/users/project"
	if _, err := f.JudgeDelete(disk+"/users", "", nil); errorID(err) != diagnostic.NeverDelete {
		t.Error(err)
	}
}

// The person can take minutes to answer, and the path can change in that time.
func TestAPathThatBecameALinkAfterTheQuestionIsNotDeleted(t *testing.T) {
	f, disk := computer(t)
	files(t, disk, "elsewhere/may/file", "home/other/may/file")
	for _, path := range []string{"backups/may", disk + "/home/other/may"} {
		approved := judged(t, f.Root, path)
		above := filepath.Dir(approved.Path)
		if err := os.Rename(above, above+"-old"); err != nil {
			t.Fatal(err)
		}
		link(t, disk+"/elsewhere", above)
		if DeleteFolder(approved) == nil || MoveFolder(approved, f.Root+"/moved") == nil || !exists(disk+"/elsewhere/may/file") {
			t.Errorf("%q went through the new link", path)
		}
	}
}

func TestAPathThatChangesDuringTheDeletionNeverLeadsToAnotherFolder(t *testing.T) {
	f, _ := computer(t)
	files(t, f.Root, "keys/may/file")
	link(t, "keys", f.Root+"/link")
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			select {
			case <-stop:
				return
			default:
			}
			_ = os.Rename(f.Root+"/backups", f.Root+"/real")
			_ = os.Rename(f.Root+"/link", f.Root+"/backups")
			_ = os.Rename(f.Root+"/backups", f.Root+"/link")
			_ = os.Rename(f.Root+"/real", f.Root+"/backups")
		}
	}()
	defer func() { close(stop); <-stopped }()
	for range 500 {
		// A judgment that already saw the link gives the path of keys.
		if d := judged(t, f.Root, "backups/may"); d.Path == f.Root+"/backups/may" {
			_ = DeleteFolder(d)
		}
		if !exists(f.Root + "/keys/may/file") {
			t.Fatal("it deleted through the link")
		}
	}
}

func TestAnotherSpellingOfAProtectedFolderIsKept(t *testing.T) {
	f, disk := computer(t)
	other := disk + "/HOME"
	if !exists(other) {
		t.Skip("this file system counts the case of a name")
	}
	if _, err := f.JudgeDelete(other, "", nil); errorID(err) != diagnostic.NeverDelete {
		t.Errorf("%q: %v", other, err)
	}
}

func TestALoopOfLinksEnds(t *testing.T) {
	f, _ := computer(t)
	link(t, "b", f.Root+"/a")
	link(t, "a", f.Root+"/b")
	if _, err := f.JudgeDelete("a/x", "", nil); err != nil {
		t.Error(err)
	}
}

func TestABackslashInAValueSeparatesFoldersOnWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("a \\ is part of a name on this system")
	}
	f, _ := computer(t)
	if _, err := f.JudgeDelete(`backups/..\keys`, "backups/", nil); errorID(err) != diagnostic.OutsideFixed {
		t.Error(err)
	}
	if _, err := f.JudgeDelete(filepath.VolumeName(filepath.FromSlash(f.Root))+`\`, "", nil); errorID(err) != diagnostic.NeverDelete {
		t.Error(err)
	}
}
