package terminal

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// temporary gives the test a folder of its own for temporary files.
func temporary(t *testing.T, folder string) {
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, folder)
	}
}

func expectEmpty(t *testing.T, folder string) {
	t.Helper()
	files, err := os.ReadDir(folder)
	if err != nil || len(files) > 0 {
		t.Errorf("the temporary folder has %v, %v", files, err)
	}
}

// numbered writes lines to the two streams in turns, until they have this size, and gives them back.
func numbered(o *Output, size int) string {
	var all strings.Builder
	for i := 0; all.Len() < size; i++ {
		line := fmt.Sprintf("line %d\n", i)
		o.Write(Stream(i%2), []byte(line))
		all.WriteString(line)
	}
	return all.String()
}

func startHidden(tasks ...string) (*plainRun, *Output) {
	r := startPlain(false, tasks...)
	// The log joins the two streams.
	r.dev.out = r.err
	return r, r.Program(Program{Task: tasks[0], Name: outside("npm"), Kind: Hidden})
}

func TestLongHiddenOutputKeepsTheOrderOfItsLinesAndStreams(t *testing.T) {
	r, o := startHidden("build")
	want := numbered(o, 5*maxKept/2)
	o.Close(true)
	if r.err.String() != want {
		t.Errorf("the output has %d bytes and not the same %d", r.err.Len(), len(want))
	}
}

func TestOutputOnTheDiskIsPrivateHasNoSecretAndIsGoneAtTheEnd(t *testing.T) {
	for _, failed := range []bool{false, true} {
		folder := t.TempDir()
		temporary(t, folder)
		r, o := startHidden("build")
		r.Hide("s3cret-tok3n")
		for range 3 * maxKept / 16 {
			o.Write(Stdout, []byte("key s3cret-tok3n\n"))
		}
		file := o.kept.file
		if file == nil {
			t.Fatal("the output is not in a file")
		}
		if runtime.GOOS != "windows" {
			// Without a name, no kill can leave the file there.
			expectEmpty(t, folder)
			if info, err := file.Stat(); err != nil || info.Mode().Perm() != 0o600 {
				t.Errorf("the file has the mode %v, %v", info.Mode(), err)
			}
		}
		onDisk := make([]byte, maxKept/2)
		if _, err := file.ReadAt(onDisk, 0); err != nil || !strings.Contains(string(onDisk), "key ***\n") {
			t.Errorf("the file has no masked line: %v", err)
		}
		if strings.Contains(string(onDisk), "s3cret") {
			t.Error("the secret is on the disk")
		}
		o.Close(failed)
		expectEmpty(t, folder)
	}
}

func TestWithoutATemporaryFolderTheBeginningAndTheEndStayAndDaleSaysIt(t *testing.T) {
	temporary(t, filepath.Join(t.TempDir(), "missing"))
	r, o := startHidden("build")
	all := numbered(o, 5*maxKept)
	o.Close(true)
	expectBeginningAndEnd(t, r.err.String(), all)
}

func TestDiskThatFailsLaterLeavesTheBeginningAndTheEndAndDaleSaysIt(t *testing.T) {
	r, o := startHidden("build")
	all := numbered(o, 3*maxKept/2)
	o.kept.file = refusesWrites(t, &o.kept)
	all += numbered(o, 5*maxKept)
	o.Close(true)
	expectBeginningAndEnd(t, r.err.String(), all)
}

func TestGitHubLosesNoLineWhenTheTemporaryFileFails(t *testing.T) {
	for _, late := range []bool{false, true} {
		if !late {
			temporary(t, filepath.Join(t.TempDir(), "missing"))
		} else {
			temporary(t, t.TempDir())
		}
		r := startPlain(true, "lint", "test")
		r.dev.out = r.err
		r.Update(parallel(running("lint", Named)))
		o := r.Program(Program{Task: "lint", Name: outside("npx"), Kind: Named})
		all := numbered(o, 3*maxKept/2)
		if late {
			r.groups.held["lint"].file = refusesWrites(t, r.groups.held["lint"])
		}
		all += numbered(o, 5*maxKept)
		o.Close(false)
		r.Update(parallel(ended("lint", Done)))
		r.Close()
		shown := strings.NewReplacer("::group::Output of lint\n", "", "::endgroup::\n", "").Replace(r.err.String())
		if !strings.Contains(shown, all) {
			t.Errorf("late %v: a line is missing, or is out of its order", late)
		}
	}
}

// refusesWrites gives a file with the same content that dale can only read, so the next write fails as on a
// full disk.
func refusesWrites(t *testing.T, k *kept) *os.File {
	t.Helper()
	copied := filepath.Join(t.TempDir(), "copy")
	content := make([]byte, k.saved)
	if _, err := k.file.ReadAt(content, 0); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(copied, content, 0o600); err != nil {
		t.Fatal(err)
	}
	k.close()
	readOnly, err := os.Open(copied)
	if err != nil {
		t.Fatal(err)
	}
	return readOnly
}

func expectBeginningAndEnd(t *testing.T, shown, all string) {
	t.Helper()
	begin, rest, found := strings.Cut(shown, "(lines are missing here, because the temporary file of dale failed: ")
	_, end, _ := strings.Cut(rest, ")\n")
	if !found || strings.Count(rest, "(lines are missing") > 0 {
		t.Fatal("dale does not say once that lines are missing")
	}
	if len(begin) < maxKept/2 || !strings.HasPrefix(all, begin) {
		t.Errorf("the beginning has %d bytes, or is not the one of the program", len(begin))
	}
	if len(end) < maxKept/4 || !strings.HasSuffix(all, "\n"+end) {
		t.Errorf("the end has %d bytes, or is not the one of the program", len(end))
	}
}

func TestVisibleOutputNeedsNoFileAndRepeatsItsLast50Lines(t *testing.T) {
	for name, line := range map[string]string{"short": "%d of the short lines\n", "long": "%d" + strings.Repeat("x", maxKept/20) + "\n"} {
		r := startPlain(false, "lint", "test")
		r.Update(parallel(running("lint", Named)))
		o := r.Program(Program{Task: "lint", Name: outside("npx"), Kind: Named})
		count := 2*maxKept/len(line) + 2*shownAgain
		for i := range count {
			o.Write(Stderr, fmt.Appendf(nil, line, i))
		}
		if name == "short" && o.kept.file != nil {
			t.Error("an output that is already on the screen went to a file")
		}
		o.Close(true)
		r.err.Reset()
		r.Close()
		var want strings.Builder
		for i := count - shownAgain; i < count; i++ {
			fmt.Fprintf(&want, "  "+line, i)
		}
		if !strings.Contains(r.err.String(), string(onlyLastText)+"\n"+want.String()) {
			t.Errorf("%s: the end does not have the last lines", name)
		}
	}
}

// heapOf gives the memory that stays in use for what do gives back.
func heapOf(do func() any) int {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	kept := do()
	runtime.GC()
	runtime.ReadMemStats(&after)
	runtime.KeepAlive(kept)
	return int(after.HeapAlloc) - int(before.HeapAlloc)
}

func TestKeptOutputTakesAboutItsSizeInMemory(t *testing.T) {
	for name, c := range map[string]struct {
		kind   StepKind
		gitHub bool
		most   int
	}{"hidden": {Hidden, false, 2 * maxKept}, "GitHub": {Named, true, 4 * maxKept}} {
		for _, size := range []int{maxKept / 2, 10 * maxKept} {
			used := heapOf(func() any {
				p := newPlain(pipes(io.Discard, io.Discard), time.Now, c.gitHub)
				t.Cleanup(p.Close)
				p.Start([]string{"build", "test"})
				o := p.Program(Program{Task: "build", Name: outside("npm"), Kind: c.kind})
				t.Cleanup(func() { o.Close(false) })
				numbered(o, size)
				return []any{p, o}
			})
			if used > c.most {
				t.Errorf("%s: an output of %d bytes takes %d", name, size, used)
			}
		}
	}
}

func TestGitHubShowsALongOutputWholeAndLeavesNoFileHoweverTheTaskEnds(t *testing.T) {
	for _, state := range []State{Done, Failed, Stopped, Running} {
		t.Run(state.String(), func(t *testing.T) {
			folder := t.TempDir()
			temporary(t, folder)
			r := startPlain(true, "lint", "test")
			r.dev.out = r.err
			r.Update(parallel(running("lint", Named)))
			o := r.Program(Program{Task: "lint", Name: outside("npx"), Kind: Named})
			all := numbered(o, 5*maxKept/2)
			r.PrintText(Stderr, "test", outside("other"))
			if r.groups.held["lint"].file == nil {
				t.Error("the output is not in a file")
			}
			o.Close(state == Failed)
			r.Update(parallel(ended("lint", state)))
			r.Close()
			if !strings.Contains(r.err.String(), "::group::Output of lint\n"+all+"::endgroup::\n") {
				t.Error("the output is not whole in its group")
			}
			lines := strings.SplitAfter(all, "\n")
			end := "Output of lint\n" + string(onlyLastText) + "\n" + strings.Join(lines[len(lines)-1-shownAgain:], "")
			if strings.Contains(r.err.String(), end) != (state == Failed) {
				t.Error("only a failure repeats its last lines at the end")
			}
			expectEmpty(t, folder)
		})
	}
}
