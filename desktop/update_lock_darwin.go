//go:build darwin && !ios

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"golang.org/x/sys/unix"
)

// The Mac's helper lock (update_handoff.go): an flock on the lock file beside
// the updates, which macOS lets go when the helper ends.

// holdHelperLock takes the helper lock for this process's life and writes
// the process into it, waiting a moment for an app that is only checking it;
// it answers nil when another helper holds it.
func holdHelperLock(dir string) *os.File {
	file, err := os.OpenFile(filepath.Join(dir, updateHelperLock), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil
	}
	for deadline := time.Now().Add(updateHelperLockWait); ; time.Sleep(100 * time.Millisecond) {
		if unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB) == nil {
			break
		}
		if time.Now().After(deadline) {
			file.Close()
			return nil
		}
	}
	_ = file.Truncate(0)
	_, _ = file.WriteAt([]byte(strconv.Itoa(os.Getpid())), 0)
	return file
}

// helperWorking says whether a helper holds the lock now.
func helperWorking(dir string) bool {
	file, err := os.OpenFile(filepath.Join(dir, updateHelperLock), os.O_RDONLY, 0)
	if err != nil {
		return false
	}
	defer file.Close()
	if err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		return errors.Is(err, unix.EWOULDBLOCK)
	}
	_ = unix.Flock(int(file.Fd()), unix.LOCK_UN)
	return false
}
