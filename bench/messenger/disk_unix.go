//go:build unix

package main

import "syscall"

// freeGiB is the free room, in GiB as df -h shows it, of the disk a folder
// is on.
func freeGiB(folder string) (float64, error) {
	stat := syscall.Statfs_t{}
	if err := syscall.Statfs(folder, &stat); err != nil {
		return 0, err
	}
	return float64(stat.Bavail) * float64(stat.Bsize) / (1 << 30), nil
}
