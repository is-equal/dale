package proc

import (
	"bytes"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// Linux gives an orphan to the nearest process above that asks for it.
const adopts = true

func adoptOrphans() error { return unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0) }

const maxrssUnit = 1024

// brand is a second mark, for a program that throws its environment away. It is the limit of the
// time of a realtime program, RLIMIT_RTTIME: dale sets a value of thousands of years, every program
// inherits it, and /proc shows it. The soft limit is the brand less the number of the program. An
// inner dale changes only that one, so the hard limit still has the brand of the outer dale. 0 is no
// brand.
type brand uint64

const (
	realtimeLimit = 15
	realtimeName  = "Max realtime timeout"
	highestBrand  = 1 << 62
	brands        = 1 << 30
	brandNumbers  = 1 << 24
)

func takeBrand() brand {
	var limit unix.Rlimit
	if err := unix.Getrlimit(realtimeLimit, &limit); err != nil || limit.Max < highestBrand/2 {
		return 0
	}
	highest := min(limit.Max, highestBrand)
	b := brand(highest - brandNumbers*(1+rand.Uint64N(brands)))
	if limit.Max > highestBrand {
		limit.Max = uint64(b)
	}
	limit.Cur = uint64(b)
	if err := unix.Setrlimit(realtimeLimit, &limit); err != nil {
		return 0
	}
	return b
}

// putOn gives the number to the next program that dale starts.
func (b brand) putOn(number int) {
	var limit unix.Rlimit
	if b == 0 || unix.Getrlimit(realtimeLimit, &limit) != nil {
		return
	}
	limit.Cur = uint64(b) - uint64(number)%brandNumbers
	_ = unix.Setrlimit(realtimeLimit, &limit)
}

func (b brand) numberOn(pid int) (int, bool) {
	if b == 0 {
		return 0, false
	}
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/limits")
	if err != nil {
		return 0, false
	}
	_, rest, _ := strings.Cut(string(raw), realtimeName)
	line, _, _ := strings.Cut(rest, "\n")
	for field := range strings.FieldsSeq(line) {
		limit, err := strconv.ParseUint(field, 10, 64)
		if err == nil && limit <= uint64(b) && uint64(b)-limit < brandNumbers {
			return int(uint64(b) - limit), true
		}
	}
	return 0, false
}

// tickRate is USER_HZ. It is 100 on every system that Go supports.
const tickRate = 100

// pidBits is enough for the highest pid that Linux gives, 2^22.
const pidBits = 22

// The id joins the start time and the pid, because Linux gives a pid again.
func makeID(started uint64, pid int) uint64 { return started<<pidBits | uint64(pid) }

func startedBefore(a, b uint64) bool { return a>>pidBits < b>>pidBits }

// The places in /proc/<pid>/stat after the name, from proc(5).
const (
	stateField   = 0
	parentField  = 1
	userField    = 11
	systemField  = 12
	threadsField = 17
	startedField = 19
)

// readStat gives the name and the fields after it. The name can have spaces and parentheses.
func readStat(pid int) (string, []string, error) {
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return "", nil, err
	}
	opening, closing := bytes.IndexByte(raw, '('), bytes.LastIndexByte(raw, ')')
	if opening < 0 || closing < opening {
		return "", nil, unix.ESRCH
	}
	fields := strings.Fields(string(raw[closing+1:]))
	if len(fields) <= startedField {
		return "", nil, unix.ESRCH
	}
	return string(raw[opening+1 : closing]), fields, nil
}

func identify(pid int) (process, error) {
	name, fields, err := readStat(pid)
	if err != nil {
		return process{}, err
	}
	parent, err := strconv.Atoi(fields[parentField])
	if err != nil {
		return process{}, err
	}
	started, err := strconv.ParseUint(fields[startedField], 10, 64)
	if err != nil {
		return process{}, err
	}
	// If only the first thread ended, the process looks like a zombie, but its other threads run.
	zombie := fields[stateField] == "X" || fields[stateField] == "Z" && fields[threadsField] <= "1"
	return process{pid: pid, ppid: parent, id: makeID(started, pid), zombie: zombie, name: name}, nil
}

func processes() ([]process, error) {
	folder, err := os.Open("/proc")
	if err != nil {
		return nil, err
	}
	defer folder.Close()
	names, err := folder.Readdirnames(-1)
	if err != nil {
		return nil, err
	}
	var table []process
	ids := map[int]uint64{}
	for _, name := range names {
		pid, err := strconv.Atoi(name)
		if err != nil {
			continue
		}
		p, err := identify(pid)
		if err != nil {
			continue
		}
		table = append(table, p)
		ids[pid] = p.id
	}
	for i := range table {
		table[i].parentID = ids[table[i].ppid]
	}
	return table, nil
}

func markOf(pid int) string {
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/environ")
	if err != nil {
		return ""
	}
	for line := range strings.SplitSeq(string(raw), "\x00") {
		if mark, ok := strings.CutPrefix(line, markName+"="); ok {
			return mark
		}
	}
	return ""
}

func usageOf(pid int) (memory uint64, cpu time.Duration) {
	_, fields, err := readStat(pid)
	if err != nil {
		return 0, 0
	}
	user, _ := strconv.ParseUint(fields[userField], 10, 64)
	system, _ := strconv.ParseUint(fields[systemField], 10, 64)
	return sharedMemory(pid), time.Duration(user+system) * time.Second / tickRate
}

// sharedMemory divides a page by the number of processes that use it, so that a sum counts it once.
func sharedMemory(pid int) uint64 {
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/smaps_rollup")
	if err != nil {
		return 0
	}
	for line := range strings.Lines(string(raw)) {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[0] != "Pss:" {
			continue
		}
		kilobytes, _ := strconv.ParseUint(fields[1], 10, 64)
		return kilobytes * 1024
	}
	return 0
}

// forkWatch does nothing on Linux, because an orphan becomes a child of dale.
type forkWatch struct{}

func watchForks(*watcher) (*forkWatch, error) { return &forkWatch{}, nil }

func (*forkWatch) add(int) {}

func (*forkWatch) close() {}
