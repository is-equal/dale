//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// longWork has steps of dale itself that take years: a search in a folder with two links to itself, and a pattern that
// looks at the whole text again for each letter. macOS follows up to 32 links in a path.
var longWork = map[string]string{
	"glob":    `found = folder "." glob "` + strings.Repeat("loop*/", 30) + `none"`,
	"pattern": `found = text letters extract /a.*z|a/g`,
}

// The function reads the text itself, because an error shows the values of the call, and to cut 4 MB for the screen
// takes many seconds with the race detector on a busy computer.
func stageOfLongWork(t *testing.T, step string) *stage {
	t.Helper()
	s := newStage(t, `
task stopped {
  on exit {
    run act cleanup
  }
  letters = file "letters" read
  run act begin
  `+step+`
  print found
  print letters
}

task late {
  on exit {
    run act cleanup
  }
  run search {
    timeout 1s
  }
  run act never
}

function search {
  letters = file "letters" read
  `+step+`
  print found
  print letters
}
`)
	if err := os.WriteFile(filepath.Join(s.folder, "letters"), []byte(strings.Repeat("a", 4<<20)), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"loop1", "loop2"} {
		if err := os.Symlink(".", filepath.Join(s.folder, name)); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func TestCtrlCEndsALongWorkOfDaleItself(t *testing.T) {
	for name, step := range longWork {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := stageOfLongWork(t, step)
			c := s.start("stopped")
			s.next().end(0, "")
			time.Sleep(300 * time.Millisecond) // a Ctrl-C before the search gives the same result
			if err := c.cmd.Process.Signal(os.Interrupt); err != nil {
				t.Fatal(err)
			}
			cleanup := s.next()
			expectOrder(t, []string{cleanup.words}, "cleanup")
			cleanup.end(0, "")
			expectText(t, s.expect(c, interruptedCode), "by Ctrl-C")
		})
	}
}

func TestATimeoutEndsALongWorkOfDaleItself(t *testing.T) {
	for name, step := range longWork {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := stageOfLongWork(t, step)
			c := s.start("late")
			cleanup := s.next()
			expectOrder(t, []string{cleanup.words}, "cleanup")
			cleanup.end(0, "")
			expectText(t, s.expect(c, 1), "ran out of time after 1s")
		})
	}
}
