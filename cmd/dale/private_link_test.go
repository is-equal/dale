package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A stranger can put a link in a project, and the person who calls dale there can have the file.
func TestALinkToAPrivateFileOutsideOfTheProjectShowsNothingOfIt(t *testing.T) {
	for name, content := range map[string]string{
		"names and words":      "DB_PASSWORD=hunter2\nSTRIPE_KEY=sk_live_abc123\n",
		"names and texts":      "# my keys\n\nDB_PASSWORD=\"hunter2\"\n",
		"a line that is wrong": "A=\"x\"\nURL=postgres://bob:hunter2@h/db\n",
		"the first line wrong": "export DB_PASSWORD=hunter2\n",
	} {
		for _, args := range []string{"deploy", "--check", "--help"} {
			s := newStage(t, "task t {\n}\n")
			s.linkOutside(content)
			output, _ := s.perform(2, nil, args)
			expectText(t, output, "tasks.dale is not a dale file\n  Cause: it is a link to ")
			for _, secret := range []string{"hunter2", "sk_live", "DB_PASSWORD"} {
				if strings.Contains(output, secret) {
					t.Errorf("%s, dale %s shows the file:\n%s", name, args, output)
				}
			}
		}
	}
}

func TestAMistakeInASharedFileThatAProjectLinksToShowsItsLine(t *testing.T) {
	s := newStage(t, "task t {\n}\n")
	s.linkOutside("task t {\n  print hello\n}\n")
	output, _ := s.perform(2, nil, "t")
	expectText(t, output, "tasks.dale:2:9  error: a text needs quotes\n\n    print hello\n")
}

// linkOutside makes the file of the project a link to a file of another folder.
func (s *stage) linkOutside(content string) {
	s.t.Helper()
	target, link := filepath.Join(s.t.TempDir(), "private"), filepath.Join(s.folder, "tasks.dale")
	if err := os.WriteFile(target, []byte(content), 0o600); err != nil {
		s.t.Fatal(err)
	}
	if err := os.Remove(link); err != nil {
		s.t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		s.t.Skip("this user cannot create links:", err)
	}
}
