//go:build windows && arm64

package main

import (
	"encoding/binary"
	"math"
	"sync"
	"syscall"
	"unsafe"
)

// On arm64 Windows a double goes to a method in the first floating-point
// register, d0, which Go's calls to the system leave as they are
// (golang.org/issue/62583: they pass integer registers alone), so a double
// a COM method takes by value — a controller's zoom factor, a print's paper
// size and margins — can't reach it that way. A bridge of two instructions,
// made once in memory the system lets run, takes the call instead: it moves
// the double's bits from the second argument's register into d0 and jumps
// on to the method, the object staying the first argument and the method
// returning straight to Go's call.
var doubleBridge = sync.OnceValue(func() uintptr {
	code := []uint32{
		0x9e670020, // fmov d0, x1
		0xd61f0040, // br x2
	}
	bytes := make([]byte, len(code)*4)
	for index, instruction := range code {
		binary.LittleEndian.PutUint32(bytes[index*4:], instruction)
	}
	return runnableCode(bytes)
})

// putDouble gives a COM method a C double by value at place, through the
// bridge. It says whether the method took it.
func putDouble(object *comObject, place int, value float64) bool {
	bridge := doubleBridge()
	if bridge == 0 {
		return false
	}
	result, _, _ := syscall.SyscallN(bridge, uintptr(unsafe.Pointer(object)), uintptr(math.Float64bits(value)), object.method(place))
	return uint32(result) == 0
}
