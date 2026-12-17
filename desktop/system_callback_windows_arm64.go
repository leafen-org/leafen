//go:build windows && arm64

package main

import "encoding/binary"

// keptRegisters gives the system a bridge to the callback that keeps the
// floating-point registers d8 to d15 as they were. The Windows convention
// on arm64 says a call leaves them so, and the system's code keeps numbers
// there across a call — UI Automation its places on the screen — but Go's
// own entry for the system's calls keeps the integer registers alone, and
// Go's code, the callback's and the runtime's on the way to it, may use
// any floating-point register: a place UI Automation asked a title bar's
// button for came back empty. The bridge, a few instructions made once in
// memory the system lets run, saves the eight on its own small frame, calls
// the callback with the arguments as they came (in registers: no callback
// here takes more than eight) and puts them back before returning the
// callback's answer. The callback alone if the system gave no such memory.
func keptRegisters(callback uintptr) uintptr {
	code := []uint32{
		0xa9bb7bfd, // stp x29, x30, [sp, #-80]!
		0x910003fd, // mov x29, sp
		0x6d0127e8, // stp d8, d9, [sp, #16]
		0x6d022fea, // stp d10, d11, [sp, #32]
		0x6d0337ec, // stp d12, d13, [sp, #48]
		0x6d043fee, // stp d14, d15, [sp, #64]
		0x58000110, // ldr x16, the callback's address 32 bytes on
		0xd63f0200, // blr x16
		0x6d4127e8, // ldp d8, d9, [sp, #16]
		0x6d422fea, // ldp d10, d11, [sp, #32]
		0x6d4337ec, // ldp d12, d13, [sp, #48]
		0x6d443fee, // ldp d14, d15, [sp, #64]
		0xa8c57bfd, // ldp x29, x30, [sp], #80
		0xd65f03c0, // ret
	}
	bytes := make([]byte, 0, len(code)*4+8)
	for _, instruction := range code {
		bytes = binary.LittleEndian.AppendUint32(bytes, instruction)
	}
	if bridge := runnableCode(binary.LittleEndian.AppendUint64(bytes, uint64(callback))); bridge != 0 {
		return bridge
	}
	return callback
}
