//go:build windows && amd64

package main

import (
	"encoding/binary"
	"unsafe"
)

// pointBridge takes the call of a fragment root's ElementProviderFromPoint
// for answer: its point comes as two doubles, in xmm1 and xmm2, where Go's
// callbacks read no arguments (they read the integer registers alone), so
// a bridge of three instructions moves their bits into rdx and r8 and jumps
// on to answer — the object staying in rcx, the answer's place in r9. Its
// return is answer's, straight to the caller.
func pointBridge(answer uintptr) uintptr {
	code := []byte{
		0x66, 0x48, 0x0f, 0x7e, 0xca, // movq rdx, xmm1
		0x66, 0x49, 0x0f, 0x7e, 0xd0, // movq r8, xmm2
		0xff, 0x25, 0, 0, 0, 0, // jmp [rip+0], to the address after it
	}
	if bridge := runnableCode(binary.LittleEndian.AppendUint64(code, uint64(answer))); bridge != 0 {
		return bridge
	}
	return systemCallback(func(_ unsafe.Pointer, _, _ uintptr, found *unsafe.Pointer) uintptr {
		*found = nil
		return 0
	})
}
