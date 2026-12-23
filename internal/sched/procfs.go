package sched

// The Linux reader. It has no build tag, so that its tests run on every system.

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strconv"
	"strings"
	"time"
)

type linuxMachine struct {
	root  fs.FS
	now   func() time.Time
	cpus  int
	stall []sample // total stall time, from PSI
	cpu   cpuSample
	full  bool // the pressure latch
}

type sample struct {
	at    time.Time
	total float64 // microseconds
}

type cpuSample struct {
	source      string
	at          time.Time
	busy, total float64
}

func (l *linuxMachine) Read() (Snapshot, error) {
	info, err := l.fields("proc/meminfo")
	if err != nil {
		return Snapshot{}, err
	}
	if info["MemTotal:"] == 0 {
		return Snapshot{}, errors.New("proc/meminfo has no MemTotal")
	}
	m := Snapshot{
		Now:   l.now(),
		Total: info["MemTotal:"] * 1024,
		Free:  info["MemAvailable:"] * 1024,
		Cores: float64(l.cpus),
	}
	limited := l.applyCgroups(&m)
	m.BusyCPU = l.busyCPU(m.Now, limited, m.Cores)
	m.Pressure = l.underPressure(m.Now)
	return m, nil
}

// applyCgroups lowers the memory and the cores to the limits of the cgroup and of its
// parents. It returns the cgroup that limits the CPU.
func (l *linuxMachine) applyCgroups(m *Snapshot) (limited string) {
	for dir := l.cgroup(); ; dir = path.Dir(dir) {
		at := path.Join("sys/fs/cgroup", dir)
		if limit, ok := l.number(path.Join(at, "memory.max")); ok {
			used, _ := l.number(path.Join(at, "memory.current"))
			stat, _ := l.fields(path.Join(at, "memory.stat"))
			m.Total = min(m.Total, limit)
			m.Free = min(m.Free, max(0, limit-used+stat["inactive_file"]))
		}
		quota := strings.Fields(l.read(path.Join(at, "cpu.max")))
		if len(quota) == 2 {
			q, qErr := strconv.ParseFloat(quota[0], 64) // "max" means no limit
			period, pErr := strconv.ParseFloat(quota[1], 64)
			if qErr == nil && pErr == nil && period > 0 && q/period < m.Cores {
				m.Cores, limited = q/period, at
			}
		}
		if dir == "/" {
			return limited
		}
	}
}

func (l *linuxMachine) cgroup() string {
	for line := range strings.Lines(l.read("proc/self/cgroup")) {
		if dir, ok := strings.CutPrefix(strings.TrimSpace(line), "0::"); ok {
			return path.Clean("/" + dir)
		}
	}
	return "/"
}

// busyCPU gives the cores in use since the last read. In a cgroup with a CPU limit, only the
// use of that cgroup counts.
func (l *linuxMachine) busyCPU(now time.Time, limited string, cores float64) float64 {
	next := cpuSample{source: limited, at: now}
	if limited != "" {
		stat, _ := l.fields(path.Join(limited, "cpu.stat"))
		next.busy = float64(stat["usage_usec"])
	} else {
		next.busy, next.total = l.hostTicks()
	}
	last := l.cpu
	l.cpu = next
	if last.at.IsZero() || last.source != next.source {
		return 0
	}
	span := next.total - last.total
	if limited != "" {
		span, cores = float64(now.Sub(last.at).Microseconds()), 1
	}
	if span <= 0 {
		return 0
	}
	return max(0, (next.busy-last.busy)/span*cores)
}

func (l *linuxMachine) hostTicks() (busy, total float64) {
	line, _, _ := strings.Cut(l.read("proc/stat"), "\n")
	words := strings.Fields(line)
	if len(words) < 6 || words[0] != "cpu" {
		return 0, 0
	}
	// user nice system idle iowait irq softirq steal; the guest times are already in user.
	for i, word := range words[1:min(len(words), 9)] {
		n, _ := strconv.ParseFloat(word, 64)
		total += n
		if i != 3 && i != 4 {
			busy += n
		}
	}
	return busy, total
}

// underPressure starts when the 5 s average of PSI passes 10, and ends when the 5 s and the
// 30 s averages are below 5, as Buck2 does.
func (l *linuxMachine) underPressure(now time.Time) bool {
	line, _, _ := strings.Cut(l.read("proc/pressure/memory"), "\n")
	values := map[string]float64{}
	for _, word := range strings.Fields(line) {
		name, text, _ := strings.Cut(word, "=")
		values[name], _ = strconv.ParseFloat(text, 64)
	}
	l.stall = append(l.stall, sample{now, values["total"]})
	for len(l.stall) > 1 && now.Sub(l.stall[1].at) >= 30*time.Second {
		l.stall = l.stall[1:]
	}
	short := l.average(5*time.Second, values["avg10"])
	if l.full {
		l.full = short >= 5 || l.average(30*time.Second, values["avg10"]) >= 5
	} else {
		l.full = short > 10
	}
	return l.full
}

// average gives the percent of stalled time over the window, because PSI has no 5 s average.
func (l *linuxMachine) average(window time.Duration, fallback float64) float64 {
	last := l.stall[len(l.stall)-1]
	for i := len(l.stall) - 1; i >= 0; i-- {
		if age := last.at.Sub(l.stall[i].at); age >= window {
			return (last.total - l.stall[i].total) / float64(age.Microseconds()) * 100
		}
	}
	return fallback
}

func (l *linuxMachine) read(name string) string {
	data, err := fs.ReadFile(l.root, name)
	if err != nil {
		return ""
	}
	return string(data)
}

func (l *linuxMachine) number(name string) (int64, bool) {
	n, err := strconv.ParseInt(strings.TrimSpace(l.read(name)), 10, 64)
	return n, err == nil
}

// fields reads lines of a name and a number.
func (l *linuxMachine) fields(name string) (map[string]int64, error) {
	data, err := fs.ReadFile(l.root, name)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	values := map[string]int64{}
	for line := range strings.Lines(string(data)) {
		if words := strings.Fields(line); len(words) >= 2 {
			values[words[0]], _ = strconv.ParseInt(words[1], 10, 64)
		}
	}
	return values, nil
}
