package schedule

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	keptRuns = 20
	keptFor  = 90 * 24 * time.Hour
	// trusted is the number of runs that make a task known. A failed run does not count,
	// because it can stop long before the peak.
	trusted = 3
)

// TaskKey names what was run. Nothing else of a task goes to disk.
type TaskKey struct {
	Project string // the folder of tasks.dale; only its hash is stored
	Source  string // a hash of tasks.dale, to find the same file in another folder
	Task    string
	// Choices holds only params with a closed type, `a or b` and `yes or no`. Never a text,
	// a number or a secret.
	Choices map[string]string
}

type PastRun struct {
	Memory   int64 // peak, in bytes
	CPUTime  time.Duration
	Duration time.Duration
	Failed   bool
}

type Forecast struct {
	Memory   int64 // 0 without history
	CPU      float64
	Duration time.Duration
	Known    bool
}

// MachineSize is the size of this machine. A run on another size does not make a task known.
type MachineSize struct {
	Cores  float64
	Memory int64
}

type History struct {
	store *Store
	size  MachineSize
	now   func() time.Time
}

func (s *Store) History(size MachineSize, now func() time.Time) *History {
	return &History{s, size, now}
}

type entry struct {
	At       time.Time
	Memory   int64
	CPUTime  time.Duration
	Duration time.Duration
	Failed   bool
	Cores    float64
	Total    int64
}

type historyFile struct {
	Version int
	Source  string
	Runs    map[string][]entry // by task and choices
}

func runsKey(k TaskKey) string {
	words := []string{k.Task}
	for _, name := range slices.Sorted(maps.Keys(k.Choices)) {
		words = append(words, name+"="+k.Choices[name])
	}
	return strings.Join(words, " ")
}

func (h *History) path(k TaskKey) string {
	sum := sha256.Sum256([]byte(k.Project))
	return filepath.Join(h.store.dir, "history", hex.EncodeToString(sum[:16])+".json")
}

// Record adds a run. A failed run counts only when it needed more memory than the others.
func (h *History) Record(k TaskKey, r PastRun) error {
	err := h.store.locked(func() error {
		var file historyFile
		if err := decodeFile(h.path(k), &file); errors.Is(err, errNewer) {
			return nil
		} else if err != nil || file.Runs == nil {
			file = historyFile{Runs: map[string][]entry{}}
		}
		file.Version, file.Source = version, k.Source
		for key, runs := range file.Runs {
			if file.Runs[key] = h.recent(runs); len(file.Runs[key]) == 0 {
				delete(file.Runs, key)
			}
		}
		key := runsKey(k)
		runs := file.Runs[key]
		if r.Failed && len(runs) > 0 && r.Memory <= peak(runs) {
			return nil
		}
		runs = append(runs, entry{h.now(), r.Memory, r.CPUTime, r.Duration, r.Failed, h.size.Cores, h.size.Memory})
		file.Runs[key] = runs[max(0, len(runs)-keptRuns):]
		h.removeOld()
		return replace(h.path(k), file)
	})
	if err != nil {
		return fmt.Errorf("record the run of %s: %w", k.Task, err)
	}
	return nil
}

func (h *History) removeOld() {
	dir := filepath.Join(h.store.dir, "history")
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if info, err := e.Info(); err == nil && h.now().Sub(info.ModTime()) > keptFor {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

func (h *History) recent(runs []entry) []entry {
	return slices.DeleteFunc(runs, func(e entry) bool { return h.now().Sub(e.At) > keptFor })
}

// Forecast looks for the runs of these choices, then of the task, then of the same file in
// another folder. A history that cannot be read counts as none.
func (h *History) Forecast(k TaskKey) Forecast {
	var f Forecast
	// The lock keeps readers away from the rename of a writer, which Windows refuses.
	h.store.locked(func() error {
		var file historyFile
		if decodeFile(h.path(k), &file) != nil {
			file = historyFile{}
		}
		runs := h.recent(file.Runs[runsKey(k)])
		if len(runs) == 0 {
			runs = h.ofTask(file, k.Task)
		}
		if len(runs) > 0 {
			f = h.forecast(runs)
			return nil
		}
		if runs = h.elsewhere(k); len(runs) > 0 {
			f = h.forecast(runs)
			f.Known, f.Memory = false, peak(runs)*3/2
		}
		return nil
	})
	return f
}

func (h *History) ofTask(file historyFile, task string) []entry {
	var runs []entry
	for key, some := range file.Runs {
		if name, _, _ := strings.Cut(key, " "); name == task {
			runs = append(runs, some...)
		}
	}
	runs = h.recent(runs)
	slices.SortFunc(runs, func(a, b entry) int { return a.At.Compare(b.At) })
	return runs[max(0, len(runs)-keptRuns):]
}

func (h *History) elsewhere(k TaskKey) []entry {
	paths, _ := filepath.Glob(filepath.Join(h.store.dir, "history", "*.json"))
	for _, path := range paths {
		var file historyFile
		if k.Source == "" || decodeFile(path, &file) != nil || file.Source != k.Source {
			continue
		}
		if runs := h.ofTask(file, k.Task); len(runs) > 0 {
			return runs
		}
	}
	return nil
}

// forecast takes the peak for memory, because a median is below the real use in many runs,
// and the median for CPU and time.
func (h *History) forecast(runs []entry) Forecast {
	here := slices.DeleteFunc(slices.Clone(runs), func(e entry) bool { return !h.sameSize(e) })
	f := Forecast{Memory: peak(runs) * 3 / 2}
	if len(passed(here)) >= trusted {
		runs = here
		f = Forecast{Memory: peak(runs) * 11 / 10, Known: true}
	}
	if good := passed(runs); len(good) > 0 {
		runs = good
	}
	var cores, times []float64
	for _, e := range runs {
		if e.Duration > 0 {
			cores = append(cores, float64(e.CPUTime)/float64(e.Duration))
		}
		times = append(times, float64(e.Duration))
	}
	f.CPU, f.Duration = median(cores), time.Duration(median(times))
	return f
}

// sameSize allows 5% of memory, because a system update changes the total a little.
func (h *History) sameSize(e entry) bool {
	return e.Cores == h.size.Cores && max(e.Total-h.size.Memory, h.size.Memory-e.Total) <= h.size.Memory/20
}

func passed(runs []entry) []entry {
	return slices.DeleteFunc(slices.Clone(runs), func(e entry) bool { return e.Failed })
}

func peak(runs []entry) int64 {
	var most int64
	for _, e := range runs {
		most = max(most, e.Memory)
	}
	return most
}

func median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	slices.Sort(values)
	mid := len(values) / 2
	if len(values)%2 == 1 {
		return values[mid]
	}
	return (values[mid-1] + values[mid]) / 2
}
