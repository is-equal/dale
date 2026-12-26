package process

import (
	"slices"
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
	held   []windows.Handle // see hold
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
		closeHandles(j.held)
		windows.CloseHandle(j.handle)
	}
}

// hold keeps a handle of each program, because the job stops counting a program before Windows has
// closed its files.
func (j *job) hold() {
	j.mu.Lock()
	defer j.mu.Unlock()
	if !j.closed {
		j.holdAll()
	}
}

func (j *job) holdAll() {
	pids, _ := j.pids() // without the list, only the wait for the files is lost
	for _, pid := range pids {
		if process, err := windows.OpenProcess(windows.SYNCHRONIZE, false, pid); err == nil {
			j.held = append(j.held, process)
		}
	}
}

// terminate does nothing after close, because Windows gives a handle again.
func (j *job) terminate() {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed {
		return
	}
	j.holdAll()
	_ = windows.TerminateJobObject(j.handle, 1)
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

// active is how many programs still run code.
func (j *job) active() (uint32, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed {
		return 0, nil
	}
	a, err := j.accounting()
	return a.active, err
}

// alive is also true if Windows does not say it, because a program that dale takes for dead stays alive.
func (j *job) alive() bool {
	if count, err := j.active(); err != nil || count > 0 {
		return true
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.closed {
		return false
	}
	return slices.ContainsFunc(j.held, func(process windows.Handle) bool {
		event, err := windows.WaitForSingleObject(process, 0)
		return err != nil || event == uint32(windows.WAIT_TIMEOUT)
	})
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
	if memory, err := j.memory(); err == nil {
		j.last.Memory = memory
	}
	return j.last
}

// pidList is JOBOBJECT_BASIC_PROCESS_ID_LIST.
type pidList struct {
	assigned, listed uint32
	pids             [1024]uintptr
}

func (j *job) pids() ([]uint32, error) {
	var list pidList
	err := windows.QueryInformationJobObject(j.handle, windows.JobObjectBasicProcessIdList, uintptr(unsafe.Pointer(&list)), uint32(unsafe.Sizeof(list)), nil)
	if err != nil && err != windows.ERROR_MORE_DATA {
		return nil, err
	}
	var pids []uint32
	for _, pid := range list.pids[:min(list.listed, uint32(len(list.pids)))] {
		pids = append(pids, uint32(pid))
	}
	return pids, nil
}

// memory is the sum of what the programs reserved, the same thing that the peak of the job counts.
func (j *job) memory() (uint64, error) {
	pids, err := j.pids()
	var sum uint64
	for _, pid := range pids {
		sum += privateMemory(pid)
	}
	return sum, err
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
