package schedule

import (
	"encoding/binary"
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// macOS gives the CPU of the machine only through these functions of its library. This is how
// golang.org/x/sys calls the library without cgo; machine_darwin.s has the other half.

//go:cgo_import_dynamic libc_mach_host_self mach_host_self "/usr/lib/libSystem.B.dylib"
//go:cgo_import_dynamic libc_host_statistics host_statistics "/usr/lib/libSystem.B.dylib"

//go:linkname syscall_syscall6 syscall.syscall6
func syscall_syscall6(fn, a1, a2, a3, a4, a5, a6 uintptr) (r1, r2 uintptr, err syscall.Errno)

var hostSelfAddress, hostStatisticsAddress uintptr

// The flavors of host_statistics, mach/host_info.h.
const (
	hostLoadInfo    = 1
	hostCPULoadInfo = 3
)

// cpuTicks is struct host_cpu_load_info, in steps of 10 ms. The counters start again at 0 after some weeks.
type cpuTicks struct{ user, system, idle, nice uint32 }

// hostLoad is struct host_load_info: the averages of 5, 30 and 60 s, in thousandths.
type hostLoad struct{ threads, free [3]int32 }

// criticalLevel is DISPATCH_MEMORYPRESSURE_CRITICAL, dispatch/source.h. The level below it, a warning, can
// last for hours on a computer that works well.
const criticalLevel = 4

type darwinMachine struct {
	now      func() time.Time
	pressure recent
	host     uintptr
	last     cpuTicks
	used     time.Duration // the sum of what the counters grew until usedAt
	usedAt   time.Time
}

func NewMachine(now func() time.Time) Machine {
	// Once, because each call takes one more reference to the port.
	host, _, _ := syscall_syscall6(hostSelfAddress, 0, 0, 0, 0, 0, 0)
	return &darwinMachine{now: now, host: host}
}

func (d *darwinMachine) Read() (Snapshot, error) {
	m := Snapshot{Now: d.now(), Cores: float64(runtime.NumCPU())}
	total, err := unix.SysctlUint64("hw.memsize")
	if err != nil {
		return m, fmt.Errorf("read hw.memsize: %w", err)
	}
	// Not os.Getpagesize: under Rosetta it is 4 times smaller than the pages that are counted.
	pageSize, err := counter("vm.pagesize")
	if err != nil {
		return m, err
	}
	// Free pages alone look like a full computer: the system can drop file and purgeable pages.
	var pages uint64
	for _, name := range []string{"vm.page_free_count", "vm.page_pageable_external_count", "vm.page_purgeable_count"} {
		n, err := counter(name)
		if err != nil {
			return m, err
		}
		pages += n
	}
	level, err := unix.SysctlUint32("kern.memorystatus_vm_pressure_level")
	if err != nil {
		return m, fmt.Errorf("read the memory pressure: %w", err)
	}
	m.Total, m.Free = int64(total), int64(min(pages*pageSize, total))
	d.addCPU(m.Now)
	m.CPUTime, m.CPUAt, m.Demand = d.used, d.usedAt, d.demand()
	m.Pressure = d.pressure.seen(m.Now, level == criticalLevel)
	return m, nil
}

func (d *darwinMachine) addCPU(now time.Time) {
	var next cpuTicks
	size := uint32(unsafe.Sizeof(next) / 4)
	failed, _, _ := syscall_syscall6(hostStatisticsAddress, d.host, hostCPULoadInfo, uintptr(unsafe.Pointer(&next)), uintptr(unsafe.Pointer(&size)), 0, 0)
	if failed == 0 {
		d.add(next, now)
	}
}

// add keeps the time of the last count that changed: macOS answers about 10 of these questions in a second for the
// whole computer, and repeats the last answer to the others.
func (d *darwinMachine) add(next cpuTicks, now time.Time) {
	last := d.last
	if next == last {
		return
	}
	ticks := int64(next.user-last.user) + int64(next.system-last.system) + int64(next.nice-last.nice)
	d.last, d.used, d.usedAt = next, d.used+time.Duration(ticks)*10*time.Millisecond, now
}

// demand is an average of 5 s, the shortest that macOS has.
func (d *darwinMachine) demand() float64 {
	var load hostLoad
	size := uint32(unsafe.Sizeof(load) / 4)
	failed, _, _ := syscall_syscall6(hostStatisticsAddress, d.host, hostLoadInfo, uintptr(unsafe.Pointer(&load)), uintptr(unsafe.Pointer(&size)), 0, 0)
	if failed != 0 {
		return 0
	}
	return float64(load.threads[0]) / 1000
}

// counter reads a number of 4 or 8 bytes: the page counts do not all have one size.
func counter(name string) (uint64, error) {
	raw, err := unix.SysctlRaw(name)
	switch {
	case err != nil:
		return 0, fmt.Errorf("read %s: %w", name, err)
	case len(raw) == 4:
		return uint64(binary.LittleEndian.Uint32(raw)), nil
	case len(raw) == 8:
		return binary.LittleEndian.Uint64(raw), nil
	}
	return 0, fmt.Errorf("read %s: %d bytes", name, len(raw))
}
