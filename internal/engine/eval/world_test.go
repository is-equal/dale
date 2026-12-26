package eval_test

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/is-equal/dale/internal/engine/eval"
	"github.com/is-equal/dale/internal/language/check"
	"github.com/is-equal/dale/internal/language/syntax"
	"github.com/is-equal/dale/internal/language/value"
	"github.com/is-equal/dale/internal/system"
)

func TestTheScreenLearnsASecretWhenAnythingInTheFrameGetsIt(t *testing.T) {
	token := value.NewSecret("TOKEN", "s3cret")
	for name, give := range map[string]func(*eval.Frame){
		"a name":              func(f *eval.Frame) { f.Set("x", token) },
		"a text with it":      func(f *eval.Frame) { f.Set("x", value.Concat(value.NewWritten("a "), token)) },
		"a list with it":      func(f *eval.Frame) { f.Set("x", value.NewList(value.NewText("a"), token)) },
		"the args":            func(f *eval.Frame) { f.SetArgs(value.NewList(token)) },
		"the args of a frame": func(f *eval.Frame) { f.Enter([]value.Value{token}) },
		"the output":          func(f *eval.Frame) { f.WithOutput(token) },
	} {
		if hidden := hiddenBy(t, give); !slices.Equal(hidden, []string{"s3cret"}) {
			t.Errorf("%s: the screen hides %q", name, hidden)
		}
	}
}

// Without this rule, dale writes *** in the place of each "no" of a program.
func TestAnAnswerAboutASecretIsASecretThatTheScreenDoesNotLearn(t *testing.T) {
	answer, err := value.Contains(value.NewSecret("TOKEN", "s3cret"), value.NewWritten("a"))
	if err != nil {
		t.Fatal(err)
	}
	for name, v := range map[string]value.Value{
		"a yes or no": answer, "a text with one": value.Concat(value.NewWritten("found: "), answer), "an empty text": value.NewSecret("TOKEN", " "),
	} {
		if hidden := hiddenBy(t, func(f *eval.Frame) { f.Set("x", v) }); len(hidden) > 0 {
			t.Errorf("%s: the screen hides %q", name, hidden)
		}
		if !v.HasSecret() {
			t.Errorf("%s has no mark of a secret", name)
		}
	}
}

func hiddenBy(t *testing.T, give func(*eval.Frame)) []string {
	t.Helper()
	var hidden []string
	world := eval.NewWorld(&check.Project{}, t.TempDir(), system.Info{}, time.Now, func(secrets ...string) { hidden = append(hidden, secrets...) })
	frame, err := world.Top(system.NewEnv("linux", nil), nil)
	if err != nil {
		t.Fatal(err)
	}
	give(frame)
	return hidden
}

func TestASearchWithoutFilesHasThePathInItsShortForm(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "a", "b"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{".", "a", "./a", "a/", "a//b", "a/./b/.", "a/../a/b", "../" + filepath.Base(root), filepath.ToSlash(root) + "/a/"} {
		for _, pattern := range []string{"*.none", "b/*.none"} {
			file, _ := syntax.Parse("tasks.dale", "task a {\n  x = folder \""+folder+"\" glob \""+pattern+"\"\n  print x\n}\n")
			project, _ := check.Check(file)
			top, err := eval.NewWorld(project, root, system.Detect(), time.Now, func(...string) {}).Top(system.NewEnv("linux", nil), nil)
			if err != nil {
				t.Fatal(err)
			}
			found, err := top.Expr(project.Tasks[0].Decl.Body.Steps[0].(*syntax.Assign).Value, eval.NeverOver)
			if err != nil {
				t.Fatal(err)
			}
			if got, want := found.Search().String(), path.Join(folder, pattern); got != want {
				t.Errorf("the folder %s and %s give %s, want %s", folder, pattern, got, want)
			}
		}
	}
}
