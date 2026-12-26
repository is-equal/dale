package system

import (
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/is-equal/dale/internal/diagnostic"
)

// junction is a link that any user of Windows can create, and Go has no call for it.
func junction(t *testing.T, target, path string) {
	t.Helper()
	out, err := exec.Command("cmd", "/c", "mklink", "/J", filepath.FromSlash(path), filepath.FromSlash(target)).CombinedOutput()
	if err != nil {
		t.Fatal(string(out), err)
	}
}

func TestAJunctionIsALink(t *testing.T) {
	f, disk := computer(t)
	junction(t, disk+"/home/other", f.Root+"/out")
	if got, err := f.JudgeDelete("out/file", "", nil); err != nil || !got.Ask || got.Path != disk+"/home/other/file" {
		t.Errorf("through the junction: %+v, %v", got, err)
	}
	if got, err := f.JudgeDelete("out", "", nil); err != nil || got.Ask {
		t.Errorf("the junction itself: %+v, %v", got, err)
	}
	if found, err := Glob(f.Root, ".", "**/file", goesOn); err != nil || len(found) != 0 {
		t.Errorf("** went through the junction: %q, %v", found, err)
	}
	if err := DeleteFolder(judged(t, f.Root, "out")); err != nil {
		t.Fatal(err)
	}
	if exists(f.Root+"/out") || !exists(disk+"/home/other/file") {
		t.Error("only the junction must go")
	}
}

func TestDeletingAFolderKeepsWhatItsJunctionsPointTo(t *testing.T) {
	root := temporary(t)
	files(t, root, "keep/file", "d/")
	junction(t, root+"/keep", root+"/d/out")
	if err := DeleteFolder(judged(t, root, "d")); err != nil {
		t.Fatal(err)
	}
	if !exists(root+"/keep/file") || exists(root+"/d") {
		t.Error("the target of the junction is gone")
	}
}

// Windows opens "dist/ " and "dist/..." as dist.
func TestDotsAndSpacesAtTheEndOfANameDoNotLeaveTheFixedPart(t *testing.T) {
	f, disk := computer(t)
	for _, value := range []string{" ", "...", ". ", ".. ", " /.. "} {
		if got, err := f.JudgeDelete("backups/"+value, "backups/", nil); errorID(err) != diagnostic.OutsideFixed {
			t.Errorf("%q = %+v, %v", value, got, err)
		}
	}
	junction(t, disk+"/home/other", f.Root+"/out")
	for _, name := range []string{"out./file", "out::$INDEX_ALLOCATION/file", "out:$I30:$INDEX_ALLOCATION/file"} {
		if got, err := f.JudgeDelete(name, "", nil); err == nil && !got.Ask && exists(got.Path) {
			t.Errorf("%q asks nothing: %+v", name, got)
		}
	}
}

func onlyTheUser(t *testing.T, path string) bool {
	t.Helper()
	security, err := windows.GetNamedSecurityInfo(filepath.FromSlash(path), windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	list, _, err := security.DACL()
	if err != nil {
		t.Fatal(err)
	}
	control, _, err := security.Control()
	if err != nil {
		t.Fatal(err)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	for i := range uint32(list.AceCount) {
		var entry *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(list, i, &entry); err != nil {
			t.Fatal(err)
		}
		if !(*windows.SID)(unsafe.Pointer(&entry.SidStart)).Equals(user.User.Sid) {
			return false
		}
	}
	return list.AceCount > 0 && control&windows.SE_DACL_PROTECTED != 0
}

func TestAFileWithASecretHasOnlyTheUserInItsAccessList(t *testing.T) {
	root := temporary(t)
	files(t, root, "old")
	for _, err := range []error{WriteText(root+"/new", "s", true), WriteText(root+"/old", "s", true)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := CopyFile(root+"/new", root+"/copy"); err != nil {
		t.Fatal(err)
	}
	work, err := TemporaryFolder(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := CopyFolder(work, root+"/work-copy"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{root + "/work-copy", root + "/new", root + "/old", root + "/copy", work} {
		if !onlyTheUser(t, path) {
			t.Errorf("%s is open to others", path)
		}
	}
	if got, err := ReadText(root + "/copy"); err != nil || got != "s" {
		t.Error(got, err)
	}
}

func TestLongAndStrangePaths(t *testing.T) {
	f, _ := computer(t)
	long := strings.Repeat("folder-with-a-long-name/", 14)
	files(t, f.Root, long+"x", "a b/ç & % ^ ! ' ;.txt")
	if err := WriteText(f.Root+"/"+long+"y", "y", true); err != nil {
		t.Fatal(err)
	}
	if found, err := Glob(f.Root, ".", "**/x", goesOn); err != nil || !slices.Equal(found, []string{long + "x"}) {
		t.Error(found, err)
	}
	if err := CopyFolder(f.Root+"/folder-with-a-long-name", f.Root+"/copy"); err != nil {
		t.Fatal(err)
	}
	if got, err := f.JudgeDelete(long+"x", "", nil); err != nil || got.Ask {
		t.Error(got, err)
	}
	if err := DeleteFolder(judged(t, f.Root, "copy")); err != nil {
		t.Fatal(err)
	}
	if found, err := Glob(f.Root, "a b", "*.txt", goesOn); err != nil || len(found) != 1 {
		t.Error(found, err)
	}
}

// Windows drops the dots and the spaces at the end of a name, and has short names. None of them
// may get past the rule.
func TestAnotherNameOfAProtectedFolderIsKept(t *testing.T) {
	f, disk := computer(t)
	for _, path := range []string{
		disk + "/home.", disk + "/home ", disk + "/HOME/", disk + "/home/project/..", disk + "/home/project.",
		disk + "/home::$INDEX_ALLOCATION", `\\?\` + filepath.FromSlash(disk+"/home"),
	} {
		if got, err := f.JudgeDelete(path, "", nil); errorID(err) != diagnostic.NeverDelete && exists(got.Path) {
			t.Errorf("%q = %+v, %v", path, got, err)
		}
	}
}
