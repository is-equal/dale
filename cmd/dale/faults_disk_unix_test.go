//go:build unix

package main

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// kind is what the system tells about a path. The answer of dale depends on it, and not on how it came there.
type kind int

const (
	aFile kind = iota
	aFolder
	aClosedFile   // it is there, and nobody can read it
	aClosedFolder // it is there, and nobody can look inside
	aPipe
	aDevice
	nothing
	aLostLink // to a place where nothing is
	refused   // the system does not tell what is there
	aShutLink // to a place that the system does not tell
	aLoop     // of links, which leads to nothing
	noPath
)

// thing is what a test puts at a path of the project.
type thing struct {
	name, path string
	kind       kind
	why        string // the reason of the system, if it refuses
	make       func(root string) error
}

const (
	denied  = "permission denied"
	saysYes = "#!/bin/sh\necho yes\n"
)

// put makes a file, and then sets the mode of a path, which is the file or a folder above it.
func put(file, path string, mode os.FileMode) func(string) error {
	return func(root string) error {
		file := filepath.Join(root, file)
		return errors.Join(os.MkdirAll(filepath.Dir(file), 0o700), os.WriteFile(file, []byte(saysYes), 0o700), os.Chmod(filepath.Join(root, path), mode))
	}
}

func link(target string, first func(string) error) func(string) error {
	return func(root string) error {
		return errors.Join(first(root), os.Symlink(target, filepath.Join(root, "link")))
	}
}

func none(string) error { return nil }

func pipeAt(name string) func(string) error {
	return func(root string) error { return unix.Mkfifo(filepath.Join(root, name), 0o600) }
}

var things = []thing{
	{name: "a file", path: "f", make: put("f", "f", 0o700)},
	{name: "a name with a space and accents", path: "my ação é", make: put("my ação é", "my ação é", 0o700)},
	{name: "a name with a line break", path: "a\nb", make: put("a\nb", "a\nb", 0o700)},
	{name: "a name that begins with -", path: "-rf", make: put("-rf", "-rf", 0o700)},
	{name: "a link to a file", path: "link", make: link("f", put("f", "f", 0o700))},
	{name: "a folder", path: "d", kind: aFolder, make: put("d/f", "d", 0o700)},
	{name: "a link to a folder", path: "link", kind: aFolder, make: link("d", put("d/f", "d", 0o700))},
	{name: "a closed file", path: "f", kind: aClosedFile, why: denied, make: put("f", "f", 0)},
	{name: "a closed folder", path: "d", kind: aClosedFolder, why: denied, make: put("d/f", "d", 0)},
	{name: "a folder that shows only its names", path: "d", kind: aClosedFolder, why: denied, make: put("d/f", "d", 0o444)},
	{name: "a named pipe", path: "pipe", kind: aPipe, make: pipeAt("pipe")},
	{name: "a device", path: "/dev/null", kind: aDevice, make: none},
	{name: "nothing", path: "gone", kind: nothing, make: none},
	{name: "nothing, in a missing folder", path: "no/gone", kind: nothing, make: none},
	{name: "a file in place of a folder", path: "f/x", kind: nothing, make: put("f", "f", 0o700)},
	{name: "a broken link", path: "link", kind: aLostLink, make: link("gone", none)},
	{name: "a file in a closed folder", path: "d/f", kind: refused, why: denied, make: put("d/f", "d", 0)},
	{name: "a file in a folder that shows only its names", path: "d/f", kind: refused, why: denied, make: put("d/f", "d", 0o444)},
	{name: "a file two folders below a closed one", path: "d/e/f", kind: refused, why: denied, make: put("d/e/f", "d", 0)},
	{name: "a name that is too long", path: strings.Repeat("n", 300), kind: refused, why: "file name too long", make: none},
	{name: "a link into a closed folder", path: "link", kind: aShutLink, why: denied, make: link("d/f", put("d/f", "d", 0))},
	{name: "a link to itself", path: "link", kind: aLoop, why: "too many levels of symbolic links", make: link("link", none)},
	{name: "an empty path", path: "", kind: noPath, make: none},
}

// use is a step that needs what is at the path p. An answer is yes or no, which the task writes, noFiles, or a part of
// the error. A kind without an answer has the one of everyUse, and then other.
type use struct {
	name, steps string
	answers     map[kind]string
	other       string
	late        int // the code of an error that only the run can find, if it is not 2
	missing     int // the late code of a path where nothing is, if it is not late
}

const (
	noFiles = ": no files"
	gone    = " does not exist"
	notFile = " is not a file"
)

// everyUse has the first law: a place where dale could not look is never a no, and never a success. A step that needs
// what a loop of links leads to has the reason of the system, because the link is there.
var everyUse = map[kind]string{refused: "cannot be read", aShutLink: "cannot be read", aLoop: "cannot be read", noPath: "the path is empty"}

var uses = []use{
	{name: "file exists", steps: "if file \"${p}\" exists {\n    print \"yes\"\n  } else {\n    print \"no\"\n  }",
		answers: map[kind]string{aFile: "yes", aClosedFile: "yes", aLoop: "no"}, other: "no"},
	{name: "folder exists", steps: "if folder \"${p}\" exists {\n    print \"yes\"\n  } else {\n    print \"no\"\n  }",
		answers: map[kind]string{aFolder: "yes", aClosedFolder: "yes", aLoop: "no"}, other: "no"},
	{name: "file read", steps: "content = file \"${p}\" read\n  if content is not \"\" {\n    print \"yes\"\n  }",
		answers: map[kind]string{aFile: "yes", aFolder: "is a folder", aClosedFolder: "is a folder", nothing: gone, aLostLink: gone}, other: "cannot be read"},
	{name: "a glob in it", steps: "for one in folder \"${p}\" glob \"*\" {\n    env ONE = one\n    print \"yes\"\n  }",
		answers: map[kind]string{aFolder: "yes", aClosedFolder: "cannot be read", nothing: gone, aLostLink: gone}, other: "is a file"},
	// It looks for the name, so it finds also a link that leads nowhere.
	{name: "a glob of it", steps: "for one in folder \".\" glob \"${p}\" {\n    env ONE = one\n    print \"yes\"\n  }",
		answers: map[kind]string{nothing: noFiles, noPath: "the pattern is empty", aDevice: noFiles, aShutLink: "yes", aLoop: "yes"}, other: "yes"},
	{name: "in", steps: "in p {\n    run act\n    print \"yes\"\n  }",
		answers: map[kind]string{aFolder: "yes", aClosedFolder: "cannot be entered", aFile: "is a file", aClosedFile: "is a file"}, other: gone},
	{name: "stdin file", steps: "run act {\n    stdin file p\n  }\n  print \"yes\"",
		answers: map[kind]string{aFile: "yes", aDevice: "yes", aFolder: "is a folder", aClosedFolder: "is a folder", nothing: gone, aLostLink: gone}, other: "cannot be read"},
	// As bash: 127 for a path where nothing is, and 126 for one that is there and cannot run.
	{name: "run", steps: "run \"./${p}\"", late: 126, missing: 127,
		answers: map[kind]string{aFile: "yes", aClosedFile: "has no permission to run", noPath: notFile, nothing: gone, aLostLink: gone, aDevice: gone}, other: notFile},
}

// kindFor is the only place that knows root, who can open everything. But root also cannot run a file without the
// permission to run.
func (x thing) kindFor(u use) kind {
	if os.Geteuid() != 0 || x.why != denied || x.kind == aClosedFile && u.name == "run" {
		return x.kind
	}
	if x.kind == aClosedFolder {
		return aFolder
	}
	return aFile
}

func (u use) answer(k kind) string { return cmp.Or(u.answers[k], everyUse[k], u.other) }

func TestEachUseOfAPathSaysWhatIsThereOrWhyItCannotLook(t *testing.T) {
	for _, u := range uses {
		for _, x := range things {
			// The plan judges a path that the file writes, and the run judges one that the task reads.
			for when, first := range map[string]string{
				"plan": `p = "` + strings.ReplaceAll(x.path, "\n", `\n`) + `"`, "run": `p = file "path" read`,
			} {
				t.Run(u.name+"/"+x.name+"/"+when, func(t *testing.T) {
					t.Parallel()
					s := newStage(t, "task a {\n  "+first+"\n  "+u.steps+"\n}\n")
					s.place(x.make)
					if err := os.WriteFile(filepath.Join(s.folder, "path"), []byte(x.path), 0o600); err != nil {
						t.Fatal(err)
					}
					code := 2
					if when == "run" {
						code = cmp.Or(u.late, code)
						if u.answer(x.kindFor(u)) == gone {
							code = cmp.Or(u.missing, code)
						}
					}
					s.expectAnswer(u.answer(x.kindFor(u)), x.why, code)
				})
			}
		}
	}
}

func (s *stage) place(make func(root string) error) {
	s.t.Helper()
	if err := make(s.folder); err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(func() { _ = os.Chmod(filepath.Join(s.folder, "d"), 0o700) }) // so that the test can delete it
}

// expectAnswer checks also that a task with an error did not write yes or no. why is the reason of an error of the system.
func (s *stage) expectAnswer(want, why string, code int) {
	s.t.Helper()
	printed := ""
	switch want {
	case "yes", "no":
		printed, code = want+"\n", 0
	case noFiles:
		code = 0
	}
	c := s.start("a")
	s.endEach(c, nil)
	output := s.expect(c, code)
	if got := c.out.String(); got != printed {
		s.t.Errorf("the task writes %q, want %q\n%s", got, printed, output)
	}
	if printed != "" {
		return
	}
	expectText(s.t, c.errs.String(), want)
	if strings.Contains(want, "cannot") {
		expectText(s.t, c.errs.String(), why)
	}
}

func TestATasksDaleThatIsThereIsNeverSaidToBeMissing(t *testing.T) {
	for _, x := range []thing{
		{name: "a named pipe", why: "not a regular file", make: pipeAt("tasks.dale")},
		{name: "a link to a device", why: "not a regular file", make: linkTasks("/dev/null", none)},
		{name: "a link to itself", why: "too many levels of symbolic links", make: linkTasks("tasks.dale", none)},
		{name: "a link into a closed folder", why: denied, make: linkTasks("d/f", put("d/f", "d", 0))},
	} {
		t.Run(x.name, func(t *testing.T) {
			t.Parallel()
			if x.why == denied && os.Geteuid() == 0 {
				t.Skip("root can enter every folder")
			}
			s := newStage(t, "")
			if err := os.Remove(filepath.Join(s.folder, "tasks.dale")); err != nil {
				t.Fatal(err)
			}
			s.place(x.make)
			s.expectAnswer("tasks.dale cannot be read", x.why, 2)
		})
	}
}

func linkTasks(target string, first func(string) error) func(string) error {
	return func(root string) error {
		return errors.Join(first(root), os.Symlink(target, filepath.Join(root, "tasks.dale")))
	}
}
