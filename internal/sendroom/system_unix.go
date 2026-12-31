//go:build linux || darwin

package sendroom

import "golang.org/x/sys/unix"

// failure is whether a connection failed, its other end gone.
func failure(fd uintptr) bool {
	said, err := unix.GetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_ERROR)
	return err != nil || said != 0 || over(fd)
}
