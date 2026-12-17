//go:build windows && arm64

package main

import (
	"encoding/binary"
	"unsafe"
)

// pointBridge takes the call of a fragment root's ElementProviderFromPoint
// for answer: its point comes as two doubles, in d0 and d1, where Go's
// callbacks read no arguments (they read the integer registers alone), and
// the answer's place then comes second, in x1. A bridge of a few
// instructions moves that place to x3 and the doubles' bits to x1 and x2,
// and jumps on to answer, the object staying in x0. Its return is answer's,
// straight to the caller.
func pointBridge(answer uintptr) uintptr {
	code := []uint32{
		0xaa0103e3, // mov x3, x1
		0x9e660001, // fmov x1, d0
		0x9e660022, // fmov x2, d1
		0x58000070, // ldr x16, the address 12 bytes on
		0xd61f0200, // br x16
		0xd503201f, // nop, so the address is on 8 bytes
	}
	bytes := make([]byte, 0, len(code)*4+8)
	for _, instruction := range code {
		bytes = binary.LittleEndian.AppendUint32(bytes, instruction)
	}
	if bridge := runnableCode(binary.LittleEndian.AppendUint64(bytes, uint64(answer))); bridge != 0 {
		return bridge
	}
	return systemCallback(func(_ unsafe.Pointer, found *unsafe.Pointer) uintptr {
		*found = nil
		return 0
	})
}
