package run

import (
	"os"
	"path/filepath"
	"testing"
)

// If two places look like one, dale writes both outputs of a program to one of them, and the reader of the other gets
// nothing.
func TestTwoOutputsAreOneOnlyIfTheyGoToTheSamePlace(t *testing.T) {
	folder := t.TempDir()
	pipe, otherPipe := pipeOf(t), pipeOf(t)
	log, logAgain := opened(t, filepath.Join(folder, "log")), opened(t, filepath.Join(folder, "log"))
	otherFile, null := opened(t, filepath.Join(folder, "other")), opened(t, os.DevNull)
	closed := pipeOf(t)
	_ = closed.Close() // the test needs only that it is closed

	for name, c := range map[string]struct {
		out, err *os.File
		want     bool
	}{
		"one pipe":              {pipe, pipe, true},
		"two pipes":             {pipe, otherPipe, false},
		"a file opened twice":   {log, logAgain, true},
		"two files":             {log, otherFile, false},
		"a pipe and a file":     {pipe, log, false},
		"a pipe and nothing":    {pipe, null, false},
		"a pipe that is closed": {closed, closed, false},
	} {
		if got := sameOutput(c.out, c.err); got != c.want {
			t.Errorf("%s: got %v, want %v", name, got, c.want)
		}
	}
}

// pipeOf gives the side of a new pipe that a program writes to.
func pipeOf(t *testing.T) *os.File {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = reader.Close(), writer.Close() }) // a test can close them before
	return writer
}

// opened can also read, because Windows gives the mode of a console only to a handle that can.
func opened(t *testing.T, path string) *os.File {
	t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() }) // the test writes nothing
	return f
}
