//go:build windows

package main

import "syscall"

// systemCallback is a Go function made for the system's code to call — a
// window's procedure, a hook, a COM object's method — as
// syscall.NewCallback makes it, kept to the calling convention that code
// relies on: what it keeps in the registers the convention says a call
// leaves as they were is there again when the function returns
// (keptRegisters, system_callback_windows_*.go). Every function of the app's
// own that the system calls is made here.
func systemCallback(function any) uintptr {
	return keptRegisters(syscall.NewCallback(function))
}
