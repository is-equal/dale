package schedule_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/is-equal/dale/internal/engine/schedule"
)

var (
	start = time.Now()
	size  = schedule.MachineSize{Cores: 8, Memory: 16 << 30}
	build = schedule.TaskKey{Project: "/work/app", Source: "abc", Task: "build"}
)

func open(t *testing.T, dir string) *schedule.Store {
	t.Helper()
	s, err := schedule.OpenStore(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func clock() time.Time { return start }

func record(t *testing.T, h *schedule.History, k schedule.TaskKey, memories ...int64) {
	t.Helper()
	for _, m := range memories {
		if err := h.Record(k, schedule.PastRun{Memory: m, CPUTime: 4 * time.Second, Duration: 2 * time.Second}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestForecastTakesThePeakAndTrustsItAfter3Runs(t *testing.T) {
	h := open(t, t.TempDir()).History(size, clock)
	if f := h.Forecast(build); f != (schedule.Forecast{}) {
		t.Fatalf("without history: %+v", f)
	}
	record(t, h, build, 100*mb, 200*mb)
	if f := h.Forecast(build); f.Known || f.Memory != 300*mb {
		t.Fatalf("after 2 runs: %+v, want 1.5 times the peak, unknown", f)
	}
	record(t, h, build, 100*mb)
	want := schedule.Forecast{Memory: 220 * mb, CPU: 2, Duration: 2 * time.Second, Known: true}
	if f := h.Forecast(build); f != want {
		t.Fatalf("after 3 runs: %+v, want %+v", f, want)
	}
}

func TestOnlyTheLast20RunsOfTheLast90DaysCount(t *testing.T) {
	now := start
	h := open(t, t.TempDir()).History(size, func() time.Time { return now })
	record(t, h, build, 900*mb)
	for range 20 {
		record(t, h, build, 100*mb)
	}
	if f := h.Forecast(build); f.Memory != 110*mb {
		t.Fatalf("the run 21 still counts: %+v", f)
	}
	now = start.Add(91 * 24 * time.Hour)
	if f := h.Forecast(build); f != (schedule.Forecast{}) {
		t.Fatalf("old runs still count: %+v", f)
	}
}

func TestAFailedRunCountsOnlyWhenItNeededMoreMemory(t *testing.T) {
	h := open(t, t.TempDir()).History(size, clock)
	record(t, h, build, 100*mb, 100*mb, 100*mb)
	for _, memory := range []int64{50 * mb, 200 * mb} {
		if err := h.Record(build, schedule.PastRun{Memory: memory, Duration: time.Hour, Failed: true}); err != nil {
			t.Fatal(err)
		}
	}
	if f := h.Forecast(build); f.Memory != 220*mb || f.Duration != 2*time.Second {
		t.Fatalf("got %+v", f)
	}
}

func TestRunsThatOnlyFailDoNotMakeATaskKnown(t *testing.T) {
	h := open(t, t.TempDir()).History(size, clock)
	for _, memory := range []int64{10 * mb, 11 * mb, 12 * mb} {
		if err := h.Record(build, schedule.PastRun{Memory: memory, Duration: time.Second, Failed: true}); err != nil {
			t.Fatal(err)
		}
	}
	if f := h.Forecast(build); f.Known {
		t.Fatalf("got %+v", f)
	}
}

func TestTheRunsOfATaskThatIsGoneLeaveTheDiskAfter90Days(t *testing.T) {
	now := start
	dir := t.TempDir()
	h := open(t, dir).History(size, func() time.Time { return now })
	record(t, h, build, mb)
	now = start.Add(91 * 24 * time.Hour)
	other := build
	other.Task = "lint"
	record(t, h, other, mb)
	data, err := os.ReadFile(historyFiles(t, dir)[0])
	if err != nil || strings.Contains(string(data), "build") || !strings.Contains(string(data), "lint") {
		t.Fatalf("got %s, %v", data, err)
	}
}

func TestOtherChoicesAndOtherFoldersServeAsAGuess(t *testing.T) {
	h := open(t, t.TempDir()).History(size, clock)
	prod := build
	prod.Choices = map[string]string{"env": "prod"}
	test := build
	test.Choices = map[string]string{"env": "test"}
	record(t, h, prod, 100*mb, 100*mb, 100*mb)
	if f := h.Forecast(test); !f.Known || f.Memory != 110*mb {
		t.Fatalf("other choices: %+v", f)
	}
	clone := build
	clone.Project = "/work/app-copy"
	if f := h.Forecast(clone); f.Known || f.Memory != 150*mb {
		t.Fatalf("another folder with the same file must be unknown: %+v", f)
	}
}

func TestARunOnAnotherMachineSizeDoesNotMakeATaskKnown(t *testing.T) {
	s := open(t, t.TempDir())
	record(t, s.History(size, clock), build, 100*mb, 100*mb, 100*mb)
	smaller := schedule.MachineSize{Cores: 2, Memory: 8 << 30}
	if f := s.History(smaller, clock).Forecast(build); f.Known || f.Memory != 150*mb {
		t.Fatalf("got %+v", f)
	}
}

func historyFiles(t *testing.T, dir string) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(dir, "history", "*"))
	if err != nil {
		t.Fatal(err)
	}
	return paths
}

func TestABrokenOrOldFileIsIgnoredAndWrittenAgain(t *testing.T) {
	for name, content := range map[string]string{"broken": `{"Version":1,"Runs":`, "old": `{"Version":0}`, "empty": ""} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			h := open(t, dir).History(size, clock)
			record(t, h, build, 100*mb)
			path := historyFiles(t, dir)[0]
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			if f := h.Forecast(build); f != (schedule.Forecast{}) {
				t.Fatalf("got %+v", f)
			}
			record(t, h, build, 100*mb)
			if f := h.Forecast(build); f.Memory != 150*mb {
				t.Fatalf("not written again: %+v", f)
			}
		})
	}
}

func TestAFileOfANewerDaleIsKept(t *testing.T) {
	dir := t.TempDir()
	h := open(t, dir).History(size, clock)
	record(t, h, build, 100*mb)
	path := historyFiles(t, dir)[0]
	newer := `{"Version":2,"Runs":"other form"}`
	if err := os.WriteFile(path, []byte(newer), 0o600); err != nil {
		t.Fatal(err)
	}
	record(t, h, build, 100*mb)
	if got, _ := os.ReadFile(path); string(got) != newer {
		t.Fatalf("overwritten: %s", got)
	}
}

func TestTheFilesAreOnlyForTheUserAndDoNotNameTheProject(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "dale")
	record(t, open(t, dir).History(size, clock), build, mb)
	path := historyFiles(t, dir)[0]
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data)+path[len(dir):], "work") {
		t.Fatalf("the folder of the project is on disk: %s", data)
	}
	if runtime.GOOS == "windows" {
		return // the profile folder protects the files
	}
	for _, p := range []string{dir, filepath.Dir(path), path} {
		info, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s has mode %v", p, info.Mode().Perm())
		}
	}
}
