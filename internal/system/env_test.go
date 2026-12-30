package system

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/is-equal/dale/internal/diagnostic"
)

func pathOf(e Env) string {
	value, _ := e.Lookup("PATH")
	return value
}

func TestNamesCountTheCaseExceptOnWindows(t *testing.T) {
	lines := []string{"Path=a", "X=1=2", "=C:=C:\\x", "broken"}
	unix, windows := NewEnv("linux", lines), NewEnv("windows", lines)
	if _, ok := unix.Lookup("PATH"); ok {
		t.Error("PATH and Path are two names on Linux")
	}
	windows.Set("PATH", "b")
	if !slices.Equal(windows.Environ(), []string{`=C:=C:\x`, "Path=b", "X=1=2"}) {
		t.Errorf("environ = %q", windows.Environ())
	}
}

func TestAChangeNeverReachesAnotherClone(t *testing.T) {
	first := NewEnv("linux", []string{"A=1", "B=1"})
	second := first.Clone()
	third := second.Clone()
	first.Set("A", "first")
	second.Unset("B")
	third.Set("C", "third")
	for name, c := range map[string]struct {
		env  Env
		want []string
	}{
		"first": {first, []string{"A=first", "B=1"}}, "second": {second, []string{"A=1"}}, "third": {third, []string{"A=1", "B=1", "C=third"}},
	} {
		if got := c.env.Environ(); !slices.Equal(got, c.want) {
			t.Errorf("%s = %q, want %q", name, got, c.want)
		}
	}
}

func TestAnEnvironmentNeverPrintsItsValues(t *testing.T) {
	e := NewEnv("linux", []string{"TOKEN=s3cr3t"})
	type holder struct{ e Env }
	for _, form := range []string{"%v", "%+v", "%#v", "%s", "%q", "%d"} {
		for _, v := range []any{e, &e, holder{e}, []Env{e}} {
			if got := fmt.Sprintf(form, v); strings.Contains(got, "s3cr3t") {
				t.Errorf("%s: %s", form, got)
			}
		}
	}
}

func TestPathPrependAppendRemoveAndContains(t *testing.T) {
	e := NewEnv("linux", nil)
	if err := errors.Join(e.PathRemove("/x"), e.PathPrepend("/b"), e.PathAppend("/c"), e.PathPrepend("/a"), e.PathAppend("/b/")); err != nil {
		t.Fatal(err)
	}
	if pathOf(e) != "/a:/b:/c:/b/" {
		t.Errorf("PATH = %q", pathOf(e))
	}
	if err := errors.Join(e.PathRemove("/b"), e.PathRemove("/nothing")); err != nil {
		t.Fatal(err)
	}
	if pathOf(e) != "/a:/c" {
		t.Errorf("PATH = %q", pathOf(e))
	}
	for folder, want := range map[string]bool{"/a": true, "/c/": true, "/": false, "/A": false} {
		if got, err := e.PathContains(folder); err != nil || got != want {
			t.Errorf("contains %q = %v, %v", folder, got, err)
		}
	}
}

func TestPathOfWindows(t *testing.T) {
	e := NewEnv("windows", []string{`Path=C:\Windows;C:\Tools\`})
	if err := e.PathPrepend("C:/Users/ana/bin"); err != nil {
		t.Fatal(err)
	}
	if pathOf(e) != `C:\Users\ana\bin;C:\Windows;C:\Tools\` {
		t.Errorf("PATH = %q", pathOf(e))
	}
	if found, err := e.PathContains("c:/tools"); err != nil || !found {
		t.Error("the case and the slash do not count")
	}
}

func TestAnEmptyFolderOrTwoFoldersDoNotGoIntoPath(t *testing.T) {
	e := NewEnv("linux", []string{"PATH=/a"})
	if err := e.PathPrepend(""); errorID(err) != diagnostic.PathValueEmpty {
		t.Error(err)
	}
	if err := e.PathAppend("/b:/c"); errorID(err) != diagnostic.PathSeparator {
		t.Error(err)
	}
	if pathOf(e) != "/a" {
		t.Error(pathOf(e))
	}
}

func TestAProgramIsFoundInPathAndNeverInTheCurrentFolder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a file of Unix needs the x bit")
	}
	root := temporary(t)
	files(t, root, "bin/tool", "bin/data", "second/tool", "tool", "web/run.sh", "bin/folder/")
	for _, name := range []string{"bin/tool", "second/tool", "tool", "web/run.sh"} {
		if err := os.Chmod(root+"/"+name, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(root)
	e := NewEnv(runtime.GOOS, []string{"PATH=::.:bin:" + root + "/bin:" + root + "/second"})
	for _, c := range []struct{ dir, name, want string }{
		{root, "tool", root + "/bin/tool"},
		{root, "data", ""},
		{root, "folder", ""},
		{root, "run.sh", ""},
		{root, "", ""},
		{root + "/web", "./run.sh", root + "/web/./run.sh"},
		{root, root + "/tool", root + "/tool"},
		{root, "web/no", ""},
	} {
		got, ok := e.LookPath(c.dir, c.name)
		if got != c.want && (ok || c.want != "") {
			t.Errorf("%q in %q = %q, %v", c.name, c.dir, got, ok)
		}
	}
	onlyRelative := NewEnv(runtime.GOOS, []string{"PATH=.:"})
	if got, ok := onlyRelative.LookPath(root, "tool"); ok {
		t.Errorf("found %q in the current folder", got)
	}
}

func TestWindowsTriesTheExtensionsOfPATHEXT(t *testing.T) {
	root := temporary(t)
	files(t, root, "bin/npm", "bin/npm.cmd", "bin/node.exe", "bin/script.ps1", "bin/two.cmd", "bin/two.exe", "app/my-app.exe", "bin/python3.12.exe")
	e := NewEnv("windows", []string{"Path=" + root + "/bin", "PathExt=.COM;.EXE;.BAT;.CMD"})
	for name, want := range map[string]string{
		"npm":        root + "/bin/npm.cmd",
		"node":       root + "/bin/node.exe",
		"node.exe":   root + "/bin/node.exe",
		"two":        root + "/bin/two.exe",
		"python3.12": root + "/bin/python3.12.exe",
		"script":     "",
		"script.ps1": "",
		"app/my-app": root + "/app/my-app.exe",
		`app\my-app`: root + "/app/my-app.exe",
	} {
		if got, _ := e.LookPath(root, name); got != want {
			t.Errorf("%q = %q, want %q", name, got, want)
		}
	}
	without := NewEnv("windows", []string{"Path=" + root + "/bin"})
	if got, _ := without.LookPath(root, "npm"); got != root+"/bin/npm.cmd" {
		t.Errorf("without PATHEXT = %q", got)
	}
}

// The null device stands for an alias of the Microsoft Store, such as winget.exe. Go gives a mode for it that is not the
// one of a common file, and only Windows can make one.
func TestWindowsFindsAProgramThatIsNoCommonFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a link needs a right there, and TestTheAliasesOfTheStoreAreFound has real aliases")
	}
	root := temporary(t)
	files(t, root, "bin/folder.exe/")
	if err := os.Symlink(os.DevNull, root+"/bin/winget.exe"); err != nil {
		t.Fatal(err)
	}
	e := NewEnv("windows", []string{"Path=" + root + "/bin"})
	for _, name := range []string{"winget", "winget.exe"} {
		if got, ok := e.LookPath(root, name); !ok || got != root+"/bin/winget.exe" {
			t.Errorf("%q = %q, %v", name, got, ok)
		}
	}
	if got, ok := e.LookPath(root, "folder"); ok {
		t.Errorf("the folder %q is a program", got)
	}
}

func TestAFolderInQuotesInThePathOfWindows(t *testing.T) {
	root := temporary(t)
	files(t, root, "a;b/tool.exe", "c d/other.exe")
	e := NewEnv("windows", []string{`Path="` + root + `/a;b";"` + root + `/c d"`})
	if got, _ := e.LookPath(root, "tool"); got != root+"/a;b/tool.exe" {
		t.Errorf("tool = %q", got)
	}
	if found, err := e.PathContains(root + "/c d"); err != nil || !found {
		t.Errorf("contains = %v, %v", found, err)
	}
	if err := e.PathRemove(root + "/c d"); err != nil {
		t.Fatal(err)
	}
	if err := e.PathAppend("C:/new"); err != nil {
		t.Fatal(err)
	}
	if want := `"` + root + `/a;b";C:\new`; pathOf(e) != want {
		t.Errorf("PATH = %q, want %q", pathOf(e), want)
	}
	unix := NewEnv("linux", []string{`PATH=/a":/b`})
	if found, err := unix.PathContains("/b"); err != nil || !found {
		t.Errorf("on Linux a quote is a letter of the name: %v, %v", found, err)
	}
}

// website/scripts/install.test.mjs has the same rows for install.ps1.
func TestNoQuoteOfThePathOfWindowsHidesAnotherFolder(t *testing.T) {
	for path, folders := range map[string][]string{
		`C:\a;C:\b`:             {`C:\a`, `C:\b`},
		`"C:\a;b";C:\c`:         {`C:\a;b`, `C:\c`},
		`"C:\a;b"\bin;C:\c`:     {`C:\a;b\bin`, `C:\c`},
		`"C:\a;b"/bin;C:\c`:     {`C:\a;b/bin`, `C:\c`},
		`C:\c;"C:\a;b"`:         {`C:\c`, `C:\a;b`},
		`"C:\a;b";C:\c;"C:\d`:   {`C:\a;b`, `C:\c`, `C:\d`},
		`C:\x";"C:\y z";C:\w`:   {`C:\x`, `C:\y z`, `C:\w`},
		`C:\a";C:\b;C:\c";C:\d`: {`C:\a`, `C:\b`, `C:\c`, `C:\d`},
		`C:\a;"C:\b;C:\c`:       {`C:\a`, `C:\b`, `C:\c`},
		`"C:\a;C:\b"x;C:\c`:     {`C:\a`, `C:\bx`, `C:\c`},
		`"C:\a;b"\"c d";C:\e`:   {`C:\a;b\c d`, `C:\e`},
		`C:\"a b"\bin;C:\c`:     {`C:\a b\bin`, `C:\c`},
		`C:\"a;b"\bin;C:\c`:     {`C:\a`, `b\bin`, `C:\c`},
		`""C:\a;C:\b`:           {`C:\a`, `C:\b`},
		`"";C:\a;"`:             {`C:\a`},
		`"C:\a";"C:\b"`:         {`C:\a`, `C:\b`},
	} {
		e := NewEnv("windows", []string{"Path=" + path})
		var got []string
		for _, entry := range e.entries() {
			if folder := e.folderOf(entry); folder != "" {
				got = append(got, folder)
			}
		}
		if !slices.Equal(got, folders) {
			t.Errorf("%s has %q, want %q", path, got, folders)
		}
		if err := errors.Join(e.PathPrepend(`C:\first`), e.PathAppend(`C:\last`)); err != nil {
			t.Fatal(err)
		}
		if want := `C:\first;` + path + `;C:\last`; pathOf(e) != want {
			t.Errorf("after prepend and append: %s, want %s", pathOf(e), want)
		}
		if err := errors.Join(e.PathRemove(`C:\first`), e.PathRemove(`C:\last`), e.PathRemove(`C:\none`)); err != nil {
			t.Fatal(err)
		}
		if pathOf(e) != path {
			t.Errorf("after remove: %s, want %s", pathOf(e), path)
		}
	}
}

func TestEnvFile(t *testing.T) {
	got, err := ParseEnvFile([]byte("\uFEFF# comment\r\n\r\nA=1\r\n  export B=\"two words\"  \nC='${HOME}'\nD=\nE=a=b # not a comment\n_f=\"it's\"\n"))
	want := []Variable{{"A", "1"}, {"B", "two words"}, {"C", "${HOME}"}, {"D", ""}, {"E", "a=b # not a comment"}, {"_f", "it's"}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestAWrongLineOfAnEnvFileShowsOnlyItsNumber(t *testing.T) {
	for _, line := range []string{
		"s3cr3t", "A =s3cr3t", "1A=s3cr3t", "A-B=s3cr3t", `A="s3cr3t`, `A="s3cr3t" x`, `A="`, "A='s3cr3t\"", "A=s3cr3t\x00", "A=\xff",
	} {
		_, err := ParseEnvFile([]byte("OK=1\n" + line))
		var e *Error
		if !errors.As(err, &e) || e.ID != diagnostic.EnvFileLine || e.Line != 2 {
			t.Errorf("%q: %v", line, err)
			continue
		}
		if strings.Contains(fmt.Sprintf("%+v %#v", *e, *e), "s3cr3t") {
			t.Errorf("%q: the error has the content", line)
		}
	}
}

func TestAMissingEnvFileIsAnError(t *testing.T) {
	root := temporary(t)
	if _, err := ReadEnvFile(root + "/.env.no"); errorID(err) != diagnostic.EnvFileMissing {
		t.Error(err)
	}
	if err := os.WriteFile(root+"/big", make([]byte, maxEnvFile+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadEnvFile(root + "/big"); errorID(err) != diagnostic.SystemRefused {
		t.Error(err)
	}
}

func FuzzEnvFile(f *testing.F) {
	f.Add([]byte("export A=\"b\"\n# c\nD='e"))
	f.Fuzz(func(t *testing.T, data []byte) {
		variables, err := ParseEnvFile(data)
		if err != nil {
			return
		}
		for _, v := range variables {
			if v.Name == "" || strings.ContainsAny(v.Name, "= \n\x00") || strings.ContainsAny(v.Value, "\n\x00") {
				t.Errorf("%q gave %q", data, v)
			}
		}
	})
}
