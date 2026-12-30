//go:build unix

package run_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/is-equal/dale/internal/engine/run"
)

func TestAKeptOutputStartsItsOwnLineAfterAnErrorLineWithoutAnEnd(t *testing.T) {
	code, text := runWith(t, "task goal {\n  found = run ./look.sh\n  print found\n}\n", func(o *run.Options) {
		script := "#!/bin/sh\nprintf half >&2\necho kept\nexit 3\n"
		if err := os.WriteFile(filepath.Join(o.Plan.World.Root, "look.sh"), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	})
	expectEnd(t, code, text, 3, "half\nkept\n")
}
