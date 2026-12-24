package coderun

import (
	"syscall"
	"unsafe"
)

// resourceUsage is the first of the system's records of what a process uses
// (rusage_info_v0 of sys/resource.h).
type resourceUsage struct {
	_                [16]byte
	userTime, system uint64
	_                [3]uint64
	wired, resident  uint64
	footprint        uint64
	started, exited  uint64
}

// ownMemory is what a process holds of its own, in bytes, as the system
// counts it (its footprint, the program's own file apart), 0 where that can't
// be told.
func ownMemory(pid int) uint64 {
	const processInfo, usageOfPID = 336, 9
	usage := resourceUsage{}
	//nolint:staticcheck // The library function for it takes cgo.
	if _, _, failed := syscall.Syscall6(processInfo, usageOfPID, uintptr(pid), 0, 0, uintptr(unsafe.Pointer(&usage)), 0); failed != 0 {
		return 0
	}
	return usage.footprint
}
