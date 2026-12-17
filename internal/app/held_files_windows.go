//go:build windows

package app

import (
	"errors"

	"golang.org/x/sys/windows"
)

// heldByProgram says whether a program holds a file or a folder in the way of
// its rename: one that has it open without sharing its going (SQLite, and a
// file read as most are), or a folder a program runs in. A file open in a
// folder keeps the folder too, which only the rename tells.
func heldByProgram(path string) bool {
	return refusedOpen(path, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE)
}

// openInProgram says whether a program has a file open at all, or runs in a
// folder: what keeps the folder it is in from its rename.
func openInProgram(path string) bool {
	return refusedOpen(path, 0)
}

func refusedOpen(path string, share uint32) bool {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	// A folder opens with FILE_FLAG_BACKUP_SEMANTICS alone, and a link as itself.
	handle, err := windows.CreateFile(name, windows.DELETE, share, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return errors.Is(err, windows.ERROR_SHARING_VIOLATION)
	}
	_ = windows.CloseHandle(handle)
	return false
}

// renameRefusedForHeld says whether a rename was refused for what a program
// holds, or may have been: a folder with a file open in it is refused as one
// there is no right to.
func renameRefusedForHeld(err error) (sure, maybe bool) {
	return errors.Is(err, windows.ERROR_SHARING_VIOLATION), errors.Is(err, windows.ERROR_ACCESS_DENIED)
}
