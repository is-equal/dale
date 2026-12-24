package system

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/is-equal/dale/internal/diagnostic"
)

func pipeWith(t *testing.T, content string) Pipe {
	t.Helper()
	out, in, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { out.Close() })
	go func() {
		_, _ = io.WriteString(in, content)
		in.Close()
	}()
	return Pipe{File: out}
}

func openFile(t *testing.T, content string) *os.File {
	t.Helper()
	path := filepath.Join(t.TempDir(), "input")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { file.Close() })
	return file
}

func TestTheTextOfAPipeLosesOnlyItsLastLineBreak(t *testing.T) {
	for content, want := range map[string]string{"a\nb\n\n": "a\nb\n", "a\r\n": "a", "": ""} {
		if got, err := pipeWith(t, content).Text(); err != nil || got != want {
			t.Errorf("%q: got %q, %v", content, got, err)
		}
	}
}

func TestAPipeThatIsNotATextOrIsTooBigIsRefused(t *testing.T) {
	for want, content := range map[diagnostic.ID]string{diagnostic.NotUTF8: "a\xff", diagnostic.TooBig: strings.Repeat("a", maxPipeText+1)} {
		var refused *Error
		if _, err := pipeWith(t, content).Text(); !errors.As(err, &refused) || refused.ID != want {
			t.Errorf("want %s, got %v", want, err)
		}
	}
}

func TestTheNullDeviceIsNotAPipe(t *testing.T) {
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	if (Pipe{File: null}).Exists() {
		t.Error("the null device counts as a pipe")
	}
}

func TestOnlyAContentThatNobodyReadIsLeft(t *testing.T) {
	out, in, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	defer in.Close()
	if (Pipe{File: out}).HasLeft() {
		t.Error("an open pipe without content has something left")
	}
	if _, err := io.WriteString(in, "text"); err != nil {
		t.Fatal(err)
	}
	if !(Pipe{File: out}).HasLeft() {
		t.Error("the content of the pipe is not seen")
	}

	if (Pipe{File: openFile(t, "")}).HasLeft() {
		t.Error("an empty file has something left")
	}
	file := openFile(t, "one\ntwo\n")
	if !(Pipe{File: file}).HasLeft() {
		t.Error("the content of the file is not seen")
	}
	if _, err := io.ReadFull(file, make([]byte, 4)); err != nil {
		t.Fatal(err)
	}
	if (Pipe{File: file}).HasLeft() {
		t.Error("a file that another program reads too has something left")
	}
}
