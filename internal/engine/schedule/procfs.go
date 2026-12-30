package schedule

// The Linux reader. It has no build tag, so that its tests run on every system.

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

type linuxMachine struct {
	root fs.FS
	now  func() time.Time
	cpus int
	// canUse tells whether dale can run on a CPU. A cpuset of a container, or taskset, leaves it only some.
	canUse func(cpu int) bool
	stall  []sample // total stall time, from PSI
	count  cpuCount
	used   time.Duration // the sum of what the counts grew
	full   bool          // the pressure latch
}

type sample struct {
	at    time.Time
	total float64 // microseconds
}

type cpuCount struct {
	source string // the cgroup, or empty for the whole computer
	used   time.Duration
}

func (l *linuxMachine) Read() (Snapshot, error) {
	info, err := l.fields("proc/meminfo")
	if err == nil && info["MemTotal:"] == 0 {
		err = errors.New("proc/meminfo has no MemTotal")
	}
	m := Snapshot{
		Now:   l.now(),
		Total: info["MemTotal:"] * 1024,
		Free:  info["MemAvailable:"] * 1024,
		Cores: float64(l.cpus),
	}
	limited := l.applyCgroups(&m)
	if err != nil {
		return m, err
	}
	m.CPUTime, m.Demand = l.cpu(limited)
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

// cpu gives the CPU time that the programs used, and how many threads of others want a core now. In a cgroup with a CPU
// limit, only the use of that cgroup counts, and it does not tell the second number.
func (l *linuxMachine) cpu(limited string) (used time.Duration, demand float64) {
	next := cpuCount{source: limited}
	if limited != "" {
		stat, _ := l.fields(path.Join(limited, "cpu.stat"))
		next.used = time.Duration(stat["usage_usec"]) * time.Microsecond
	} else {
		next.used, demand = l.host()
	}
	if next.used == 0 { // not readable now
		return l.used, demand
	}
	if next.source == l.count.source {
		l.used += max(0, next.used-l.count.used)
	}
	l.count = next
	return l.used, demand
}

// host reads /proc/stat, see proc_stat(5). If dale can use only some of the CPUs, only their lines count, and the number
// of threads, which is of the whole computer, says nothing about them.
func (l *linuxMachine) host() (used time.Duration, demand float64) {
	var all, ours time.Duration
	var cpus int
	for line := range strings.Lines(l.read("proc/stat")) {
		words := strings.Fields(line)
		if len(words) == 2 && words[0] == "procs_running" {
			n, _ := strconv.ParseFloat(words[1], 64)
			demand = max(0, n-1) // dale runs too, because it reads
		}
		if len(words) == 0 {
			continue
		}
		number, isCPU := strings.CutPrefix(words[0], "cpu")
		if !isCPU {
			continue
		}
		if number == "" {
			all = workOf(words[1:])
			continue
		}
		cpus++
		if n, err := strconv.Atoi(number); err == nil && l.canUse != nil && l.canUse(n) {
			ours += workOf(words[1:])
		}
	}
	if cpus > l.cpus {
		return ours, 0
	}
	return all, demand
}

// workOf adds the times of a CPU: user nice system idle iowait irq softirq steal. The guest times after them are
// already in user.
func workOf(times []string) (work time.Duration) {
	const tick = 10 * time.Millisecond // USER_HZ is 100 on all the processors that Go supports
	for i, word := range times[:min(len(times), 8)] {
		if i == 3 || i == 4 {
			continue
		}
		n, _ := strconv.ParseInt(word, 10, 64)
		work += time.Duration(n) * tick
	}
	return work
}

// underPressure starts when the 5 s average of PSI passes 10, and ends when the 5 s and the
// 30 s averages are below 5, as Buck2 does.
func (l *linuxMachine) underPressure(now time.Time) bool {
	line, _, _ := strings.Cut(l.read("proc/pressure/memory"), "\n")
	values := map[string]float64{}
	for word := range strings.FieldsSeq(line) {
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
	for _, v := range slices.Backward(l.stall) {
		if age := last.at.Sub(v.at); age >= window {
			return (last.total - v.total) / float64(age.Microseconds()) * 100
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
