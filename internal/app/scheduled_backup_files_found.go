package app

import (
	"bufio"
	"container/heap"
	"encoding/gob"
	"errors"
	"io"
	"os"
	"sort"
)

// The files a snapshot being written names are found in the order the data
// folder is gone through, and its list names them in the order of their
// places. A few are kept in memory and put in order there; past
// scheduledBackupFilesHeld of them, each so many go in order to a file beside
// the data, and the list takes the next one of all of those in turn, so what
// is held is the same for a thousand files and for a million.

// scheduledBackupFilesHeld is how many of the files found are held at once.
const scheduledBackupFilesHeld = 8 << 10

// scheduledBackupFilesFound are the files found for a list.
type scheduledBackupFilesFound struct {
	dataDir string
	held    []scheduledBackupEntry
	count   int
	// spool holds the parts put by, one after another, each in order; ends
	// are where they end.
	spool *os.File
	ends  []int64
}

func (found *scheduledBackupFilesFound) add(file scheduledBackupEntry) error {
	found.held = append(found.held, file)
	found.count++
	if len(found.held) < scheduledBackupFilesHeld {
		return nil
	}
	return found.putBy()
}

func (found *scheduledBackupFilesFound) order() {
	sort.Slice(found.held, func(left, right int) bool { return found.held[left].Path < found.held[right].Path })
}

// putBy writes the files held to the spool, in order, and holds none.
func (found *scheduledBackupFilesFound) putBy() error {
	if found.spool == nil {
		spool, err := serverSpoolFile(found.dataDir, "backup-files")
		if err != nil {
			return err
		}
		found.spool = spool
	}
	found.order()
	output := bufio.NewWriterSize(found.spool, 64<<10)
	part := gob.NewEncoder(output)
	for _, file := range found.held {
		if err := part.Encode(file); err != nil {
			return err
		}
	}
	if err := output.Flush(); err != nil {
		return err
	}
	end, err := found.spool.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}
	found.ends = append(found.ends, end)
	clear(found.held)
	found.held = found.held[:0]
	return nil
}

// each hands over every file found, in the order of their places.
func (found *scheduledBackupFilesFound) each(file func(scheduledBackupEntry) error) error {
	found.order()
	parts := scheduledBackupFilesParts{}
	take := func(part *scheduledBackupFilesPart) error {
		next, more, err := part.next()
		if err != nil || !more {
			return err
		}
		part.first = next
		heap.Push(&parts, part)
		return nil
	}
	start := int64(0)
	for _, end := range found.ends {
		part := gob.NewDecoder(bufio.NewReaderSize(io.NewSectionReader(found.spool, start, end-start), 16<<10))
		start = end
		if err := take(&scheduledBackupFilesPart{next: func() (scheduledBackupEntry, bool, error) {
			next := scheduledBackupEntry{}
			err := part.Decode(&next)
			if errors.Is(err, io.EOF) {
				return next, false, nil
			}
			return next, err == nil, err
		}}); err != nil {
			return err
		}
	}
	held := found.held
	if err := take(&scheduledBackupFilesPart{next: func() (scheduledBackupEntry, bool, error) {
		if len(held) == 0 {
			return scheduledBackupEntry{}, false, nil
		}
		next := held[0]
		held = held[1:]
		return next, true, nil
	}}); err != nil {
		return err
	}
	handed := 0
	for len(parts) > 0 {
		part := heap.Pop(&parts).(*scheduledBackupFilesPart)
		if err := file(part.first); err != nil {
			return err
		}
		handed++
		if err := take(part); err != nil {
			return err
		}
	}
	// A list that lacks a file found is no backup of it.
	if handed != found.count {
		return errors.New("the files found for the backup couldn't be read back whole")
	}
	return nil
}

// drop lets go of what was put by.
func (found *scheduledBackupFilesFound) drop() {
	if found.spool == nil {
		return
	}
	_ = found.spool.Close()
	_ = os.Remove(found.spool.Name())
	found.spool = nil
}

// scheduledBackupFilesPart is one part's files in order: the first of them
// not handed over yet, and what follows it.
type scheduledBackupFilesPart struct {
	first scheduledBackupEntry
	next  func() (scheduledBackupEntry, bool, error)
}

// scheduledBackupFilesParts are the parts with files left, the one whose
// first comes first on top (container/heap).
type scheduledBackupFilesParts []*scheduledBackupFilesPart

func (parts scheduledBackupFilesParts) Len() int { return len(parts) }
func (parts scheduledBackupFilesParts) Less(left, right int) bool {
	return parts[left].first.Path < parts[right].first.Path
}
func (parts scheduledBackupFilesParts) Swap(left, right int) {
	parts[left], parts[right] = parts[right], parts[left]
}
func (parts *scheduledBackupFilesParts) Push(part any) {
	*parts = append(*parts, part.(*scheduledBackupFilesPart))
}
func (parts *scheduledBackupFilesParts) Pop() any {
	last := len(*parts) - 1
	part := (*parts)[last]
	(*parts)[last] = nil
	*parts = (*parts)[:last]
	return part
}
