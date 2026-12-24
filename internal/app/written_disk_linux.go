package app

import (
	"os"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// writtenDisk is the disk a restore puts files on, a folder of it held open
// from before the first of them.
type writtenDisk struct {
	folder *os.File
	// tells is a disk whose one sync says of every write to it, since folder
	// was opened, whether it went well.
	tells bool
}

func openWrittenDisk(path string) (*writtenDisk, error) {
	folder, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	return &writtenDisk{folder: folder, tells: diskSyncTells(folder)}, nil
}

// flush writes out what waits to be written on the disk and waits for it.
// told is whether that is all there is to wait for; where it isn't, each
// file's own sync, which finds its bytes written, says whether that went well.
func (disk *writtenDisk) flush() (told bool, err error) {
	if err := diskWriteback(disk.folder); err != nil && disk.tells {
		return false, &os.PathError{Op: "sync", Path: disk.folder.Name(), Err: err}
	}
	return disk.tells, nil
}

// diskSyncTells is whether a sync of the disk folder is on (syncfs) reports a
// write that failed: Linux does since 5.8, of the disks of its own; one
// reached over something else — a network, a virtual machine's shared folder,
// a layer over others — may take the call and do nothing.
func diskSyncTells(folder *os.File) bool {
	system := unix.Utsname{}
	if err := unix.Uname(&system); err != nil || !linuxSince(unix.ByteSliceToString(system.Release[:]), 5, 8) {
		return false
	}
	disk := unix.Statfs_t{}
	if err := unix.Fstatfs(int(folder.Fd()), &disk); err != nil {
		return false
	}
	return slices.Contains([]int64{unix.EXT4_SUPER_MAGIC, unix.BTRFS_SUPER_MAGIC, unix.XFS_SUPER_MAGIC, unix.F2FS_SUPER_MAGIC}, int64(disk.Type))
}

// linuxSince is whether a kernel's release ("5.15.0-91-generic") is that
// version or a later one.
func linuxSince(release string, major, minor int) bool {
	parts := strings.SplitN(release, ".", 3)
	if len(parts) < 2 {
		return false
	}
	// "6.8-rc1" is a release too.
	second, _, _ := strings.Cut(parts[1], "-")
	first, firstErr := strconv.Atoi(parts[0])
	next, nextErr := strconv.Atoi(second)
	return firstErr == nil && nextErr == nil && (first > major || first == major && next >= minor)
}
