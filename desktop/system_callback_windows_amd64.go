//go:build windows && amd64

package main

// keptRegisters is the callback as it is: on amd64 Go's own entry for the
// system's calls already keeps every register the Windows convention says a
// call leaves as it was, xmm6 to xmm15 among them.
func keptRegisters(callback uintptr) uintptr { return callback }
