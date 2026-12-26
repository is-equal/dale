package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/is-equal/dale/internal/engine/process"
	"github.com/is-equal/dale/internal/terminal"
)

func TestACallThatLeavesAProgramAliveIsNeverASuccess(t *testing.T) {
	log, err := os.Create(filepath.Join(t.TempDir(), "log"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	view := terminal.Open(terminal.Options{Out: log, Err: log, Plain: true, Now: time.Now})
	defer view.Close()
	for code, want := range map[int]int{0: 1, 3: 3} {
		if got := withLeft(view, code, process.ErrCannotStop); got != want {
			t.Errorf("the code %d becomes %d, want %d", code, got, want)
		}
	}
}
