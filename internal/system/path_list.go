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

// entries gives the parts of PATH as they came, so that a change writes the others again without a difference.
func (e Env) entries() []string {
	if e.get("PATH") == "" {
		return nil
	}
	if e.state().goos == "windows" {
		return splitQuoted(e.get("PATH"))
	}
	return strings.Split(e.get("PATH"), e.separator())
}

// folderOf reads an entry. No name of Windows can have a quote.
func (e Env) folderOf(entry string) string {
	if e.state().goos == "windows" {
		return strings.ReplaceAll(entry, `"`, "")
	}
	return entry
}

// splitQuoted splits a PATH of Windows, where a folder in quotes can have a ";". In filepath.SplitList each quote opens or
// closes, so one quote too many hides the folders after it. Here a quote holds a ";" only as quotedEnd says.
// install.ps1 of the website has the same rule.
func splitQuoted(list string) []string {
	var entries []string
	for {
		quoted := quotedEnd(list)
		length := strings.IndexByte(list[quoted:], ';')
		if length < 0 {
			return append(entries, list)
		}
		entries = append(entries, list[:quoted+length])
		list = list[quoted+length+1:]
	}
}

// quotedEnd gives the length of the part in quotes at the start of an entry, or 0. The quote must close before a ";", a
// "\", a "/" or the end, because another one is a typing mistake.
func quotedEnd(entry string) int {
	inside, isOpen := strings.CutPrefix(entry, `"`)
	length := strings.IndexByte(inside, '"')
	if !isOpen || length < 0 {
		return 0
	}
	if after := inside[length+1:]; after != "" && !strings.ContainsRune(`;\/`, rune(after[0])) {
		return 0
	}
	return length + 2
}

// setEntries never leaves an empty entry, because it means the current folder.
func (e Env) setEntries(entries []string) {
	entries = slices.DeleteFunc(entries, func(entry string) bool { return entry == "" })
	e.Set("PATH", strings.Join(entries, e.separator()))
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
	e.setEntries(append([]string{folder}, e.entries()...))
	return nil
}

func (e Env) PathAppend(dir string) error {
	folder, err := e.native(dir)
	if err != nil {
		return err
	}
	e.setEntries(append(e.entries(), folder))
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
	e.setEntries(slices.DeleteFunc(e.entries(), func(entry string) bool { return e.sameFolder(e.folderOf(entry), folder) }))
	return nil
}

// PathContains compares whole folders.
func (e Env) PathContains(dir string) (bool, error) {
	folder, err := e.native(dir)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(e.entries(), func(entry string) bool { return e.sameFolder(e.folderOf(entry), folder) }), nil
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
	for _, entry := range e.entries() {
		folder := e.folderOf(entry)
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
		mode, ok := modeOf(file)
		return file, ok && mode.IsRegular() && executable(mode)
	}
	extensions := strings.Split(strings.ToLower(e.get("PATHEXT")), ";")
	extensions = slices.DeleteFunc(extensions, func(x string) bool { return x == "" })
	if len(extensions) == 0 {
		extensions = []string{".com", ".exe", ".bat", ".cmd"}
	}
	if isWindowsProgram(file) && slices.Contains(extensions, strings.ToLower(path.Ext(file))) {
		return file, true
	}
	for _, extension := range extensions {
		if isWindowsProgram(file + extension) {
			return file + extension, true
		}
	}
	return file, false
}

// isWindowsProgram takes all that is no folder, as exec.LookPath does. An alias of the Microsoft Store, such as
// winget.exe, is a reparse point that Windows starts and that Go does not take for a regular file.
func isWindowsProgram(file string) bool {
	mode, ok := modeOf(file)
	return ok && !mode.IsDir()
}

// modeOf takes a folder that the system does not let dale see for one without the program, because the search
// goes on in the next folder of PATH, as in a shell.
func modeOf(file string) (fs.FileMode, bool) {
	info, err := os.Stat(file)
	if err != nil {
		return 0, false
	}
	return info.Mode(), true
}

func executable(mode fs.FileMode) bool { return mode.Perm()&0o111 != 0 }
