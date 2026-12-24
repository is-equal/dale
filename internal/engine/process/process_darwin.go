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

// The file of dale, read when dale starts, because an upgrade can delete or replace it later.
var (
	ownPath, _ = os.Executable()
	ownFile, _ = os.Stat(ownPath)
)

// ownProgram says if the file at the path is still the one of this dale.
func ownProgram() (path string, same bool) {
	now, err := os.Stat(ownPath)
	same = err == nil && os.SameFile(ownFile, now) && ownFile.ModTime().Equal(now.ModTime())
	return ownPath, same
}

func processesOf(group int) ([]process, error) {
	infos, err := unix.SysctlKinfoProcSlice("kern.proc.pgrp", group)
	if err != nil {
		return nil, err
	}
	table := make([]process, 0, len(infos))
	for i := range infos {
		p := &infos[i].Proc
		table = append(table, process{
			pid: int(p.P_pid), ppid: int(infos[i].Eproc.Ppid), zombie: p.P_stat == zombieState,
			id: identity(fmt.Sprintf("%d:%d.%d", p.P_pid, p.P_starttime.Sec, p.P_starttime.Usec)),
		})
	}
	return table, nil
}

const (
	zombieState  = 5 // SZOMB, bsd/sys/proc.h
	callPIDUsage = 9 // PROC_INFO_CALL_PIDRUSAGE, bsd/sys/proc_info.h of XNU
)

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
