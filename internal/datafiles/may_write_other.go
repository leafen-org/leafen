//go:build !linux && !darwin && !freebsd

package datafiles

import (
	"io/fs"
	"os"
)

// mayWrite is an error where the file is marked as one to be read only.
func mayWrite(path string) error {
	info, err := os.Stat(path)
	if err == nil && info.Mode().Perm()&0o200 == 0 {
		return fs.ErrPermission
	}
	return err
}
