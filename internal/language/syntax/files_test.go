package syntax

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/is-equal/dale/internal/diagnostic"
)

func TestTheExamplesHaveNoErrorExceptWordsOfALaterVersion(t *testing.T) {
	for path, source := range examples(t) {
		_, diagnostics := Parse(path, source)
		for _, d := range diagnostics {
			if d.ID != diagnostic.TooEarly {
				t.Errorf("%s", shownWithLine(d, source))
			}
		}
	}
}

// isNotWhole tells whether a folder of examples/ has pieces, mistakes on purpose or command lines, and not whole files.
// examples/README.md names these folders, and internal/docstest tests them.
func isNotWhole(root, path string, entry fs.DirEntry) bool {
	return entry.IsDir() && filepath.Dir(path) == filepath.Clean(root) && slices.Contains([]string{"pieces", "wrong", "calls"}, entry.Name())
}

// examples gives the text of each .dale file of the repository. The folder with the private ones exists only on
// some computers.
func examples(t testing.TB) map[string]string {
	t.Helper()
	files := map[string]string{}
	for _, folder := range []string{"../../../examples", "../../../.claude/local/design/exemplos"} {
		err := filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
			if err == nil && isNotWhole(folder, path, entry) {
				return filepath.SkipDir
			}
			if err != nil || filepath.Ext(path) != ".dale" {
				return err
			}
			source, err := os.ReadFile(path)
			files[path] = string(source)
			return err
		})
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	if len(files) == 0 {
		t.Fatal("no example was found")
	}
	return files
}
