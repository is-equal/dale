package system

import (
	"path/filepath"
	"runtime"
	"strings"
)

// Resolve makes a path of a dale file absolute: it starts at the root. It does not clean the
// path, because ".." after a link must go where the system goes.
func Resolve(root, path string) string {
	if filepath.IsAbs(path) {
		return filepath.ToSlash(path)
	}
	if runtime.GOOS == "windows" && (strings.HasPrefix(path, "/") || strings.HasPrefix(path, `\`)) {
		return filepath.ToSlash(filepath.VolumeName(root) + path)
	}
	return strings.TrimSuffix(filepath.ToSlash(root), "/") + "/" + filepath.ToSlash(path)
}

// FindRoot gives the folder of the nearest tasks.dale, in dir or above it.
func FindRoot(dir string) (string, bool) {
	for {
		if FileExists(filepath.Join(dir, "tasks.dale")) {
			return filepath.ToSlash(dir), true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}
