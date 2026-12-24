//go:build windows

package coderun

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// ownJob keeps the child's job object open for its life.
var ownJob windows.Handle

// narrow puts the child in a job object of its own: one process, which starts
// no other, at most 1 GB of memory, above what the server holds it to, and
// killed with the job. It stays at the server's priority: below it Windows
// gives a program a core only once no other wants one, and a run's time would
// pass before it began.
func narrow() {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return
	}
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{ProcessMemoryLimit: 1 << 30}
	limits.BasicLimitInformation.ActiveProcessLimit = 1
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_ACTIVE_PROCESS | windows.JOB_OBJECT_LIMIT_PROCESS_MEMORY |
		windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | windows.JOB_OBJECT_LIMIT_DIE_ON_UNHANDLED_EXCEPTION
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		_ = windows.CloseHandle(job)
		return
	}
	if err := windows.AssignProcessToJobObject(job, windows.CurrentProcess()); err != nil {
		_ = windows.CloseHandle(job)
		return
	}
	ownJob = job
}

func reserve(size int) ([]byte, error) {
	at, err := windows.VirtualAlloc(0, uintptr(size), windows.MEM_RESERVE|windows.MEM_COMMIT, windows.PAGE_READWRITE)
	if err != nil {
		return nil, err
	}
	return unsafe.Slice(*(**byte)(unsafe.Pointer(&at)), size), nil
}

func release(held []byte) {
	_ = windows.VirtualFree(uintptr(unsafe.Pointer(unsafe.SliceData(held))), 0, windows.MEM_RELEASE)
}

var processMemory = windows.NewLazySystemDLL("kernel32.dll").NewProc("K32GetProcessMemoryInfo")

// memoryCounters is PROCESS_MEMORY_COUNTERS_EX.
type memoryCounters struct {
	size, pageFaults                                                          uint32
	peakWorkingSet, workingSet                                                uintptr
	peakPaged, paged, peakNonPaged, nonPaged, pagefile, peakPagefile, private uintptr
}

// ownMemory is what a process holds of its own, in bytes, 0 where that can't be told.
func ownMemory(pid int) uint64 {
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(process)
	counters := memoryCounters{}
	counters.size = uint32(unsafe.Sizeof(counters))
	if done, _, _ := processMemory.Call(uintptr(process), uintptr(unsafe.Pointer(&counters)), uintptr(counters.size)); done == 0 {
		return 0
	}
	return uint64(counters.private)
}
