package process

import (
	"fmt"
	"os"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

const maxrssUnit = 1

var ownPath, _ = os.Executable()

// isOwnFile tells whether the file of dale is still the one that the guardian came from. An update replaces it or writes
// over it.
func (g *guardian) isOwnFile() bool {
	now, err := os.Stat(ownPath)
	return err == nil && g.file != nil && os.SameFile(g.file, now) &&
		now.ModTime().Equal(g.file.ModTime()) && now.Size() == g.file.Size()
}

// listLimit is for a group that starts programs all the time, where each list has a new one.
const listLimit = 10

// processesOf lists again until no program is new. macOS notes the pids first and reads each program after, so a
// program that starts another one and ends in that time is not there, and the other one is not in that list either.
// The signal 0 does not have this problem, so a list without a living program is right only if it finds none too.
func processesOf(group int) ([]process, error) {
	var table []process
	seen := map[identity]bool{}
	isAlive := false
	for range listLimit {
		listed, err := glanceOf(group)
		if err != nil {
			return nil, err
		}
		before := len(seen)
		for _, p := range listed {
			if seen[p.id] {
				continue
			}
			seen[p.id] = true
			table = append(table, p)
			isAlive = isAlive || !p.zombie
		}
		if len(seen) == before && (isAlive || unix.Kill(-group, 0) != nil) {
			break
		}
	}
	//lint:ignore nilerr the error of kill only says that the group is gone
	return table, nil
}

// glanceOf lists once, for a measure that comes again soon. It costs half, and can miss a program.
func glanceOf(group int) ([]process, error) {
	infos, err := unix.SysctlKinfoProcSlice("kern.proc.pgrp", group)
	if err != nil {
		return nil, err
	}
	table := make([]process, 0, len(infos))
	for i := range infos {
		p := &infos[i].Proc
		table = append(table, process{
			pid: int(p.P_pid), ppid: int(infos[i].Eproc.Ppid), zombie: p.P_stat == zombieState,
			id:      identity(fmt.Sprintf("%d:%d.%d", p.P_pid, p.P_starttime.Sec, p.P_starttime.Usec)),
			started: time.Unix(p.P_starttime.Sec, int64(p.P_starttime.Usec)*1000),
		})
	}
	return table, nil
}

func isStopped(pid int) bool {
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	return err == nil && info.Proc.P_stat == stoppedState
}

const (
	stoppedState = 4 // SSTOP, bsd/sys/proc.h
	zombieState  = 5 // SZOMB
	leadsSession = 2 // EPROC_SLEADER, bsd/sys/sysctl.h

	// From bsd/sys/proc_info.h of XNU.
	callPIDInfo   = 2  // PROC_INFO_CALL_PIDINFO
	callPIDUsage  = 9  // PROC_INFO_CALL_PIDRUSAGE
	uniqueNumbers = 17 // PROC_PIDUNIQIDENTIFIERINFO
)

// numbersOf gives the number of a process and that of the process that started it, or 0. The system counts up
// and never gives a number again. The number of the parent stays after the parent ends, but its pid becomes 1.
func numbersOf(pid int) (own, parent uint64) {
	// struct proc_uniqidentifierinfo
	var u struct {
		uuid        [16]byte
		own, parent uint64
		others      [3]uint64
	}
	_, _, errno := syscall.Syscall6(syscall.SYS_PROC_INFO, callPIDInfo, uintptr(pid), uniqueNumbers, 0, uintptr(unsafe.Pointer(&u)), unsafe.Sizeof(u))
	if errno != 0 {
		return 0, 0
	}
	return u.own, u.parent
}

// resourceUsage is struct rusage_info_v1, from bsd/sys/resource.h. The times are in ticks.
type resourceUsage struct {
	uuid                             [16]byte
	user, system                     uint64
	idleWakeups, interrupts, pageins uint64
	wired, resident, footprint       uint64
	started, exited                  uint64
	childUser, childSystem           uint64
	childOther                       [4]uint64
}

var tickRate = sync.OnceValue(func() uint64 {
	rate, err := unix.SysctlUint32("hw.tbfrequency")
	if err != nil || rate == 0 {
		return uint64(time.Second)
	}
	return uint64(rate)
})

// usageOf counts the CPU time of the children that ended too.
func usageOf(pid int) (memory uint64, cpu time.Duration) {
	var u resourceUsage
	const version = 1
	_, _, errno := syscall.Syscall6(syscall.SYS_PROC_INFO, callPIDUsage, uintptr(pid), version, 0, uintptr(unsafe.Pointer(&u)), 0)
	if errno != 0 {
		return 0, 0
	}
	seconds := float64(u.user+u.system+u.childUser+u.childSystem) / float64(tickRate())
	return u.footprint, time.Duration(seconds * float64(time.Second))
}
