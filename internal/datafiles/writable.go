package datafiles

import (
	"errors"
	"io/fs"
	"os"
)

// Writable is an error where the file at path, or what SQLite keeps beside it,
// is there and may not be written, asked before SQLite opens it: SQLite opens
// one it may only read without a word, and the service on it — the whole
// server, on the documents' — would answer as if it were open and fail at its
// first change.
//
// What SQLite makes beside such a file may only be read either, and stays there
// once the last of its readers closes: the file itself put right, everything
// asked of it would go on failing. So what lies beside a file that may be
// written is given the file's own mode, as SQLite makes it with.
func Writable(path string) error {
	if err := mayWrite(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return &fs.PathError{Op: "write", Path: path, Err: err}
	}
	for _, beside := range []string{path + "-wal", path + "-shm"} {
		err := mayWrite(beside)
		if err == nil || errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if file, statErr := os.Stat(path); statErr != nil || os.Chmod(beside, file.Mode().Perm()) != nil || mayWrite(beside) != nil {
			return &fs.PathError{Op: "write", Path: beside, Err: err}
		}
	}
	return nil
}
