//go:build !linux

package app

// containerInterfacePairs are Linux's (container_interface_pairs_linux.go): no
// server runs in a container of another system.
func containerInterfacePairs() map[int]bool { return nil }
