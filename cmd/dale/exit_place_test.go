package main

import (
	"os"
	"path/filepath"
	"testing"
)

// exitInBlocks has the program ./act only in the folder web, so an on exit of another folder does not find it.
const exitInBlocks = `
task t {
  param db: yes or no = no
  in "web" {
    run ./act up
    on exit {
      run ./act down
    }
  }
  if db {
    name = "db"
    on exit {
      run act drop ${name}
    }
  }
  run act tests
}
`

func withWeb(t *testing.T, s *stage) string {
	t.Helper()
	web := filepath.Join(s.folder, "web")
	if err := os.Mkdir(web, 0o700); err != nil {
		t.Fatal(err)
	}
	install(t, web, "act")
	return web
}

func TestAnOnExitOfAnIfOrOfAnInRunsAtTheEndOfTheTaskAndInItsFolder(t *testing.T) {
	s := newStage(t, exitInBlocks)
	withWeb(t, s)
	_, order := s.perform(0, nil, "t", "--db=yes")
	expectOrder(t, order, "up", "tests", "drop db", "down")
}

func TestAnOnExitOfAnIfThatDoesNotRunDoesNothing(t *testing.T) {
	s := newStage(t, exitInBlocks)
	withWeb(t, s)
	_, order := s.perform(0, nil, "t")
	expectOrder(t, order, "up", "tests", "down")
}

func TestAnOnExitWhoseFolderIsGoneIsAFailureAndTheOthersStillRun(t *testing.T) {
	s := newStage(t, exitInBlocks)
	web := withWeb(t, s)
	c := s.start("t", "--db=yes")
	s.next().end(0, "")
	tests := s.next()
	if err := os.RemoveAll(web); err != nil {
		t.Fatal(err)
	}
	tests.end(0, "")
	drop := s.next()
	expectOrder(t, []string{drop.words}, "drop db")
	drop.end(0, "")
	expectText(t, s.expect(c, 2), "error: the folder web does not exist")
}

func TestAnOnExitOfAnInCanUseAProgramThatALaterStepMakes(t *testing.T) {
	s := newStage(t, `
task t {
  in "web" {
    on exit {
      run ./act down
    }
    print "starts"
  }
  run act builds
}
`)
	if err := os.Mkdir(filepath.Join(s.folder, "web"), 0o700); err != nil {
		t.Fatal(err)
	}
	c := s.start("t")
	builds := s.next()
	install(t, filepath.Join(s.folder, "web"), "act")
	builds.end(0, "")
	down := s.next()
	expectOrder(t, []string{builds.words, down.words}, "builds", "down")
	down.end(0, "")
	s.expect(c, 0)
}
