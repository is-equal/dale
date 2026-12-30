package terminal

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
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
	r := startPlain(tasks...)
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
		// The folder of the variables is not the one of dale for a process of SYSTEM on Windows.
		if _, err := os.Lstat(file.Name()); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("the file is still in the folder of dale: %v", err)
		}
	}
}

func TestWithoutATemporaryFolderTheBeginningAndTheEndStayAndDaleSaysIt(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	temporary(t, missing)
	if got := os.TempDir(); got != missing {
		// GetTempPath2 gives C:\Windows\SystemTemp to a process of SYSTEM and reads no variable, so the folder of
		// dale is there: https://learn.microsoft.com/windows/win32/api/fileapi/nf-fileapi-gettemppath2w
		t.Skipf("the system gives the temporary folder %s and not the one of the variables", got)
	}
	r, o := startHidden("build")
	all := numbered(o, 5*maxKept)
	o.Close(true)
	expectBeginningAndEnd(t, r.err.String(), all)
}

func TestFirstTemporaryFileThatFailsLeavesTheBeginningAndTheEndAndDaleSaysIt(t *testing.T) {
	r, o := startHidden("build")
	// A file that refuses the first write fails as a temporary folder that is missing, on each system.
	o.kept.file = readOnly(t, nil)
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

// refusesWrites gives a file with the same content that dale can only read, so the next write fails as on a
// full disk.
func refusesWrites(t *testing.T, k *kept) *os.File {
	t.Helper()
	content := make([]byte, k.saved)
	if _, err := k.file.ReadAt(content, 0); err != nil {
		t.Fatal(err)
	}
	k.close()
	return readOnly(t, content)
}

// readOnly gives a file with this content that dale can only read.
func readOnly(t *testing.T, content []byte) *os.File {
	t.Helper()
	copied := filepath.Join(t.TempDir(), "copy")
	if err := os.WriteFile(copied, content, 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(copied)
	if err != nil {
		t.Fatal(err)
	}
	return file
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
		r := startPlain("lint", "test")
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
	for _, size := range []int{maxKept / 2, 10 * maxKept} {
		used := heapOf(func() any {
			p := newPlain(pipes(io.Discard, io.Discard), time.Now)
			t.Cleanup(p.Close)
			p.Start([]string{"build", "test"})
			o := p.Program(Program{Task: "build", Name: outside("npm"), Kind: Hidden})
			t.Cleanup(func() { o.Close(false) })
			numbered(o, size)
			return []any{p, o}
		})
		if used > 2*maxKept {
			t.Errorf("an output of %d bytes takes %d", size, used)
		}
	}
}
