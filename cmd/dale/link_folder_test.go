package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The shell keeps the path of the link in PWD, and the folders above that path belong to another project.
func TestAFolderReachedThroughALinkFindsTheProjectOfTheRealFolder(t *testing.T) {
	s := newStage(t, "task deploy {\n  print \"deploy of the project of the link\"\n}\n")
	shop := filepath.Join(filepath.Dir(s.folder), "shop")
	if err := os.MkdirAll(filepath.Join(shop, "web"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(shop, "tasks.dale"), []byte("task deploy {\n  print \"deploy of the shop\"\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(s.folder, "shortcut")
	if err := os.Symlink(filepath.Join(shop, "web"), link); err != nil {
		t.Skip("this user cannot create links:", err)
	}
	s.folder = link
	s.env = append(s.env, "PWD="+link)
	out, errs := s.outputs(0, "deploy")
	if !strings.Contains(out, "deploy of the shop") || strings.Contains(out, "of the link") {
		t.Errorf("dale ran the task of another project:\n%s%s", out, errs)
	}
	if !strings.HasPrefix(errs, "tasks.dale: ") || !strings.Contains(errs, "shop/tasks.dale\n") {
		t.Errorf("dale does not name the file of the real folder:\n%s", errs)
	}
}
