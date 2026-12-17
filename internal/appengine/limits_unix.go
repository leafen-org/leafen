//go:build unix

package appengine

import (
	"runtime"
	"syscall"
)

// limitProcess narrows the worker process itself: few open files,
// a lower priority than the server and, where the system holds to it, a
// ceiling on its address space.
func limitProcess() {
	_ = syscall.Setrlimit(syscall.RLIMIT_NOFILE, &syscall.Rlimit{Cur: 64, Max: 64})
	_ = syscall.Setpriority(syscall.PRIO_PROCESS, 0, 10)
	if runtime.GOOS == "linux" {
		_ = syscall.Setrlimit(syscall.RLIMIT_AS, &syscall.Rlimit{Cur: 4 << 30, Max: 4 << 30})
	}
}
