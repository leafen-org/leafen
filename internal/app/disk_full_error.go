package app

import (
	"errors"
	"syscall"
)

// diskFull says whether a failure is the disk, or the account's quota on
// it, having no room left: the system's own word for it, as every place that
// tells a person to free space asks (a backup file, a scheduled backup, a
// file upload, the start's recovery screen). Windows says it in its own
// numbers (diskFullOnWindows), which Go's ENOSPC is not: a backup file that
// found a Windows disk full was told as any failure (2026-12-06).
func diskFull(err error) bool {
	return errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT) || diskFullOnWindows(err)
}
