//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// closed makes a folder with the file f and the folder sub, and then takes the permission away.
func (s *stage) closed(name string, mode os.FileMode) {
	s.t.Helper()
	if os.Geteuid() == 0 {
		s.t.Skip("root can enter every folder")
	}
	folder := filepath.Join(s.folder, name)
	if err := os.MkdirAll(filepath.Join(folder, "sub"), 0o700); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "f"), nil, 0o600); err != nil {
		s.t.Fatal(err)
	}
	if err := os.Chmod(folder, mode); err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(func() { _ = os.Chmod(folder, 0o700) })
}

func TestAQuestionAboutAClosedFolderStopsTheTaskWithTheReason(t *testing.T) {
	for _, one := range []struct{ steps, path string }{
		{`if not file "closed/f" exists {
    print "went on"
  }`, "closed/f"},
		{`if not folder "closed/sub" exists {
    print "went on"
  }`, "closed/sub"},
		{`in "closed/sub" {
    print "went on"
  }`, "closed/sub"},
		{`in "closed/sub" run act {
    on error {
      print "went on"
    }
  }`, "closed/sub"},
	} {
		s := newStage(t, "task t {\n  "+one.steps+"\n}\n")
		s.closed("closed", 0)
		output, _ := s.perform(2, nil, "t")
		expectText(t, output, one.path+" cannot be read")
		expectText(t, output, "permission denied")
		if strings.Contains(output, "went on") {
			t.Errorf("the task went on:\n%s", output)
		}
	}
}

func TestAnEmptyPathIsAnErrorAndNeverTheRoot(t *testing.T) {
	for _, step := range []string{`file "${p}" exists`, `folder "${p}" exists`} {
		output, _ := newStage(t, "task t {\n  param p: text = \"\"\n  if "+step+" {\n    print \"yes\"\n  }\n}\n").perform(2, nil, "t")
		expectText(t, output, "the path is empty")
	}
	for _, step := range []string{"in p {\n    print \"in the root\"\n  }", "in p {\n    run ./missing\n  }", "for f in folder \"${p}\" glob \"*\" {\n    print f\n  }"} {
		output, _ := newStage(t, "task t {\n  param p: text = \"\"\n  "+step+"\n}\n").perform(2, nil, "t")
		expectText(t, output, "the path is empty")
	}
}

func TestAProgramInAClosedFolderIsNotSaidToBeMissing(t *testing.T) {
	s := newStage(t, "task t {\n  run closed/f\n}\n")
	s.closed("closed", 0)
	output, _ := s.perform(2, nil, "t")
	expectText(t, output, "closed/f cannot be read: permission denied")
}

// The plan knows a written path, and only the run knows one that a program gives.
func TestTheFileOfStdinIsJudgedByItsKindInThePlanAndInTheRun(t *testing.T) {
	for name, one := range map[string]struct {
		code int
		want string
	}{
		"folder":    {2, "folder is a folder"},
		"closed/f":  {2, "permission denied"},
		"named":     {2, "named cannot be read"},
		"nammed":    {2, "nammed does not exist\n  did you mean: named"},
		"/dev/null": {0, ""},
	} {
		for where, file := range map[string]string{
			"plan": "task t {\n  print \"began\"\n  run act read {\n    stdin file \"" + name + "\"\n  }\n}\n",
			"run":  "task t {\n  p = run act path\n  run act read {\n    stdin file p\n  }\n}\n",
		} {
			t.Run(where+" "+name, func(t *testing.T) {
				s := newStage(t, file)
				s.closed("closed", 0)
				if err := os.Mkdir(filepath.Join(s.folder, "folder"), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := unix.Mkfifo(filepath.Join(s.folder, "named"), 0o600); err != nil {
					t.Fatal(err)
				}
				c := s.start("t")
				if where == "run" {
					s.next().end(0, name)
				}
				if one.code == 0 {
					s.next().end(0, "")
				}
				output := s.expect(c, one.code)
				expectText(t, output, one.want)
				if one.code != 0 && strings.Contains(output, "began") {
					t.Errorf("the plan took the file:\n%s", output)
				}
			})
		}
	}
}

func TestAGlobSaysWhichFolderIsClosed(t *testing.T) {
	for _, one := range []struct {
		mode                  os.FileMode
		folder, pattern, want string
	}{
		{0, "a", "**/f", "a/closed cannot be read"},
		{0o444, "a", "closed/*", "a/closed cannot be read"},
		{0, "a/closed/sub", "*", "a/closed/sub cannot be read"},
	} {
		s := newStage(t, "task t {\n  for f in folder \""+one.folder+"\" glob \""+one.pattern+"\" {\n    print f\n  }\n}\n")
		s.closed("a/closed", one.mode)
		output, _ := s.perform(2, nil, "t")
		expectText(t, output, one.want)
		expectText(t, output, "permission denied")
	}
}

func TestTheClosedFolderOfAGlobIsNotTheSecretOfItsPattern(t *testing.T) {
	s := newStage(t, "task t {\n  env NAME: secret\n  for f in folder \".\" glob \"${NAME}/*\" {\n    print f\n  }\n}\n", "NAME=xyz")
	s.closed("xyz", 0)
	output, _ := s.perform(2, nil, "t")
	expectText(t, output, "${NAME}/* cannot be read")
	if strings.Contains(output, "xyz") {
		t.Errorf("the secret is in the output:\n%s", output)
	}
}
