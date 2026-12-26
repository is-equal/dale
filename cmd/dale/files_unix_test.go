//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
