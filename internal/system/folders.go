package system

import (
	"os"
	"os/user"
	"path/filepath"

	"github.com/is-equal/dale/internal/diagnostic"
)

func HomeFolder(e Env) (string, error) {
	variable := "HOME"
	if e.state().goos == "windows" {
		variable = "USERPROFILE"
	}
	if home := e.get(variable); home != "" {
		return folder("home", home)
	}
	current, err := user.Current()
	if err != nil {
		return "", noFolder("home")
	}
	return folder("home", current.HomeDir)
}

func TempFolder(e Env) (string, error) {
	if e.state().goos != "windows" {
		if dir := e.get("TMPDIR"); dir != "" {
			return folder("temporary", dir)
		}
		return "/tmp", nil
	}
	for _, name := range []string{"TMP", "TEMP"} {
		if dir := e.get(name); dir != "" {
			return folder("temporary", dir)
		}
	}
	return folder("temporary", os.TempDir())
}

func CacheFolder(e Env) (string, error) {
	switch e.state().goos {
	case "windows":
		return folder("cache", e.get("LOCALAPPDATA"))
	case "darwin":
		return belowHome(e, "Library/Caches")
	}
	// The XDG specification says to ignore a relative XDG_CACHE_HOME.
	if dir := e.get("XDG_CACHE_HOME"); filepath.IsAbs(dir) {
		return folder("cache", dir)
	}
	return belowHome(e, ".cache")
}

func belowHome(e Env, path string) (string, error) {
	home, err := HomeFolder(e)
	if err != nil {
		return "", noFolder("cache")
	}
	return folder("cache", filepath.Join(home, path))
}

func folder(which, path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", noFolder(which)
	}
	return filepath.ToSlash(filepath.Clean(path)), nil
}

func noFolder(which string) error { return &Error{ID: diagnostic.NoHome, Folder: which} }
