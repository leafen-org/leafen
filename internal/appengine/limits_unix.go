//go:build unix

package appengine

import (
	"runtime"
	"syscall"
)

// limitProcess narrows the worker process itself: few open files and, where
// the system holds to it, a ceiling on its address space.
func limitProcess() {
	_ = syscall.Setrlimit(syscall.RLIMIT_NOFILE, &syscall.Rlimit{Cur: 64, Max: 64})
	if runtime.GOOS == "linux" {
		_ = syscall.Setrlimit(syscall.RLIMIT_AS, &syscall.Rlimit{Cur: 4 << 30, Max: 4 << 30})
	}
}

// runBelow puts the worker below the server's priority: the whole of it on
// macOS and the BSDs. On Linux a priority is one thread's, so only the thread
// that asks goes below, and those it starts. That is enough there: with every
// thread below, a room's loop came later on a busy computer, and a loop that
// held a core left the server no more of it.
func runBelow() { _ = syscall.Setpriority(syscall.PRIO_PROCESS, 0, 10) }

// callPace is nil: here a child below the server still has its turn in time,
// on a busy computer too.
func callPace() *pace { return nil }
