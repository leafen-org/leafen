package keptroom

import (
	"errors"
	"syscall"
)

// SQLite's words for a disk with no room: a write that found none, in the low
// byte of its code whatever the rest says, and the shared memory beside a
// database that couldn't be made as long as it is to be.
const (
	sqliteFull      = 13
	sqliteShortFile = 19<<8 | 10
)

// Full says whether a failure is the disk, or the account's quota on it,
// having no room left: the system's own word for it or SQLite's, as every
// place that tells a person to make room asks. Windows says it in its own
// numbers (fullOnWindows), which Go's ENOSPC is not: a backup file that found
// a Windows disk full was told as any failure (2026-12-06).
func Full(err error) bool {
	if errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT) || fullOnWindows(err) {
		return true
	}
	var coded interface{ Code() int }
	return errors.As(err, &coded) && (coded.Code()&0xff == sqliteFull || coded.Code() == sqliteShortFile)
}
