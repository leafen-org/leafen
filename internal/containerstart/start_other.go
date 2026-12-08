//go:build !linux

package containerstart

// TakeFolders does nothing outside Linux: Leafen's image is a Linux one, and
// elsewhere the program runs as whoever started it.
func TakeFolders([]string) {}
