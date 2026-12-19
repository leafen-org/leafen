//go:build !linux || android

package datafiles

import "io/fs"

// makeBeside does nothing where no container's shared folder is: SQLite makes
// the files it keeps beside a database itself (beside_linux.go).
func makeBeside(string) {}

// MakeFirst does nothing here either: a file is made as it is opened.
func MakeFirst(string, fs.FileMode) bool { return false }
