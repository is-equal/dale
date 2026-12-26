package syntax

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/is-equal/dale/internal/diagnostic"
)

func TestTheExamplesHaveNoErrorExceptWordsOfALaterVersion(t *testing.T) {
	for path, source := range examples(t) {
		_, diagnostics := Parse(path, source)
		for _, d := range diagnostics {
			if d.ID != diagnostic.TooEarly {
				t.Errorf("%s", d.Text(source))
			}
		}
	}
}

// examples gives the text of each .dale file of the repository. The folder with the private ones exists only on
// some computers.
func examples(t testing.TB) map[string]string {
	t.Helper()
	files := map[string]string{}
	for _, folder := range []string{"../../../examples", "../../../.claude/local/design/exemplos"} {
		err := filepath.WalkDir(folder, func(path string, _ fs.DirEntry, err error) error {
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
