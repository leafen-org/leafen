//go:build !wasip1

package main

// socketWriteCall has no Leafen to ask outside a worker run.
func socketWriteCall([]byte) []byte { return nil }
