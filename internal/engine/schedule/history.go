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
	"sync"
	"time"
)

const (
	keptRuns = 20
	keptFor  = 90 * 24 * time.Hour
	// trusted is the number of runs that make a task known. A failed run does not count,
	// because it can stop long before the peak.
	trusted = 3
	// writeEvery is what a dale killed by force loses: the runs that ended in this time after a write.
	writeEvery = 5 * time.Second
)

// Project names a tasks.dale.
type Project struct {
	Folder string // only its hash is stored
	Source string // a hash of the file, to find the same one in another folder
}

// TaskKey names what was run. Nothing else of a task goes to disk.
type TaskKey struct {
	Task string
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

// History has the runs of one project. It keeps the new ones in memory, and writes them together.
type History struct {
	store   *Store
	project Project
	size    MachineSize
	now     func() time.Time

	mu      sync.Mutex
	pending []newRun
	written time.Time // the last write, or the start
}

type newRun struct {
	key string
	entry
}

func (s *Store) History(project Project, size MachineSize, now func() time.Time) *History {
	return &History{store: s, project: project, size: size, now: now, written: now()}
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

func (h *History) path() string {
	sum := sha256.Sum256([]byte(h.project.Folder))
	return filepath.Join(h.store.dir, "history", hex.EncodeToString(sum[:16])+".json")
}

// Record adds a run. It goes to disk now if the last write is old, or else with the next one or with Write.
func (h *History) Record(k TaskKey, r PastRun) error {
	now := h.now()
	h.mu.Lock()
	h.pending = append(h.pending, newRun{
		runsKey(k), entry{now, r.Memory, r.CPUTime, r.Duration, r.Failed, h.size.Cores, h.size.Memory},
	})
	early := now.Sub(h.written) < writeEvery
	h.mu.Unlock()
	if early {
		return nil
	}
	return h.Write()
}

// Write adds the runs that are only in memory to the file. It reads the file again, because another dale
// can have written to it.
func (h *History) Write() error {
	h.mu.Lock()
	added := h.pending
	h.pending, h.written = nil, h.now()
	h.mu.Unlock()
	if len(added) == 0 {
		return nil
	}
	err := h.store.locked(func() error {
		var file historyFile
		if err := decodeFile(h.path(), &file); errors.Is(err, errNewer) {
			return nil
		} else if err != nil || file.Runs == nil {
			file = historyFile{Runs: map[string][]entry{}}
		}
		file.Version, file.Source = version, h.project.Source
		for key, runs := range file.Runs {
			if file.Runs[key] = h.recent(runs); len(file.Runs[key]) == 0 {
				delete(file.Runs, key)
			}
		}
		for _, one := range added {
			file.add(one)
		}
		h.removeOld()
		return replace(h.path(), file)
	})
	if err != nil {
		return fmt.Errorf("write the history: %w", err)
	}
	return nil
}

// add leaves out a failed run that did not need more memory than the others.
func (f *historyFile) add(one newRun) {
	runs := f.Runs[one.key]
	if one.Failed && len(runs) > 0 && one.Memory <= peak(runs) {
		return
	}
	runs = append(runs, one.entry)
	f.Runs[one.key] = runs[max(0, len(runs)-keptRuns):]
}

// isHistoryName tells whether path or replace gave the name. A dale killed by force leaves the second form.
func isHistoryName(name string) bool {
	if hash, ok := strings.CutSuffix(name, ".json"); ok {
		return len(hash) == 32 && isOf(hash, "0123456789abcdef")
	}
	number, ok := strings.CutPrefix(name, "new-")
	return ok && isOf(number, "0123456789")
}

func (h *History) removeOld() {
	dir := filepath.Join(h.store.dir, "history")
	entries, _ := written(dir, isHistoryName)
	for _, e := range entries {
		if info, err := e.Info(); err == nil && h.now().Sub(info.ModTime()) > keptFor {
			_ = os.Remove(filepath.Join(dir, e.Name())) // the next call tries again
		}
	}
}

func (h *History) recent(runs []entry) []entry {
	return slices.DeleteFunc(runs, func(e entry) bool { return h.now().Sub(e.At) > keptFor })
}

// Forecasts gives one forecast for each task, in the same order. It looks for the runs of these choices,
// then of the task, then of the same file in another folder. It takes all the tasks of a call together,
// because each call reads the files. A history that cannot be read counts as none.
func (h *History) Forecasts(tasks []TaskKey) []Forecast {
	found := make([]Forecast, len(tasks))
	// The lock keeps readers away from the rename of a writer, which Windows refuses. Without it, no task has a forecast.
	_ = h.store.locked(func() error {
		var file historyFile
		if decodeFile(h.path(), &file) != nil {
			file = historyFile{}
		}
		var without []int
		for i, k := range tasks {
			runs := h.recent(slices.Clone(file.Runs[runsKey(k)]))
			if len(runs) == 0 {
				runs = h.ofTask(file, k.Task)
			}
			if len(runs) == 0 {
				without = append(without, i)
				continue
			}
			found[i] = h.forecast(runs)
		}
		h.guess(tasks, without, found)
		return nil
	})
	return found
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

// guess gives the tasks in without a forecast from the same file in another folder.
func (h *History) guess(tasks []TaskKey, without []int, found []Forecast) {
	if h.project.Source == "" {
		return
	}
	paths, _ := filepath.Glob(filepath.Join(h.store.dir, "history", "*.json"))
	for _, path := range paths {
		if len(without) == 0 {
			return
		}
		var file historyFile
		if decodeFile(path, &file) != nil || file.Source != h.project.Source {
			continue
		}
		without = slices.DeleteFunc(without, func(i int) bool {
			runs := h.ofTask(file, tasks[i].Task)
			if len(runs) == 0 {
				return false
			}
			found[i] = h.forecast(runs)
			found[i].Known, found[i].Memory = false, peak(runs)*3/2
			return true
		})
	}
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
