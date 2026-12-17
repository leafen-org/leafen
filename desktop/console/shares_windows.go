//go:build windows

package main

import (
	"slices"
	"syscall"
	"unsafe"
)

var getConsoleProcessList = syscall.NewLazyDLL("kernel32.dll").NewProc("GetConsoleProcessList")

// onThisConsole says whether the program took this one's console
// (internal/commandline), whose Ctrl-C it then hears too.
func onThisConsole(pid int) bool {
	ids := make([]uint32, 64)
	for {
		count, _, _ := getConsoleProcessList.Call(uintptr(unsafe.Pointer(&ids[0])), uintptr(len(ids)))
		if int(count) <= len(ids) {
			return slices.Contains(ids[:count], uint32(pid))
		}
		ids = make([]uint32, count+8)
	}
}
