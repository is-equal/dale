//go:build mistakes && !windows

// Package mistakes makes each mistake of the table and expects that its test, or the compiler, notices it.
package mistakes

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestEachMistakeIsNoticed(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	right := runWithoutMistakes(t, root)
	for _, m := range table {
		t.Run(m.rule, func(t *testing.T) {
			t.Parallel()
			overlay := writeOverlay(t, root, m)
			if m.compiler != "" {
				expectRefusal(t, root, m, overlay)
				return
			}
			// A test that already fails would look as if it noticed the mistake.
			if !strings.Contains(right, "--- PASS: "+m.test+" ") {
				t.Fatalf("%s does not pass without the mistake, or it has another name now. Run: go test -run '^%s$' ./%s", m.test, m.test, m.pkg)
			}
			expectFailure(t, root, m, overlay)
		})
	}
}

// runWithoutMistakes runs all the tests of the table at once, because one run for each row takes twice the time.
func runWithoutMistakes(t *testing.T, root string) string {
	var tests, packages []string
	for _, m := range table {
		if m.test != "" {
			tests, packages = append(tests, m.test), append(packages, "./"+m.pkg)
		}
	}
	slices.Sort(packages)
	out := goTool(root, "", append([]string{"test", "-count=1", "-v", "-p=4", "-run=^(" + strings.Join(tests, "|") + ")$"}, slices.Compact(packages)...)...)
	if isRefused(out) {
		t.Fatalf("the project does not compile without a mistake\n%s", out)
	}
	return out
}

func expectFailure(t *testing.T, root string, m mistake, overlay string) {
	out := goTool(root, overlay, "test", "-count=1", "-v", "-timeout=2m", "-run=^"+m.test+"$", "./"+m.pkg)
	switch {
	case isRefused(out):
		t.Fatalf("%s does not compile with the mistake, so this row proves nothing. Write another mistake.\n%s", m.file, out)
	case strings.Contains(out, "--- PASS: "+m.test+" "):
		t.Fatalf("%s passes with the mistake in %s, so nothing protects this rule", m.test, m.file)
	case !strings.Contains(out, "--- FAIL: "+m.test+" "):
		t.Fatalf("%s gave no result with the mistake in %s\n%s", m.test, m.file, out)
	}
}

func expectRefusal(t *testing.T, root string, m mistake, overlay string) {
	if out := goTool(root, overlay, "build", "-o", os.DevNull, "./"+m.pkg); !strings.Contains(out, m.compiler) {
		t.Fatalf("the compiler does not say %q about the mistake in %s\n%s", m.compiler, m.file, out)
	}
}

// isRefused is also true when go vet refuses the code, because go test runs a part of it.
func isRefused(out string) bool {
	return strings.Contains(out, "[build failed]") || strings.Contains(out, "[setup failed]")
}

// writeOverlay gives the file that shows go the changed source. The file of the project does not change.
func writeOverlay(t *testing.T, root string, m mistake) string {
	source := filepath.Join(root, m.file)
	data, err := os.ReadFile(source)
	if err != nil {
		t.Fatalf("the row is stale: %v", err)
	}
	if n := strings.Count(string(data), m.old); n != 1 {
		t.Fatalf("the row is stale: %s has its old text %d times, not once. Update the row.\n%s", m.file, n, m.old)
	}
	folder := t.TempDir()
	changed := filepath.Join(folder, filepath.Base(m.file))
	overlay := filepath.Join(folder, "overlay.json")
	replace, err := json.Marshal(map[string]map[string]string{"Replace": {source: changed}})
	if err != nil {
		t.Fatal(err)
	}
	write(t, changed, strings.Replace(string(data), m.old, m.new, 1))
	write(t, overlay, string(replace))
	return overlay
}

func write(t *testing.T, path, text string) {
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// goTool gives the output of go, also when it fails. The overlay goes in GOFLAGS, because a test can start go build
// itself.
func goTool(root, overlay string, args ...string) string {
	command := exec.Command("go", args...)
	command.Dir = root
	if overlay != "" {
		command.Env = append(os.Environ(), "GOFLAGS="+os.Getenv("GOFLAGS")+` "-overlay=`+overlay+`"`)
	}
	out, err := command.CombinedOutput()
	if err != nil {
		return string(out) + err.Error()
	}
	return string(out)
}
