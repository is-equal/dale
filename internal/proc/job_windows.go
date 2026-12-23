package proc

import (
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var getProcessMemoryInfo = windows.NewLazySystemDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo")

// job holds a program and all that it starts. A program cannot leave it, because the job does not
// allow a breakaway. When the last handle closes, also because dale died, Windows ends all of them.
type job struct {
	handle windows.Handle

	mu     sync.Mutex
	closed bool
	last   Usage
}

func newJob() (*job, error) {
	handle, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(handle, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
	if err != nil {
		windows.CloseHandle(handle)
		return nil, err
	}
	return &job{handle: handle}, nil
}

func (j *job) close() {
	j.mu.Lock()
	defer j.mu.Unlock()
	if !j.closed {
		j.closed = true
		windows.CloseHandle(j.handle)
	}
}

// terminate does nothing after close, because Windows gives a handle again.
func (j *job) terminate() {
	j.mu.Lock()
	defer j.mu.Unlock()
	if !j.closed {
		_ = windows.TerminateJobObject(j.handle, 1)
	}
}

// accounting is JOBOBJECT_BASIC_ACCOUNTING_INFORMATION. The times count 100 ns.
type accounting struct {
	user, kernel             int64
	periodUser, periodKernel int64
	pageFaults, total        uint32
	active, terminated       uint32
}

func (j *job) accounting() (accounting, error) {
	var a accounting
	err := windows.QueryInformationJobObject(j.handle, windows.JobObjectBasicAccountingInformation, uintptr(unsafe.Pointer(&a)), uint32(unsafe.Sizeof(a)), nil)
	return a, err
}

func (j *job) active() uint32 {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed {
		return 0
	}
	a, err := j.accounting()
	if err != nil {
		return 0
	}
	return a.active
}

// usage gives the last values after the job closed.
func (j *job) usage() Usage {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed {
		return j.last
	}
	if a, err := j.accounting(); err == nil {
		j.last.CPU = time.Duration(a.user+a.kernel) * 100
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	err := windows.QueryInformationJobObject(j.handle, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)), nil)
	if err == nil {
		j.last.Peak = uint64(limits.PeakJobMemoryUsed)
	}
	j.last.Memory = j.memory()
	return j.last
}

// pidList is JOBOBJECT_BASIC_PROCESS_ID_LIST.
type pidList struct {
	assigned, listed uint32
	pids             [1024]uintptr
}

// memory is the sum of what the programs reserved, the same thing that the peak of the job counts.
func (j *job) memory() uint64 {
	var list pidList
	err := windows.QueryInformationJobObject(j.handle, windows.JobObjectBasicProcessIdList, uintptr(unsafe.Pointer(&list)), uint32(unsafe.Sizeof(list)), nil)
	if err != nil && err != windows.ERROR_MORE_DATA {
		return 0
	}
	var sum uint64
	for _, pid := range list.pids[:min(list.listed, uint32(len(list.pids)))] {
		sum += privateMemory(uint32(pid))
	}
	return sum
}

// memoryCounters is PROCESS_MEMORY_COUNTERS_EX.
type memoryCounters struct {
	size, pageFaults                     uint32
	peakWorkingSet, workingSet           uintptr
	peakPagedPool, pagedPool             uintptr
	peakNonPagedPool, nonPagedPool       uintptr
	pagefile, peakPagefile, privateUsage uintptr
}

func privateMemory(pid uint32) uint64 {
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(process)
	var counters memoryCounters
	counters.size = uint32(unsafe.Sizeof(counters))
	ok, _, _ := getProcessMemoryInfo.Call(uintptr(process), uintptr(unsafe.Pointer(&counters)), uintptr(counters.size))
	if ok == 0 {
		return 0
	}
	return uint64(counters.privateUsage)
}
