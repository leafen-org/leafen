//go:build windows

package appengine

import (
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// workerJob keeps the worker's job object open for its life; when the
// worker ends, so does the job.
var workerJob windows.Handle

// limitProcess puts the worker process in a job object of its own:
// one process (it starts no others), at most 1 GB of committed memory, and
// killed with the job.
func limitProcess() {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return
	}
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_ACTIVE_PROCESS | windows.JOB_OBJECT_LIMIT_PROCESS_MEMORY |
		windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | windows.JOB_OBJECT_LIMIT_DIE_ON_UNHANDLED_EXCEPTION
	limits.BasicLimitInformation.ActiveProcessLimit = 1
	limits.ProcessMemoryLimit = 1 << 30
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		_ = windows.CloseHandle(job)
		return
	}
	if err := windows.AssignProcessToJobObject(job, windows.CurrentProcess()); err != nil {
		_ = windows.CloseHandle(job)
		return
	}
	workerJob = job
}

// runBelow puts the worker, all its threads, below the server's priority.
func runBelow() {
	_ = windows.SetPriorityClass(windows.CurrentProcess(), windows.BELOW_NORMAL_PRIORITY_CLASS)
}

// callPace watches the calls here, where a program below the others is given
// a core only once none of them wants one: with every core busy, a call of a
// few milliseconds waited for seconds, and again after each answer of its host.
func callPace() *pace { return &pace{used: coreTime, lower: runBelow} }

// coreTime is how long the worker's threads ran on a core, all together.
func coreTime() time.Duration {
	var made, ended, kernel, user windows.Filetime
	if windows.GetProcessTimes(windows.CurrentProcess(), &made, &ended, &kernel, &user) != nil {
		return 0
	}
	// Each is in hundreds of nanoseconds, in two halves.
	whole := func(each windows.Filetime) int64 { return int64(each.HighDateTime)<<32 | int64(each.LowDateTime) }
	return time.Duration(100 * (whole(kernel) + whole(user)))
}
