//go:build unix

package schedule

import (
	"io/fs"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// folderOf is a folder of any user, because a test without root cannot make one.
type folderOf struct {
	fs.FileInfo
	user uint32
	mode fs.FileMode
}

func (f folderOf) Mode() fs.FileMode { return fs.ModeDir | f.mode }
func (f folderOf) Sys() any          { return &syscall.Stat_t{Uid: f.user} }

func TestAPrivateFolderBelongsToTheUserOrIsUsedByRoot(t *testing.T) {
	for _, c := range []struct {
		name   string
		folder folderOf
		me     int
		want   bool
	}{
		{"mine", folderOf{user: 501, mode: 0o700}, 501, true},
		{"of another user", folderOf{user: 502, mode: 0o700}, 501, false},
		{"of another user, for root", folderOf{user: 502, mode: 0o700}, 0, true},
		{"mine, and others can read it", folderOf{user: 501, mode: 0o755}, 501, false},
	} {
		if got := isPrivate(c.folder, c.me); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

// A read of such a file waits until somebody writes, and then no Ctrl-C ends dale at once.
func TestANamedPipeInThePlaceOfTheHistoryIsNoFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pipe")
	if err := unix.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	read := make(chan error, 1)
	go func() { read <- decodeFile(path, &claimsFile{}) }()
	select {
	case err := <-read:
		if err == nil {
			t.Error("the pipe is a file")
		}
	case <-time.After(10 * time.Second):
		t.Error("the read waits")
	}
	if claims := readOther(path); claims != nil {
		t.Errorf("the pipe has the claims %v", claims)
	}
}
