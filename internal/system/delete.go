package system

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/is-equal/dale/internal/diagnostic"
)

// Folders are the folders that the rule of what can be deleted needs. A folder that the computer
// does not have is empty.
type Folders struct {
	Root  string
	Home  string
	Temp  string
	Cache string
}

// Deletion is a path that can be deleted.
type Deletion struct {
	Path string // with ".." and links resolved: show this one in the question
	Ask  bool   // it is outside the project, so a person must agree
	base string // a folder above Path that openParent starts at
}

// JudgeDelete tells if a path can be deleted, or moved away.
//
// path is the text of the file with its values. fixed is the text before the first ${ }, with
// the ready values in place; it is empty when the text has no value or starts with one.
// temporaries are the folders of "folder temporary" of this call.
func (f Folders) JudgeDelete(path, fixed string, temporaries []string) (Deletion, error) {
	if path == "" {
		return Deletion{}, failure(diagnostic.EmptyPath, path)
	}
	// A link at the end stays as it is, because only the link goes away.
	target := resolveLinks(Resolve(f.Root, path), false)
	if folder := f.protected(target); folder != "" {
		return Deletion{}, &Error{ID: diagnostic.NeverDelete, Path: path, Folder: folder}
	}
	if fixed != "" && !f.insideFixed(target, fixed) {
		return Deletion{}, &Error{ID: diagnostic.OutsideFixed, Path: path, Folder: fixed[:strings.LastIndex(fixed, "/")+1]}
	}
	answer := Deletion{Path: filepath.ToSlash(target), Ask: !isInside(target, resolveLinks(f.Root, true)), base: f.nearest(target)}
	for _, temporary := range temporaries {
		if target == resolveLinks(temporary, true) || isInside(target, resolveLinks(temporary, true)) {
			answer.Ask = false
		}
	}
	return answer, nil
}

// protected names the folder that would go away if target went away, or gives "".
func (f Folders) protected(target string) string {
	if filepath.Dir(target) == target {
		return "disk"
	}
	for _, p := range []struct{ name, path string }{
		{"home", f.Home}, {"temporary", f.Temp}, {"cache", f.Cache}, {"project", f.Root},
	} {
		if p.path == "" {
			continue
		}
		// As written too, because without a link in the path the folder is lost.
		if holds(target, filepath.FromSlash(p.path)) || holds(target, resolveLinks(p.path, true)) {
			return p.name
		}
	}
	return ""
}

// nearest gives the closest known folder above target. The user can always open it, and the root of
// the disk is only for a target far from all of them.
func (f Folders) nearest(target string) string {
	base := filepath.VolumeName(target) + string(filepath.Separator)
	for _, folder := range []string{f.Root, f.Home, f.Temp, f.Cache} {
		if folder == "" {
			continue
		}
		if known := resolveLinks(folder, true); isInside(target, known) && len(known) > len(base) {
			base = known
		}
	}
	return base
}

// holds tells if target is folder or one of the folders above it. It also compares the identity on
// disk, because macOS and Windows take two spellings of one name.
func holds(target, folder string) bool {
	wanted, wantedErr := os.Lstat(target)
	for {
		if folder == target {
			return true
		}
		if info, err := os.Lstat(folder); err == nil && wantedErr == nil && os.SameFile(info, wanted) {
			return true
		}
		parent := filepath.Dir(folder)
		if parent == folder {
			return false
		}
		folder = parent
	}
}

func (f Folders) insideFixed(target, fixed string) bool {
	slash := strings.LastIndex(fixed, "/")
	folder, start := fixed[:slash+1], fixed[slash+1:]
	if folder == "" {
		folder = "."
	}
	base := resolveLinks(Resolve(f.Root, folder), true)
	if !isInside(target, base) {
		return false
	}
	rest, _ := filepath.Rel(base, target)
	first, _, _ := strings.Cut(filepath.ToSlash(rest), "/")
	return strings.HasPrefix(first, start)
}

// isInside tells if target is below folder, and not folder itself.
func isInside(target, folder string) bool {
	rest, err := filepath.Rel(folder, target)
	if err != nil || rest == "." || rest == ".." {
		return false
	}
	return !strings.HasPrefix(rest, ".."+string(filepath.Separator))
}

// No system follows a chain of links this long, so it is a loop.
const maxLinks = 255

// resolveLinks walks an absolute path as the system does: each link is followed before the ".."
// after it. The last name is followed only with last. What does not exist stays as written.
func resolveLinks(path string, last bool) string {
	path = filepath.FromSlash(path)
	volume := filepath.VolumeName(path)
	done := volume + string(filepath.Separator)
	pending := names(path[len(volume):])
	for hops := 0; len(pending) > 0; {
		name := pending[0]
		pending = pending[1:]
		if name == ".." {
			done = filepath.Dir(done)
			continue
		}
		next := filepath.Join(done, name)
		target, linked := linkTarget(next)
		if !linked || (len(pending) == 0 && !last) || hops == maxLinks {
			done = next
			continue
		}
		hops++
		if filepath.IsAbs(target) {
			volume = filepath.VolumeName(target)
			done = volume + string(filepath.Separator)
			target = target[len(volume):]
		} else if strings.HasPrefix(target, string(filepath.Separator)) {
			done = volume + string(filepath.Separator)
		}
		pending = append(names(target), pending...)
	}
	return done
}

func names(path string) []string {
	var all []string
	for name := range strings.SplitSeq(filepath.ToSlash(path), "/") {
		if runtime.GOOS == "windows" && name != ".." {
			name = strings.TrimRight(name, " .") // Windows opens "dist/... " as dist
		}
		if name != "" && name != "." {
			all = append(all, name)
		}
	}
	return all
}

func linkTarget(path string) (string, bool) {
	info, err := os.Lstat(path)
	if err != nil || !isLink(info, path, os.Readlink) {
		return "", false
	}
	target, err := os.Readlink(path)
	return target, err == nil
}
