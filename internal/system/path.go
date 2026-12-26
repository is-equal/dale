package system

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Resolve makes a path of a dale file absolute: it starts at the root. It does not clean the
// path, because ".." after a link must go where the system goes. An empty path stays empty, because it is a value
// that is missing and not the root.
func Resolve(root, path string) string {
	if path == "" {
		return ""
	}
	if filepath.IsAbs(path) {
		return filepath.ToSlash(path)
	}
	if runtime.GOOS == "windows" && (strings.HasPrefix(path, "/") || strings.HasPrefix(path, `\`)) {
		return filepath.ToSlash(filepath.VolumeName(root) + path)
	}
	return strings.TrimSuffix(filepath.ToSlash(root), "/") + "/" + filepath.ToSlash(path)
}

// FromHere gives a path of an existing file for a command that the person writes where they are. It is
// the whole path if that is shorter, or if a link on the way makes ".." go to another place.
func FromHere(file string) string {
	here, err := os.Getwd()
	if err != nil {
		return file
	}
	near, err := filepath.Rel(here, file)
	if err != nil || !isSameFile(near, file) {
		return file
	}
	if near = filepath.ToSlash(near); !strings.HasPrefix(near, "../") {
		return "./" + near
	}
	if len(near) > len(file) {
		return file
	}
	return near
}

func isSameFile(a, b string) bool {
	first, errA := os.Stat(a)
	second, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(first, second)
}

// FindRoot gives the folder of the nearest tasks.dale, in dir or above it.
func FindRoot(dir string) (string, bool) {
	for {
		if found, _ := FileExists(filepath.Join(dir, "tasks.dale")); found {
			return filepath.ToSlash(dir), true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}
