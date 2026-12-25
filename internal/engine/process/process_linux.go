package process

import (
	"bytes"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	maxrssUnit = 1024
	tickRate   = 100 // USER_HZ, on every system that Go supports
)

// ownPath is always this dale, also after an upgrade deletes or replaces its file.
const ownPath = "/proc/self/exe"

// The places in /proc/<pid>/stat after the name, from proc(5).
const (
	stateField   = 0
	parentField  = 1
	groupField   = 2
	userField    = 11 // then system, and both again for the children that ended
	threadsField = 17
	startedField = 19
)

// readStat gives the fields after the name, which can have spaces and parentheses.
func readStat(pid int) []string {
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return nil
	}
	fields := strings.Fields(string(raw[bytes.LastIndexByte(raw, ')')+1:]))
	if len(fields) <= startedField {
		return nil
	}
	return fields
}

// isStopped does not count the stop of a debugger, which is "t", because strace makes one at each call.
func isStopped(pid int) bool {
	fields := readStat(pid)
	return fields != nil && fields[stateField] == "T"
}

// listLimit is for a computer that starts programs all the time, where each list has a new name.
const listLimit = 10

// processesOf lists again until no name is new. A program that starts another one and ends between the list and
// its own stat is not there, and the other one is not in that list either.
func processesOf(group int) ([]process, error) {
	var table []process
	seen := map[string]bool{}
	for range listLimit {
		names, err := namesInProc()
		if err != nil {
			return nil, err
		}
		before := len(seen)
		for _, name := range names {
			if seen[name] {
				continue
			}
			seen[name] = true
			if p, ok := memberOf(group, name); ok {
				table = append(table, p)
			}
		}
		if len(seen) == before {
			break
		}
	}
	return table, nil
}

// glanceOf has nothing cheaper here: the second list of processesOf reads only names.
func glanceOf(group int) ([]process, error) { return processesOf(group) }

func namesInProc() ([]string, error) {
	folder, err := os.Open("/proc")
	if err != nil {
		return nil, err
	}
	defer folder.Close()
	return folder.Readdirnames(-1)
}

func memberOf(group int, name string) (p process, ok bool) {
	pid, err := strconv.Atoi(name)
	if err != nil {
		return process{}, false
	}
	fields := readStat(pid)
	if fields == nil || fields[groupField] != strconv.Itoa(group) {
		return process{}, false
	}
	parent, _ := strconv.Atoi(fields[parentField])
	// If only the first thread ended, the process looks like a zombie, but its other threads run.
	zombie := fields[stateField] == "X" || fields[stateField] == "Z" && fields[threadsField] <= "1"
	return process{pid: pid, ppid: parent, id: identity(name + ":" + fields[startedField]), zombie: zombie}, true
}

func usageOf(pid int) (memory uint64, cpu time.Duration) {
	fields := readStat(pid)
	if fields == nil {
		return 0, 0
	}
	var ticks int64
	for _, field := range fields[userField : userField+4] {
		n, _ := strconv.ParseInt(field, 10, 64)
		ticks += n
	}
	return sharedMemory(pid), time.Duration(ticks) * time.Second / tickRate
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
