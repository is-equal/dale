//go:build unix

package terminal

import (
	"errors"
	"os"
	"testing"
)

func TestAPipeWithoutAReaderIsNotAFailureOfTheDisk(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	reader.Close()
	r := startPlain(false, "a")
	r.dev.out = newOutlet(writer, nil)
	r.PrintText(Stdout, "", outside("1"))
	if !errors.Is(r.OutputError(), ErrReaderGone) {
		t.Errorf("the failure is %v", r.OutputError())
	}
}
