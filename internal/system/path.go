package system

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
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
	if !IsRelative(path) { // it starts at the disk of the root
		return filepath.ToSlash(filepath.VolumeName(root) + path)
	}
	return strings.TrimSuffix(filepath.ToSlash(root), "/") + "/" + filepath.ToSlash(path)
}

// below gives the path of a name in a folder, as a file writes it. It takes out each "." and each "/" too many, and never a
// "..", because after a link the shorter path is of another place.
func below(folder, name string) string {
	folder = filepath.ToSlash(folder)
	disk := filepath.ToSlash(filepath.VolumeName(folder))
	folder = folder[len(disk):]
	if strings.HasPrefix(folder, "/") {
		disk += "/"
	}
	parts := slices.DeleteFunc(strings.Split(folder+"/"+name, "/"), func(part string) bool { return part == "" || part == "." })
	if path := disk + strings.Join(parts, "/"); path != "" {
		return path
	}
	return "."
}

// IsRelative tells whether the folder where a path starts can change it. On Windows, a path can start at the root of the
// disk without the name of the disk.
func IsRelative(path string) bool {
	isOfDisk := runtime.GOOS == "windows" && (strings.HasPrefix(path, "/") || strings.HasPrefix(path, `\`))
	return !filepath.IsAbs(path) && !isOfDisk
}

// FromHere gives a path of an existing file for a command that the person writes where they are. It is
// the whole path if that is shorter, or if a link on the way makes ".." go to another place.
func FromHere(file string) string {
	here, err := os.Getwd()
	if err != nil {
		return file
	}
	near, ok := Between(here, file)
	if !ok {
		return file
	}
	if !strings.HasPrefix(near, "../") {
		return "./" + near
	}
	if len(near) > len(file) {
		return file
	}
	return near
}

// Between gives the path of an existing file from a folder. ok is false if there is none, or if a link on the way makes
// ".." go to another place.
func Between(folder, file string) (path string, ok bool) {
	near, err := filepath.Rel(folder, file)
	if err != nil || !isSameFile(Resolve(folder, near), file) {
		return "", false
	}
	return filepath.ToSlash(near), true
}

func isSameFile(a, b string) bool {
	first, errA := os.Stat(a)
	second, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(first, second)
}
