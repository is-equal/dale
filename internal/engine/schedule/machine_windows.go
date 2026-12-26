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
	now          func() time.Time
	low          uintptr // handle of the low memory notification; 0 if it failed
	pressure     recent
	idle, worked uint64 // of the last read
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
	m.BusyCPU = w.busyCPU()
	m.Pressure = w.pressure.seen(m.Now, low != 0)
	return m, nil
}

func (w *windowsMachine) busyCPU() float64 {
	var idle, kernel, user windows.Filetime
	ok, _, _ := getSystemTimes.Call(uintptr(unsafe.Pointer(&idle)), uintptr(unsafe.Pointer(&kernel)), uintptr(unsafe.Pointer(&user)))
	if ok == 0 {
		return 0
	}
	ticks := func(f windows.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }
	// The kernel time includes the idle time.
	nowIdle, nowWorked := ticks(idle), ticks(kernel)+ticks(user)
	dIdle, dWorked := nowIdle-w.idle, nowWorked-w.worked
	first := w.worked == 0
	w.idle, w.worked = nowIdle, nowWorked
	if first || dWorked == 0 || dIdle > dWorked {
		return 0
	}
	return float64(dWorked-dIdle) / float64(dWorked) * float64(runtime.NumCPU())
}
