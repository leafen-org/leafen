//go:build !linux

package app

import "os"

// Outside Linux no container counts a file's pages still to be written as
// the server's memory, and the system writes them out as it does
// (file_writeback_linux.go).

func spoolWriteback(*os.File, int64, int64) {}

func diskWriteback(*os.File) error { return nil }
