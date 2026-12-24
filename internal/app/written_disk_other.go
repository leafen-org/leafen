//go:build !linux

package app

import "os"

// writtenDisk is the disk a restore puts files on (written_disk_linux.go).
// Outside Linux no one call writes a disk out and says how it went: each file
// is synced on its own.
type writtenDisk struct{ folder *os.File }

func openWrittenDisk(path string) (*writtenDisk, error) {
	folder, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	return &writtenDisk{folder: folder}, nil
}

func (disk *writtenDisk) flush() (told bool, err error) { return false, nil }
