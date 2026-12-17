//go:build windows

package main

import (
	"golang.org/x/sys/windows"
)

// runnableCode puts a few machine instructions in memory the system lets
// run, made once by its caller: a bridge between a call Go can't make or take
// as it stands and Go's own (com_double_windows_arm64.go,
// service_window_windows_uia_point_*.go, system_callback_windows_arm64.go).
// Zero when the system gave no such memory.
func runnableCode(code []byte) uintptr {
	size := uintptr(len(code))
	address, err := windows.VirtualAlloc(0, size, windows.MEM_COMMIT|windows.MEM_RESERVE, windows.PAGE_READWRITE)
	if err != nil || address == 0 {
		return 0
	}
	if windows.WriteProcessMemory(windows.CurrentProcess(), address, &code[0], size, nil) != nil {
		return 0
	}
	var before uint32
	if windows.VirtualProtect(address, size, windows.PAGE_EXECUTE_READ, &before) != nil {
		return 0
	}
	flush := windows.NewLazySystemDLL("kernel32.dll").NewProc("FlushInstructionCache")
	if flush.Find() == nil {
		flush.Call(uintptr(windows.CurrentProcess()), address, size)
	}
	return address
}
