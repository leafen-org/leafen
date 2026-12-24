//go:build linux

package app

import (
	"os"

	"golang.org/x/sys/unix"
)

// A large file written in one go leaves its pages to be written out by the
// system later, and in a container those pages are counted as the server's
// memory until they are (memory_pressure.go): a gigabyte spooled and then
// stored at once took a 512 MiB container's count from about 160 MiB to 450,
// past the mark where long work steps aside. So the server hands the disk
// what it writes a window at a time, and goes on once the window before is
// written.

// spoolWriteback starts writing a spool's window of length bytes at from out
// to the disk, waits for the window before it, and lets the page cache drop
// that one.
func spoolWriteback(file *os.File, from, length int64) {
	fd := int(file.Fd())
	_ = unix.SyncFileRange(fd, from, length, unix.SYNC_FILE_RANGE_WRITE)
	if from < length {
		return
	}
	before := from - length
	_ = unix.SyncFileRange(fd, before, length,
		unix.SYNC_FILE_RANGE_WAIT_BEFORE|unix.SYNC_FILE_RANGE_WRITE|unix.SYNC_FILE_RANGE_WAIT_AFTER)
	_ = unix.Fadvise(fd, before, length, unix.FADV_DONTNEED)
}

// diskWriteback writes out what waits to be written on the disk folder is
// on, and waits for it.
func diskWriteback(folder *os.File) error {
	return unix.Syncfs(int(folder.Fd()))
}
