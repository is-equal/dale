package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/is-equal/dale/internal/diagnostic"
	"github.com/is-equal/dale/internal/system"
)

// from starts the calls in a folder below the one of tasks.dale.
func (s *stage) from(folder string) {
	s.t.Helper()
	s.folder = filepath.Join(s.folder, folder)
	if err := os.MkdirAll(s.folder, 0o700); err != nil {
		s.t.Fatal(err)
	}
}

func (s *stage) outputs(code int, args ...string) (out, errs string) {
	s.t.Helper()
	c := s.start(args...)
	s.expect(c, code)
	return c.out.String(), c.errs.String()
}

func TestAFileOfAFolderAboveIsNamedOnlyInTheErrorOutput(t *testing.T) {
	const file, line = "task version {\n  print \"1.2.3\"\n}\n", "tasks.dale: ../../tasks.dale\n"
	for _, args := range []string{"version", "--check", "--help", "version --help", "version --dry-run"} {
		s := newStage(t, file)
		words := strings.Fields(args)
		out, errs := s.outputs(0, words...)
		if strings.Contains(errs, "tasks.dale:") {
			t.Errorf("dale %s names the file of its own folder:\n%s", args, errs)
		}
		s.from("web/src")
		below, errsBelow := s.outputs(0, words...)
		if below != out {
			t.Errorf("dale %s writes %q in the folder of the file, and %q below", args, out, below)
		}
		if !strings.HasPrefix(errsBelow, line) || strings.Count(errsBelow, line) != 1 {
			t.Errorf("dale %s does not begin with the line of the file:\n%s", args, errsBelow)
		}
		s.env = append(s.env, "DALE_TASK=release")
		if _, errs := s.outputs(0, words...); strings.Contains(errs, line) {
			t.Errorf("dale %s names the file in a dale of another dale:\n%s", args, errs)
		}
	}
}

func TestATasksDaleThatCannotBeUsedNeverGivesWayToTheOneAbove(t *testing.T) {
	for want, spoil := range map[string]func(path string) error{
		"is a folder": func(path string) error { return os.Mkdir(path, 0o700) },
		"it is a link to a file that does not exist": func(path string) error { return os.Symlink("gone", path) },
		"permission denied":                          func(path string) error { return os.WriteFile(path, []byte("task t {\n}\n"), 0) },
	} {
		if want == "permission denied" && (runtime.GOOS == "windows" || os.Geteuid() == 0) {
			continue
		}
		s := newStage(t, "task t {\n  print \"from above\"\n}\n")
		s.from("web")
		if err := spoil(filepath.Join(s.folder, "tasks.dale")); err != nil {
			t.Skip("this user cannot create links:", err)
		}
		output, _ := s.perform(2, nil, "t")
		expectText(t, output, "error: tasks.dale ")
		expectText(t, output, want)

		// dale names the folder without links, and on Windows with the case of the disk: C:/Windows for a TEMP of C:\WINDOWS.
		folder, err := filepath.EvalSymlinks(s.folder)
		if err != nil {
			t.Fatal(err)
		}
		bad := filepath.ToSlash(folder) + "/tasks.dale"
		s.from("src")
		output, _ = s.perform(2, nil, "t")
		expectText(t, output, want)
		if want != "permission denied" { // the line of the file names it
			expectText(t, output, bad)
		}
		if strings.Contains(output, "from above") {
			t.Errorf("the file above ran:\n%s", output)
		}
	}
}

func TestTheErrorOfAFileOfAnotherOwnerNamesTheUsersAndSaysWhatToDo(t *testing.T) {
	problem := fileProblem(&system.Error{
		ID: diagnostic.SystemRefused, Path: "/tmp/tasks.dale", Err: &system.OtherOwnerError{File: "eve", Folder: "root"},
	}, "/tmp/work")
	text := problem.Shown().Raw()
	expectText(t, text, "error: /tmp/tasks.dale cannot be used")
	expectText(t, text, "it belongs to eve, and its folder belongs to root")
	expectText(t, text, "if you trust the file, call dale in its folder")
}

func TestTheErrorOfNoFileSaysHowFarDaleLooked(t *testing.T) {
	s := newStage(t, "")
	if err := os.Remove(filepath.Join(s.folder, "tasks.dale")); err != nil {
		t.Fatal(err)
	}
	output, _ := s.perform(2, nil, "t")
	expectText(t, output, "there is no tasks.dale here")
	expectText(t, output, "dale looked in this folder and in the ones above, up to ")
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		expectText(t, output, ", because the folder above it belongs to another user")
	}
}
