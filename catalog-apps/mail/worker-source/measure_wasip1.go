//go:build wasip1

package main

// Leafen's socket write with measure, called by hand in the Extism calling
// convention as the app SDK calls its host functions: the SDK this worker
// builds on has no helper for it, and every app built on the SDK would build
// anew if it got one.

//go:wasmimport extism:host/env alloc
func extismAlloc(length uint64) uint64

//go:wasmimport extism:host/env free
func extismFree(offset uint64)

//go:wasmimport extism:host/env store_u8
func extismStoreU8(offset uint64, value uint32)

//go:wasmimport extism:host/env length
func extismLength(offset uint64) uint64

//go:wasmimport extism:host/env load_u8
func extismLoadU8(offset uint64) uint32

//go:wasmimport extism:host/user leafen_socket_write
func leafenSocketWrite(offset uint64) uint64

// socketWriteCall sends one leafen_socket_write request and gives its answer,
// and the memory of both back: a mail with a large file is hundreds of them.
func socketWriteCall(request []byte) []byte {
	offset := extismAlloc(uint64(len(request)))
	for index, b := range request {
		extismStoreU8(offset+uint64(index), uint32(b))
	}
	answer := leafenSocketWrite(offset)
	data := make([]byte, extismLength(answer))
	for index := range data {
		data[index] = byte(extismLoadU8(answer + uint64(index)))
	}
	extismFree(answer)
	extismFree(offset)
	return data
}
