package system

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/is-equal/dale/internal/diagnostic"
)

func errorID(err error) diagnostic.ID {
	if e, ok := errors.AsType[*Error](err); ok {
		return e.ID
	}
	return ""
}

// temporary gives a folder with its links resolved, because /tmp of macOS is a link.
func temporary(t testing.TB) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return filepath.ToSlash(dir)
}

// files creates the files, and a folder for a name that ends in /.
func files(t testing.TB, root string, names ...string) {
	t.Helper()
	for _, name := range names {
		path := root + "/" + name
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(name, "/") {
			continue
		}
		if err := os.WriteFile(path, []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// closeFolder makes a folder with the folder sub in it, and then takes the permission away.
func closeFolder(t testing.TB, path string, mode os.FileMode) {
	t.Helper()
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("this user can enter every folder")
	}
	files(t, path, "sub/")
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o755) })
}

func link(t testing.TB, target, path string) {
	t.Helper()
	if err := os.Symlink(filepath.FromSlash(target), path); err != nil {
		t.Skip("this user cannot create links:", err)
	}
}

// judged gives a path of the project that can be deleted.
func judged(t testing.TB, root, path string) Deletion {
	t.Helper()
	d, err := Folders{Root: root}.JudgeDelete(path, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func TestAPathStartsAtTheRootAndAnAbsoluteOneStays(t *testing.T) {
	root := temporary(t)
	for in, want := range map[string]string{
		"a/b":       root + "/a/b",
		"../x":      root + "/../x",
		root + "/z": root + "/z",
	} {
		if got := Resolve(root, in); got != want {
			t.Errorf("resolve %q = %q, want %q", in, got, want)
		}
	}
}

func TestOnlyWhatIsNotThereIsANo(t *testing.T) {
	root := temporary(t)
	files(t, root, "file", "folder/")
	link(t, root+"/gone", root+"/dangling")
	link(t, root+"/loop", root+"/loop")
	for path, want := range map[string]struct{ file, folder, fails bool }{
		root + "/file":        {file: true},
		root + "/folder":      {folder: true},
		root + "/missing":     {},
		root + "/missing/f":   {},
		root + "/file/below":  {},
		root + "/dangling":    {},
		root + "/loop":        {fails: true},
		root + "/nul\x00byte": {fails: true},
		"":                    {fails: true},
		Resolve(root, ""):     {fails: true},
	} {
		file, errFile := FileExists(path)
		folder, errFolder := FolderExists(path)
		if file != want.file || folder != want.folder || (errFile != nil) != want.fails || (errFolder != nil) != want.fails {
			t.Errorf("%q: file %v, %v; folder %v, %v", path, file, errFile, folder, errFolder)
		}
	}
}

// A caller that hears "no" for a closed folder says that something is missing, and it is there.
func TestNoActionSaysThatWhatIsInAClosedFolderIsMissing(t *testing.T) {
	root := temporary(t)
	files(t, root, "file", "folder/")
	closeFolder(t, root+"/closed", 0)
	inside := root + "/closed/sub"
	_, errRead := ReadText(inside)
	for name, err := range map[string]error{
		"read":          errRead,
		"write":         WriteText(inside+"/new", "", false),
		"create folder": CreateFolder(inside + "/new"),
		"copy file":     CopyFile(inside, root+"/new"),
		"copy folder":   CopyFolder(inside, root+"/new"),
		"copy to":       CopyFile(root+"/file", inside+"/new"),
	} {
		if errorID(err) != diagnostic.SystemRefused {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestReadDropsOneLineBreakAtTheEnd(t *testing.T) {
	root := temporary(t)
	for content, want := range map[string]string{
		"a\n": "a", "a\r\n": "a", "a\n\n": "a\n", "a\r\nb\r\n": "a\r\nb", "a\r": "a\r", "": "",
	} {
		if err := os.WriteFile(root+"/f", []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if got, err := ReadText(root + "/f"); err != nil || got != want {
			t.Errorf("read %q = %q, %v", content, got, err)
		}
	}
}

func TestReadTakesAFileUpToTheLimitAndNotOneByteMore(t *testing.T) {
	path := temporary(t) + "/f"
	for size, want := range map[int]diagnostic.ID{maxText: "", maxText + 1: diagnostic.TooBig} {
		if err := os.WriteFile(path, make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
		if got, err := ReadText(path); errorID(err) != want || (err == nil && len(got) != size) {
			t.Errorf("%d bytes = %d, %v", size, len(got), err)
		}
	}
}

// On Windows, os.DevNull is NUL, and a path of a dale file starts at the root.
func TestTheNullDeviceIsAnInputWithoutContent(t *testing.T) {
	file, err := OpenToRead(Resolve(temporary(t), os.DevNull))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if content, err := io.ReadAll(file); err != nil || len(content) != 0 {
		t.Errorf("%q, %v", content, err)
	}
}

func TestATextThatNeverEndsStopsAtTheLimit(t *testing.T) {
	afterTheLimit := iotest.ErrReader(errors.New("read more than the limit"))
	if _, err := textOf(io.MultiReader(bytes.NewReader(make([]byte, maxText+1)), afterTheLimit), ""); errorID(err) != diagnostic.TooBig {
		t.Error(err)
	}
}

func TestReadingWhatIsNotATextFileIsAnError(t *testing.T) {
	root := temporary(t)
	files(t, root, "folder/")
	if err := os.WriteFile(root+"/binary", []byte{0xff, 0xfe}, 0o644); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]diagnostic.ID{"binary": diagnostic.NotUTF8, "missing": diagnostic.FileMissing, "folder": diagnostic.IsFolder} {
		if _, err := ReadText(root + "/" + name); errorID(err) != want {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestWriteReplacesAndAppendAdds(t *testing.T) {
	file := temporary(t) + "/f"
	for _, step := range []error{WriteText(file, "long content", false), WriteText(file, "a", false), AppendText(file, "b", false)} {
		if step != nil {
			t.Fatal(step)
		}
	}
	if got, _ := ReadText(file); got != "ab" {
		t.Errorf("content = %q", got)
	}
}

func TestAFileWithASecretIsOnlyForTheUser(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the access list is tested in the Windows file")
	}
	root := temporary(t)
	files(t, root, "old")
	for _, step := range []error{WriteText(root+"/new", "s", true), AppendText(root+"/old", "s", true)} {
		if step != nil {
			t.Fatal(step)
		}
	}
	for _, name := range []string{"new", "old"} {
		info, err := os.Stat(root + "/" + name)
		if err != nil || info.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s: %v %v", name, info.Mode(), err)
		}
	}
	if err := CopyFile(root+"/new", root+"/copy"); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(root + "/copy"); info.Mode().Perm()&0o077 != 0 {
		t.Errorf("the copy is open: %v", info.Mode())
	}
}

// A folder or a file that is already as asked is fine, and the other kind is an error.
func TestCreateWriteAndDeleteKnowTheKindOfAPath(t *testing.T) {
	root := temporary(t)
	files(t, root, "f", "d/inside")
	for i, step := range []struct {
		err  error
		want diagnostic.ID
	}{
		{CreateFolder(root + "/a/b"), ""},
		{CreateFolder(root + "/a/b"), ""},
		{CreateFolder(root + "/f"), diagnostic.IsFile},
		{WriteText(root+"/no/f", "a", false), diagnostic.FolderMissing},
		{WriteText(root+"/d", "a", false), diagnostic.IsFolder},
		{DeleteFile(judged(t, root, "d")), diagnostic.IsFolder},
		{DeleteFolder(judged(t, root, "f")), diagnostic.IsFile},
		{DeleteFile(judged(t, root, "f")), ""},
		{DeleteFile(judged(t, root, "f")), ""},
		{DeleteFolder(judged(t, root, "d")), ""},
	} {
		if errorID(step.err) != step.want {
			t.Errorf("step %d: %v", i, step.err)
		}
	}
	if exists(root+"/f") || exists(root+"/d") {
		t.Error("something stayed")
	}
}

func TestDeletingALinkKeepsItsTarget(t *testing.T) {
	root := temporary(t)
	files(t, root, "d/inside", "f")
	link(t, root+"/d", root+"/to-folder")
	link(t, root+"/f", root+"/to-file")
	if err := errors.Join(DeleteFolder(judged(t, root, "to-folder")), DeleteFile(judged(t, root, "to-file"))); err != nil {
		t.Fatal(err)
	}
	if !exists(root+"/d/inside") || !exists(root+"/f") || exists(root+"/to-folder") || exists(root+"/to-file") {
		t.Error("only the link must go")
	}
}

func TestDeletingAFolderDoesNotFollowTheLinksInIt(t *testing.T) {
	root := temporary(t)
	files(t, root, "keep/file", "d/")
	link(t, root+"/keep", root+"/d/link")
	if err := DeleteFolder(judged(t, root, "d")); err != nil {
		t.Fatal(err)
	}
	if !exists(root + "/keep/file") {
		t.Error("the target of the link is gone")
	}
}

func TestCopyAndMoveNeverReplace(t *testing.T) {
	root := temporary(t)
	files(t, root, "a", "b", "d/x", "e/")
	for name, c := range map[string]struct {
		err  error
		want diagnostic.ID
	}{
		"copy file":          {CopyFile(root+"/a", root+"/b"), diagnostic.ExistsAlready},
		"move file":          {MoveFile(judged(t, root, "a"), root+"/b"), diagnostic.ExistsAlready},
		"copy folder":        {CopyFolder(root+"/d", root+"/e"), diagnostic.ExistsAlready},
		"move folder":        {MoveFolder(judged(t, root, "d"), root+"/e"), diagnostic.ExistsAlready},
		"no source":          {CopyFile(root+"/no", root+"/c"), diagnostic.FileMissing},
		"no folder source":   {CopyFolder(root+"/no", root+"/c"), diagnostic.FolderMissing},
		"file as folder":     {CopyFolder(root+"/a", root+"/c"), diagnostic.IsFile},
		"folder as file":     {CopyFile(root+"/d", root+"/c"), diagnostic.IsFolder},
		"no destination":     {CopyFile(root+"/a", root+"/no/c"), diagnostic.FolderMissing},
		"into itself":        {CopyFolder(root+"/d", root+"/d/again"), diagnostic.SystemRefused},
		"into itself by dot": {CopyFolder(root+"/d", root+"/e/../d/again"), diagnostic.SystemRefused},
	} {
		if errorID(c.err) != c.want {
			t.Errorf("%s: %v", name, c.err)
		}
	}
}

func TestCopyAFolderTakesHiddenFilesAndKeepsLinks(t *testing.T) {
	root := temporary(t)
	files(t, root, "d/.hidden", "d/sub/x")
	link(t, "sub/x", root+"/d/link")
	if err := CopyFolder(root+"/d", root+"/c"); err != nil {
		t.Fatal(err)
	}
	if !exists(root+"/c/.hidden") || !exists(root+"/c/sub/x") {
		t.Error("files are missing")
	}
	if target, err := os.Readlink(root + "/c/link"); err != nil || filepath.ToSlash(target) != "sub/x" {
		t.Errorf("link = %q, %v", target, err)
	}
}

func TestCopyOfALinkToAFolderHasTheContent(t *testing.T) {
	root := temporary(t)
	files(t, root, "d/x")
	link(t, root+"/d", root+"/current")
	if err := errors.Join(CopyFolder(root+"/current", root+"/copy/"), DeleteFolder(judged(t, root, "d"))); err != nil {
		t.Fatal(err)
	}
	if !exists(root + "/copy/x") {
		t.Error("the copy depends on the original")
	}
}

func TestAFolderIsNotCopiedIntoItselfByAnotherSpelling(t *testing.T) {
	root := temporary(t)
	files(t, root, "d/sub/x")
	if !exists(root + "/D") {
		t.Skip("this file system counts the case of a name")
	}
	if err := CopyFolder(root+"/d", root+"/D/sub/again"); err == nil || exists(root+"/d/sub/again") {
		t.Errorf("copied into itself: %v", err)
	}
}

func TestACopyThatFailsLeavesNothing(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("this user can read every file")
	}
	root := temporary(t)
	files(t, root, "d/a", "d/sub/closed")
	if err := os.Chmod(root+"/d/sub/closed", 0); err != nil {
		t.Fatal(err)
	}
	if err := CopyFolder(root+"/d", root+"/c"); err == nil || exists(root+"/c") {
		t.Errorf("half a copy stayed: %v", err)
	}
}

func TestMoveTakesTheSourceAway(t *testing.T) {
	root := temporary(t)
	files(t, root, "a", "d/x")
	if err := errors.Join(MoveFile(judged(t, root, "a"), root+"/b"), MoveFolder(judged(t, root, "d"), root+"/e")); err != nil {
		t.Fatal(err)
	}
	if exists(root+"/a") || exists(root+"/d") || !exists(root+"/b") || !exists(root+"/e/x") {
		t.Error("not moved")
	}
}

func TestATemporaryFolderIsNewEmptyAndOnlyForTheUser(t *testing.T) {
	base := temporary(t)
	first, err := TemporaryFolder(base)
	if err != nil {
		t.Fatal(err)
	}
	second, err := TemporaryFolder(base)
	if err != nil || first == second {
		t.Fatal(first, second, err)
	}
	entries, err := os.ReadDir(first)
	if err != nil || len(entries) != 0 {
		t.Error(entries, err)
	}
	if info, _ := os.Stat(first); runtime.GOOS != "windows" && info.Mode().Perm() != 0o700 {
		t.Error(info.Mode())
	}
}

var tree = []string{
	".env", "a.ts", "b.js", "Z.ts", ".git/config", "src/c.ts", "src/deep/d.ts", "src/.cache/e.ts",
	"packages/web/package.json", "packages/api/package.json", "empty/",
}

func TestGlob(t *testing.T) {
	root := temporary(t)
	files(t, root, tree...)
	for _, c := range []struct {
		folder, pattern string
		want            []string
	}{
		{".", "*.ts", []string{"Z.ts", "a.ts"}},
		{".", "**/*.ts", []string{"Z.ts", "a.ts", "src/c.ts", "src/deep/d.ts"}},
		{"src", "**", []string{"src/c.ts", "src/deep", "src/deep/d.ts"}},
		{"src", "**/**/d.ts", []string{"src/deep/d.ts"}},
		{"packages", "*", []string{"packages/api", "packages/web"}},
		{"packages", "*/package.json", []string{"packages/api/package.json", "packages/web/package.json"}},
		{".", ".env*", []string{".env"}},
		{".", "src/.cache/*", []string{"src/.cache/e.ts"}},
		{".", "a*s", []string{"a.ts"}},
		{"src", "*/", []string{"src/deep"}},
		{"src", "**/", []string{"src/deep"}},
		{"src", "c.ts/", []string{}},
		{".", "a.ts*ts", []string{}},
		{"empty", "*", []string{}},
		{".", "no/*", []string{}},
		{"src", "c.ts", []string{"src/c.ts"}},
		{"packages", "**/*.json", []string{"packages/api/package.json", "packages/web/package.json"}},
		{root + "/src", "*.ts", []string{root + "/src/c.ts"}},
	} {
		got, err := Glob(root, c.folder, c.pattern, goesOn)
		if err != nil || !slices.Equal(got, c.want) {
			t.Errorf("glob %q %q = %q, %v", c.folder, c.pattern, got, err)
		}
	}
}

// The system goes to the folder that the link names, and then up. A shorter path is of another file, and a task can delete it.
func TestAPathOfAGlobNeverLosesADotDot(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows itself takes the .. out before it looks at a link")
	}
	root := temporary(t)
	files(t, root, "releases/7/in", "releases/shared/right.log", "shared/wrong.log")
	link(t, "releases/7", root+"/current")
	for _, c := range []struct{ folder, pattern, want string }{
		{"current/../shared", "*.log", "current/../shared/right.log"},
		{"./current/..//shared/", "**", "current/../shared/right.log"},
		{".", "current/../shared/*.log", "current/../shared/right.log"},
		{"current", "../shared/*.log", "current/../shared/right.log"},
		{"current", "../*/right.log", "current/../shared/right.log"},
		{root + "/current/../shared", "*", root + "/current/../shared/right.log"},
		{"shared", "./*", "shared/wrong.log"},
		{"releases/../shared", "*", "releases/../shared/wrong.log"},
		{"current", ".", "current"},
	} {
		got, err := Glob(root, c.folder, c.pattern, goesOn)
		if err != nil || !slices.Equal(got, []string{c.want}) {
			t.Errorf("glob %q %q = %q, %v, want %q", c.folder, c.pattern, got, err, c.want)
		}
	}
	if got, err := Glob("/", "/", "tmp", goesOn); err != nil || !slices.Equal(got, []string{"/tmp"}) {
		t.Errorf("from the root of the disk: %q, %v", got, err)
	}
}

func TestGlobRefusesOtherSignsAndAMissingFolder(t *testing.T) {
	root := temporary(t)
	files(t, root, "f")
	for _, pattern := range []string{"?", "[ab]", "{a,b}"} {
		if _, err := Glob(root, ".", pattern, goesOn); errorID(err) != diagnostic.GlobSign {
			t.Errorf("%q: %v", pattern, err)
		}
	}
	if _, err := Glob(root, "no", "*", goesOn); errorID(err) != diagnostic.FolderMissing {
		t.Error(err)
	}
	if _, err := List(root, "f"); errorID(err) != diagnostic.IsFile {
		t.Error(err)
	}
}

func goesOn() error { return nil }

// The modes are of a folder that takes nothing, one that shows its names and one that lets in who knows a name.
func TestGlobNamesTheClosedFolderAndDoesNotTakeItForAnEmptyOne(t *testing.T) {
	for mode, patterns := range map[os.FileMode][]string{
		0:     {"closed/*", "closed/sub", "closed/sub/*", "closed/no", "*/no", "**", "**/no"},
		0o444: {"closed/*", "closed/sub", "closed/sub/*", "closed/no", "*/no", "**", "**/no"},
		0o111: {"closed/*", "**"},
	} {
		root := temporary(t)
		files(t, root, "a/")
		closeFolder(t, root+"/a/closed", mode)
		for _, pattern := range patterns {
			got, err := Glob(root, "a", pattern, goesOn)
			e, ok := errors.AsType[*Error](err)
			if !ok || e.ID != diagnostic.SystemRefused || e.Path != "a" || e.Folder != "closed" {
				t.Errorf("mode %o, glob %q = %q, %+v", mode, pattern, got, err)
			}
		}
	}
}

func TestGlobTakesOnlyWhatLeadsToNothingForNoFiles(t *testing.T) {
	root := temporary(t)
	files(t, root, "file")
	link(t, root+"/gone", root+"/dangling")
	link(t, root+"/loop", root+"/loop")
	for pattern, want := range map[string]diagnostic.ID{
		"no/*": "", "file/x": "", "dangling/x": "", "loop/x": "", "*/x": "", strings.Repeat("x", 300): diagnostic.SystemRefused,
	} {
		if got, err := Glob(root, ".", pattern, goesOn); errorID(err) != want || len(got) != 0 {
			t.Errorf("glob %q = %q, %v", pattern, got, err)
		}
	}
}

func TestGlobAsksInEachFolderWhetherItMustEnd(t *testing.T) {
	root := temporary(t)
	files(t, root, "1/2/3/4/5/x")
	end, asked := errors.New("the time is over"), 0
	got, err := Glob(root, ".", "*/*/*/*/*/x", func() error {
		if asked++; asked == 3 {
			return end
		}
		return nil
	})
	if err != end || asked != 3 {
		t.Errorf("glob = %q, %v after %d questions", got, err, asked)
	}
}

func TestTwoStarsDoNotFollowALink(t *testing.T) {
	root := temporary(t)
	files(t, root, "d/x")
	link(t, root, root+"/d/loop")
	got, err := Glob(root, ".", "**/x", goesOn)
	if err != nil || !slices.Equal(got, []string{"d/x"}) {
		t.Errorf("glob = %q, %v", got, err)
	}
}

func FuzzGlob(f *testing.F) {
	root := temporary(f)
	files(f, root, tree...)
	for _, seed := range []string{"**/*", "**/**/**", "*/*/*.ts", ".*", "//a", "*a*a*"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, pattern string) {
		// ".." walks the disk of the computer, and that is allowed for a task.
		if strings.Contains(pattern, "..") || len(pattern) > 100 {
			return
		}
		found, err := Glob(root, ".", pattern, goesOn)
		if err != nil {
			return
		}
		for _, name := range found {
			if strings.HasPrefix(name, "/") {
				t.Errorf("%q left the folder: %q", pattern, name)
			}
		}
	})
}

func TestErrorTextHasNoPath(t *testing.T) {
	_, err := ReadText(temporary(t) + "/s3cr3t")
	if err == nil || strings.Contains(err.Error(), "s3cr3t") {
		t.Error(err)
	}
	_, err = ReadText(temporary(t) + "/s3cr3t" + strings.Repeat("x", 300))
	var e *Error
	if !errors.As(err, &e) || e.Err == nil || strings.Contains(e.Err.Error(), "s3cr3t") {
		t.Errorf("%v", err)
	}
}
