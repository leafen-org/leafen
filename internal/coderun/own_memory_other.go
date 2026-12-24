//go:build !linux && !darwin && !windows

package coderun

// ownMemory isn't told here: a child is held to its own bounds alone (narrow).
func ownMemory(int) uint64 { return 0 }
