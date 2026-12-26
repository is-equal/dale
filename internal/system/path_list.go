package system

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
)

func (e Env) separator() string {
	if e.state().goos == "windows" {
		return ";"
	}
	return ":"
}

func (e Env) folders() []string {
	if e.get("PATH") == "" {
		return nil
	}
	return strings.Split(e.get("PATH"), e.separator())
}

// setFolders never leaves an empty entry, because it means the current folder.
func (e Env) setFolders(folders []string) {
	folders = slices.DeleteFunc(folders, func(f string) bool { return f == "" })
	e.Set("PATH", strings.Join(folders, e.separator()))
}

func (e Env) native(dir string) (string, error) {
	if dir == "" {
		return "", failure(diagnostic.PathValueEmpty, dir)
	}
	if strings.Contains(dir, e.separator()) {
		return "", failure(diagnostic.PathSeparator, dir)
	}
	if e.state().goos == "windows" {
		return strings.ReplaceAll(dir, "/", `\`), nil
	}
	return dir, nil
}

func (e Env) sameFolder(a, b string) bool {
	if e.state().goos != "windows" {
		return path.Clean(a) == path.Clean(b)
	}
	clean := func(p string) string { return path.Clean(strings.ReplaceAll(p, `\`, "/")) }
	return strings.EqualFold(clean(a), clean(b))
}

// PathPrepend puts an absolute folder first in PATH.
func (e Env) PathPrepend(dir string) error {
	folder, err := e.native(dir)
	if err != nil {
		return err
	}
	e.setFolders(append([]string{folder}, e.folders()...))
	return nil
}

func (e Env) PathAppend(dir string) error {
	folder, err := e.native(dir)
	if err != nil {
		return err
	}
	e.setFolders(append(e.folders(), folder))
	return nil
}

func (e Env) PathRemove(dir string) error {
	folder, err := e.native(dir)
	if err != nil {
		return err
	}
	if _, ok := e.Lookup("PATH"); !ok {
		return nil
	}
	e.setFolders(slices.DeleteFunc(e.folders(), func(f string) bool { return e.sameFolder(f, folder) }))
	return nil
}

// PathContains compares whole folders.
func (e Env) PathContains(dir string) (bool, error) {
	folder, err := e.native(dir)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(e.folders(), func(f string) bool { return e.sameFolder(f, folder) }), nil
}

// LookPath finds a program, as a command that runs in dir would. A name with / starts at dir.
// Other names are searched in PATH, and never in the current folder. If it finds none, it still gives
// the file of a name with /, which may exist.
func (e Env) LookPath(dir, name string) (string, bool) {
	if name == "" {
		return "", false
	}
	if e.state().goos == "windows" {
		name = strings.ReplaceAll(name, `\`, "/")
	}
	if strings.Contains(name, "/") {
		return e.runnable(Resolve(dir, name))
	}
	for _, folder := range e.folders() {
		// A relative folder in PATH would run a program of whatever folder dale is in.
		if !filepath.IsAbs(folder) {
			continue
		}
		if found, ok := e.runnable(Resolve(folder, name)); ok {
			return found, true
		}
	}
	return "", false
}

// runnable tries the file, and on Windows also the file with each extension of PATHEXT.
func (e Env) runnable(file string) (string, bool) {
	if e.state().goos != "windows" {
		mode, isFile := programFile(file)
		return file, isFile && executable(mode)
	}
	extensions := strings.Split(strings.ToLower(e.get("PATHEXT")), ";")
	extensions = slices.DeleteFunc(extensions, func(x string) bool { return x == "" })
	if len(extensions) == 0 {
		extensions = []string{".com", ".exe", ".bat", ".cmd"}
	}
	if _, isFile := programFile(file); isFile && slices.Contains(extensions, strings.ToLower(path.Ext(file))) {
		return file, true
	}
	for _, extension := range extensions {
		if _, isFile := programFile(file + extension); isFile {
			return file + extension, true
		}
	}
	return file, false
}

// programFile takes a folder that the system does not let dale see for one without the program, because the search
// goes on in the next folder of PATH, as in a shell.
func programFile(file string) (fs.FileMode, bool) {
	info, err := os.Stat(file)
	if err != nil {
		return 0, false
	}
	return info.Mode(), info.Mode().IsRegular()
}

func executable(mode fs.FileMode) bool { return mode.Perm()&0o111 != 0 }
