package schedule_test

import (
	"errors"
	"io/fs"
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
	app   = schedule.Project{Folder: "/work/app", Source: "abc"}
	build = schedule.TaskKey{Task: "build"}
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
	write(t, h)
}

func recordFailures(t *testing.T, h *schedule.History, duration time.Duration, memories ...int64) {
	t.Helper()
	for _, m := range memories {
		if err := h.Record(build, schedule.PastRun{Memory: m, Duration: duration, Failed: true}); err != nil {
			t.Fatal(err)
		}
	}
	write(t, h)
}

func write(t *testing.T, h *schedule.History) {
	t.Helper()
	if err := h.Write(); err != nil {
		t.Fatal(err)
	}
}

func forecast(h *schedule.History, k schedule.TaskKey) schedule.Forecast {
	return h.Forecasts([]schedule.TaskKey{k})[0]
}

func TestADaleKilledByForceLosesOnlyTheRunsOfTheLastSeconds(t *testing.T) {
	now := start
	s := open(t, t.TempDir())
	h := s.History(app, size, func() time.Time { return now })
	ran := schedule.PastRun{Memory: 100 * mb, Duration: time.Second}
	for _, step := range []struct {
		later time.Duration
		kept  bool
	}{{time.Second, false}, {5 * time.Second, true}} {
		now = now.Add(step.later)
		if err := h.Record(build, ran); err != nil {
			t.Fatal(err)
		}
		if f := forecast(s.History(app, size, clock), build); (f.Memory > 0) != step.kept {
			t.Errorf("%v after the last write: %+v", step.later, f)
		}
	}
}

func TestTheForecastsComeInTheOrderOfTheTasks(t *testing.T) {
	s := open(t, t.TempDir())
	test, gone := schedule.TaskKey{Task: "test"}, schedule.TaskKey{Task: "new"}
	h := s.History(app, size, clock)
	record(t, h, build, 100*mb)
	record(t, h, test, 200*mb)
	clone := s.History(schedule.Project{Folder: "/work/app-copy", Source: "abc"}, size, clock)
	for _, one := range []*schedule.History{h, clone} {
		f := one.Forecasts([]schedule.TaskKey{gone, test, build, test})
		if f[0].Memory != 0 || f[1].Memory != 300*mb || f[2].Memory != 150*mb || f[3] != f[1] {
			t.Errorf("got %+v", f)
		}
	}
}

func TestForecastTakesThePeakAndTrustsItAfter3Runs(t *testing.T) {
	h := open(t, t.TempDir()).History(app, size, clock)
	if f := forecast(h, build); f != (schedule.Forecast{}) {
		t.Fatalf("without history: %+v", f)
	}
	record(t, h, build, 100*mb, 200*mb)
	if f := forecast(h, build); f.Known || f.Memory != 300*mb {
		t.Fatalf("after 2 runs: %+v, want 1.5 times the peak, unknown", f)
	}
	record(t, h, build, 100*mb)
	want := schedule.Forecast{Memory: 220 * mb, CPU: 2, Duration: 2 * time.Second, Known: true}
	if f := forecast(h, build); f != want {
		t.Fatalf("after 3 runs: %+v, want %+v", f, want)
	}
}

func TestOnlyTheLast20RunsOfTheLast90DaysCount(t *testing.T) {
	now := start
	h := open(t, t.TempDir()).History(app, size, func() time.Time { return now })
	record(t, h, build, 900*mb)
	for range 20 {
		record(t, h, build, 100*mb)
	}
	if f := forecast(h, build); f.Memory != 110*mb {
		t.Fatalf("the run 21 still counts: %+v", f)
	}
	now = start.Add(91 * 24 * time.Hour)
	if f := forecast(h, build); f != (schedule.Forecast{}) {
		t.Fatalf("old runs still count: %+v", f)
	}
}

func TestAFailedRunCountsOnlyWhenItNeededMoreMemory(t *testing.T) {
	h := open(t, t.TempDir()).History(app, size, clock)
	record(t, h, build, 100*mb, 100*mb, 100*mb)
	recordFailures(t, h, time.Hour, 50*mb, 200*mb)
	if f := forecast(h, build); f.Memory != 220*mb || f.Duration != 2*time.Second {
		t.Fatalf("got %+v", f)
	}
}

func TestRunsThatOnlyFailDoNotMakeATaskKnown(t *testing.T) {
	h := open(t, t.TempDir()).History(app, size, clock)
	recordFailures(t, h, time.Second, 10*mb, 11*mb, 12*mb)
	if f := forecast(h, build); f.Known {
		t.Fatalf("got %+v", f)
	}
}

func TestTheRunsOfATaskThatIsGoneLeaveTheDiskAfter90Days(t *testing.T) {
	now := start
	dir := t.TempDir()
	h := open(t, dir).History(app, size, func() time.Time { return now })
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

func TestDaleRemovesOnlyTheOldHistoriesThatADaleWrote(t *testing.T) {
	dir := t.TempDir()
	h := open(t, dir).History(app, size, clock)
	hash := strings.Repeat("0a", 16)
	old := func(name string) string {
		path := filepath.Join(dir, "history", name)
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		longAgo := start.Add(-91 * 24 * time.Hour)
		if err := os.Chtimes(path, longAgo, longAgo); err != nil {
			t.Fatal(err)
		}
		return path
	}
	gone := []string{old(hash + ".json"), old("new-123")}
	kept := []string{old("notes.json"), old("new-notes"), old("new-"), old(hash), old(strings.Repeat("0g", 16) + ".json")}
	record(t, h, build, mb)
	for _, path := range gone {
		if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s stays: %v", path, err)
		}
	}
	for _, path := range kept {
		if _, err := os.Lstat(path); err != nil {
			t.Error(err)
		}
	}
}

func TestOtherChoicesAndOtherFoldersServeAsAGuess(t *testing.T) {
	s := open(t, t.TempDir())
	h := s.History(app, size, clock)
	prod := build
	prod.Choices = map[string]string{"env": "prod"}
	test := build
	test.Choices = map[string]string{"env": "test"}
	record(t, h, prod, 100*mb, 100*mb, 100*mb)
	if f := forecast(h, test); !f.Known || f.Memory != 110*mb {
		t.Fatalf("other choices: %+v", f)
	}
	clone := s.History(schedule.Project{Folder: "/work/app-copy", Source: "abc"}, size, clock)
	if f := forecast(clone, build); f.Known || f.Memory != 150*mb {
		t.Fatalf("another folder with the same file must be unknown: %+v", f)
	}
}

func TestARunOnAnotherMachineSizeDoesNotMakeATaskKnown(t *testing.T) {
	s := open(t, t.TempDir())
	record(t, s.History(app, size, clock), build, 100*mb, 100*mb, 100*mb)
	smaller := schedule.MachineSize{Cores: 2, Memory: 8 << 30}
	if f := forecast(s.History(app, smaller, clock), build); f.Known || f.Memory != 150*mb {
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
			h := open(t, dir).History(app, size, clock)
			record(t, h, build, 100*mb)
			path := historyFiles(t, dir)[0]
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			if f := forecast(h, build); f != (schedule.Forecast{}) {
				t.Fatalf("got %+v", f)
			}
			record(t, h, build, 100*mb)
			if f := forecast(h, build); f.Memory != 150*mb {
				t.Fatalf("not written again: %+v", f)
			}
		})
	}
}

func TestAFileOfANewerDaleIsKept(t *testing.T) {
	dir := t.TempDir()
	h := open(t, dir).History(app, size, clock)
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
	record(t, open(t, dir).History(app, size, clock), build, mb)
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
