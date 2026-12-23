package proc

import (
	"bytes"
	"encoding/binary"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// macOS gives an orphan to launchd, and never to dale.
const adopts = false

func adoptOrphans() error { return nil }

const maxrssUnit = 1

// brand is for Linux. macOS shows no limit of another process.
type brand uint64

func takeBrand() brand { return 0 }

func (brand) putOn(int) {}

func (brand) numberOn(int) (int, bool) { return 0, false }

// The numbers of the call proc_info, from bsd/sys/proc_info.h and bsd/kern/proc_info.c of XNU.
const (
	callListPIDs     = 1
	callPIDInfo      = 2
	callPIDUsage     = 9
	listByParent     = 6
	uniqueIdentifier = 17
	alsoZombies      = 1
	zombieState      = 5 // SZOMB, bsd/sys/proc.h
)

// identifiers is struct proc_uniqidentifierinfo. An orphan keeps the id of its parent only until it
// calls exec: then the id is the one of launchd. The version of the parent at the fork never changes,
// so a daemon still says who started it.
type identifiers struct {
	uuid                   [16]byte
	id, parentID           uint64
	version, parentVersion int32
	reserved               [2]uint64
}

func procInfo(call, pid, flavor, arg int, buffer unsafe.Pointer, size uintptr) (int, error) {
	n, _, errno := syscall.Syscall6(syscall.SYS_PROC_INFO, uintptr(call), uintptr(pid), uintptr(flavor), uintptr(arg), uintptr(buffer), size)
	if errno != 0 {
		return 0, errno
	}
	return int(n), nil
}

func identify(pid int) (process, error) {
	var ids identifiers
	n, err := procInfo(callPIDInfo, pid, uniqueIdentifier, alsoZombies, unsafe.Pointer(&ids), unsafe.Sizeof(ids))
	if err != nil {
		return process{}, err
	}
	if n != int(unsafe.Sizeof(ids)) {
		return process{}, unix.ESRCH
	}
	return process{
		pid: pid, id: ids.id, parentID: ids.parentID,
		version: uint64(uint32(ids.version)), parentVersion: uint64(uint32(ids.parentVersion)),
	}, nil
}

// startedBefore works because the system counts the ids up.
func startedBefore(a, b uint64) bool { return a < b }

func processes() ([]process, error) {
	infos, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil, err
	}
	table := make([]process, 0, len(infos))
	for i := range infos {
		p, err := identify(int(infos[i].Proc.P_pid))
		if err != nil {
			continue
		}
		p.ppid = int(infos[i].Eproc.Ppid)
		p.zombie = infos[i].Proc.P_stat == zombieState
		p.name = unix.ByteSliceToString(infos[i].Proc.P_comm[:])
		table = append(table, p)
	}
	return table, nil
}

// markOf is empty for the programs of Apple, for example /bin/sleep, because macOS hides their
// environment. The id and the version of the parent find those.
func markOf(pid int) string {
	raw, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil || len(raw) < 4 {
		return ""
	}
	return markInArguments(raw)
}

// markInArguments reads the number of arguments, the path, some zeros, the arguments and the
// environment. An argument that looks like the mark does not count.
func markInArguments(raw []byte) string {
	arguments := int(binary.LittleEndian.Uint32(raw))
	_, rest, _ := bytes.Cut(raw[4:], []byte{0})
	rest = bytes.TrimLeft(rest, "\x00")
	for i, text := range strings.Split(string(rest), "\x00") {
		if i < arguments {
			continue
		}
		if mark, ok := strings.CutPrefix(text, markName+"="); ok {
			return mark
		}
	}
	return ""
}

// resourceUsage is struct rusage_info_v0, from bsd/sys/resource.h.
type resourceUsage struct {
	uuid                             [16]byte
	user, system                     uint64 // in ticks
	idleWakeups, interrupts, pageins uint64
	wired, resident, footprint       uint64
	started, exited                  uint64
}

var tickRate = sync.OnceValue(func() uint64 {
	rate, err := unix.SysctlUint32("hw.tbfrequency")
	if err != nil || rate == 0 {
		return uint64(time.Second)
	}
	return uint64(rate)
})

func usageOf(pid int) (memory uint64, cpu time.Duration) {
	var u resourceUsage
	// This call has no size: the flavor 0 says it.
	if _, err := procInfo(callPIDUsage, pid, 0, 0, unsafe.Pointer(&u), 0); err != nil {
		return 0, 0
	}
	seconds := float64(u.user+u.system) / float64(tickRate())
	return u.footprint, time.Duration(seconds * float64(time.Second))
}

func childrenOf(pid int) []int {
	pids := make([]int32, 1024)
	n, err := procInfo(callListPIDs, listByParent, pid, 0, unsafe.Pointer(&pids[0]), uintptr(len(pids)*4))
	if err != nil {
		return nil
	}
	children := make([]int, 0, n/4)
	for _, child := range pids[:n/4] {
		children = append(children, int(child))
	}
	return children
}
