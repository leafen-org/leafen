//go:build linux || darwin || freebsd

package datafiles

import "syscall"

// accessWrite is access(2)'s question whether a file may be written.
const accessWrite = 0x2

// mayWrite is an error where the server's account may not write the file.
func mayWrite(path string) error { return syscall.Access(path, accessWrite) }
