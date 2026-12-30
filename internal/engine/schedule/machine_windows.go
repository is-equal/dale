package schedule

import (
	"fmt"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32           = windows.NewLazySystemDLL("kernel32.dll")
	globalMemoryStatus = kernel32.NewProc("GlobalMemoryStatusEx")
	createNotification = kernel32.NewProc("CreateMemoryResourceNotification")
	queryNotification  = kernel32.NewProc("QueryMemoryResourceNotification")
	getSystemTimes     = kernel32.NewProc("GetSystemTimes")
)

// memoryStatus is MEMORYSTATUSEX of the Windows API.
type memoryStatus struct {
	length, load                                  uint32
	totalPhys, availPhys, totalPage, availPage    uint64
	totalVirtual, availVirtual, availExtendedVirt uint64
}

type windowsMachine struct {
	now      func() time.Time
	low      uintptr // handle of the low memory notification; 0 if it failed
	pressure recent
	used     time.Duration // the CPU time of the last read
}

func NewMachine(now func() time.Time) Machine {
	low, _, _ := createNotification.Call(0) // 0 is LowMemoryResourceNotification
	return &windowsMachine{now: now, low: low}
}

func (w *windowsMachine) Read() (Snapshot, error) {
	m := Snapshot{Now: w.now(), Cores: float64(runtime.NumCPU())}
	status := memoryStatus{length: uint32(unsafe.Sizeof(memoryStatus{}))}
	if ok, _, err := globalMemoryStatus.Call(uintptr(unsafe.Pointer(&status))); ok == 0 {
		return m, fmt.Errorf("GlobalMemoryStatusEx: %w", err)
	}
	var low int32
	if w.low != 0 {
		// Without an answer, low stays 0, as on a computer with enough memory.
		_, _, _ = queryNotification.Call(w.low, uintptr(unsafe.Pointer(&low)))
	}
	m.Total, m.Free = int64(status.totalPhys), int64(status.availPhys)
	m.CPUTime = w.cpuTime() // Windows has no count of the threads that wait, so Demand stays 0
	m.Pressure = w.pressure.seen(m.Now, low != 0)
	return m, nil
}

func (w *windowsMachine) cpuTime() time.Duration {
	var idle, kernel, user windows.Filetime
	ok, _, _ := getSystemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user)))
	if ok == 0 {
		return w.used
	}
	// In steps of 100 ns, over all the cores.
	took := func(f windows.Filetime) time.Duration {
		return time.Duration(int64(f.HighDateTime)<<32|int64(f.LowDateTime)) * 100
	}
	// The kernel time includes the idle time. The three are not of the same moment, so the sum can go back a little.
	w.used = max(w.used, took(kernel)+took(user)-took(idle))
	return w.used
}
