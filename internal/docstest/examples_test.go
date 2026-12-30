//go:build darwin || linux

package docstest

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAMistakeIsRefusedOnlyByAnErrorOfDale(t *testing.T) {
	cases := []struct {
		name string
		done result
		want status
	}{
		{"an error of the file", result{exit: 2, output: "File      1 problem\n\ntasks.dale:2:3  error: if has no else\n"}, passed},
		{"a check that does not end after an error", result{exit: -1, timedOut: true, output: "tasks.dale:2:3  error: if has no else\n"}, failed},
		{"a crash", result{exit: 2, output: "panic: runtime error: index out of range\n\ngoroutine 1 [running]:\n"}, failed},
		{"a file that dale accepts", result{exit: 0, output: "File      ok, 1 task\n"}, failed},
		{"a file that dale accepts on a machine without the program", result{exit: 1, output: "File      ok, 1 task\nMachine   1 problem\n"}, failed},
		{"an exit without an error", result{exit: 1, output: ""}, failed},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got, detail := refusal(c.done); got != c.want {
				t.Errorf("refusal gives %s (%s), want %s", got, detail, c.want)
			}
		})
	}
}

func TestAPieceAMistakeAndACallIncludeFromTheFolderOfTheCompleteExamples(t *testing.T) {
	for file, want := range map[string]string{
		"words/include/tasks.dale":             "words/include",
		"pieces/words/include/share.dale":      "words/include",
		"wrong/words/include/most-common.dale": "words/include",
		"calls/words/param/most-common.dale":   "words/param",
		"tutorial.dale":                        ".",
		"recipes/pieces/example.dale":          "recipes/pieces",
	} {
		if got := pageFolder(file); got != want {
			t.Errorf("pageFolder(%q) = %q, want %q", file, got, want)
		}
	}
}

func TestABlockNamesOnlyAFileOfExamples(t *testing.T) {
	// Each file exists, so only the name can make the block wrong.
	root := t.TempDir()
	examples := filepath.Join(root, "examples")
	for _, file := range []string{filepath.Join(root, "out.dale"), filepath.Join(examples, "out.dale"), filepath.Join(examples, "README.md"), filepath.Join(examples, "words", "a b.dale"), filepath.Join(examples, "words", "run.dale")} {
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("task a {\n}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := exampleFile(examples, "words/run.dale", nil); err != nil {
		t.Fatalf("a right name is refused: %v", err)
	}
	for _, name := range []string{"../out.dale", "/out.dale", "words/../../out.dale", "README.md", "words/a b.dale"} {
		if _, err := exampleFile(examples, name, nil); err == nil {
			t.Errorf("the block name %q is accepted", name)
		}
	}
}
