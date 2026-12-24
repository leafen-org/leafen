//go:build unix

package coderun

import (
	"runtime"

	"golang.org/x/sys/unix"
)

// narrow holds the child process to less, whatever the server sees of it: few
// open files, no file larger than a module's machine code comes to, no core
// left behind and, on Linux, a ceiling on the memory it may write in, above
// the one the server holds it to. It runs below the server's priority.
func narrow() {
	_ = unix.Setrlimit(unix.RLIMIT_NOFILE, &unix.Rlimit{Cur: 64, Max: 64})
	_ = unix.Setrlimit(unix.RLIMIT_FSIZE, &unix.Rlimit{Cur: 256 << 20, Max: 256 << 20})
	_ = unix.Setrlimit(unix.RLIMIT_CORE, &unix.Rlimit{})
	if runtime.GOOS == "linux" {
		_ = unix.Setrlimit(unix.RLIMIT_DATA, &unix.Rlimit{Cur: 1 << 30, Max: 1 << 30})
	}
	_ = unix.Setpriority(unix.PRIO_PROCESS, 0, 10)
}

func reserve(size int) ([]byte, error) {
	return unix.Mmap(-1, 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_ANON|unix.MAP_PRIVATE)
}

func release(held []byte) { _ = unix.Munmap(held) }
