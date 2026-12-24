package app

import (
	"bufio"
	"container/heap"
	"errors"
	"io"
	"os"
	"slices"
)

// Some lists of a backup place are too long to hold: half a million files
// make half a million contents a pruning keeps (scheduled_backup_contents_named.go)
// and as many files the replica names (replica_files_in_order.go), a hundred
// megabytes and more. Their records are gathered a few at a time — past so
// many bytes of them, those held go in their order to a file beside the data —
// and then read back in order, all parts at once: what is held is the same
// for a thousand records and for a million.

// recordInOrder is one such record: its order among the others, how much of
// what may be held it takes, and how it is kept in the file.
type recordInOrder[Record any] interface {
	compare(other Record) int
	heldBytes() int
	writeTo(output *bufio.Writer) error
	readFrom(input *bufio.Reader) (Record, error)
}

// recordsInOrder are the records gathered.
type recordsInOrder[Record recordInOrder[Record]] struct {
	held      []Record
	heldBytes int
	// spool holds the parts put by, one after another, each in order; ends
	// are where they end.
	spool *os.File
	ends  []int64
}

// gather adds a record; past most bytes of them, those held are put by in the
// data folder's spool of that name.
func (records *recordsInOrder[Record]) gather(record Record, most int, dataDir, spool string) error {
	records.held = append(records.held, record)
	records.heldBytes += record.heldBytes()
	if records.heldBytes < most {
		return nil
	}
	if records.spool == nil {
		file, err := serverSpoolFile(dataDir, spool)
		if err != nil {
			return err
		}
		records.spool = file
	}
	return records.putBy()
}

// putBy writes the records held to the spool, in order, and holds none.
func (records *recordsInOrder[Record]) putBy() error {
	records.sortHeld()
	output := bufio.NewWriterSize(records.spool, 64<<10)
	for _, record := range records.held {
		if err := record.writeTo(output); err != nil {
			return err
		}
	}
	if err := output.Flush(); err != nil {
		return err
	}
	end, err := records.spool.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}
	records.ends = append(records.ends, end)
	clear(records.held)
	records.held, records.heldBytes = records.held[:0], 0
	return nil
}

func (records *recordsInOrder[Record]) sortHeld() {
	slices.SortFunc(records.held, func(left, right Record) int { return left.compare(right) })
}

// readInOrder gives the records gathered back in order, all parts at once.
// Nothing is gathered after; it may be read again.
func (records *recordsInOrder[Record]) readInOrder() (*recordsRead[Record], error) {
	records.sortHeld()
	read := &recordsRead[Record]{}
	start := int64(0)
	for _, end := range records.ends {
		part := bufio.NewReaderSize(io.NewSectionReader(records.spool, start, end-start), 16<<10)
		start = end
		if err := read.take(&recordsPart[Record]{next: func() (Record, bool, error) {
			var record Record
			if _, err := part.Peek(1); errors.Is(err, io.EOF) {
				return record, false, nil
			}
			record, err := record.readFrom(part)
			if errors.Is(err, io.EOF) {
				err = io.ErrUnexpectedEOF
			}
			return record, err == nil, err
		}}); err != nil {
			return nil, err
		}
	}
	held := records.held
	return read, read.take(&recordsPart[Record]{next: func() (Record, bool, error) {
		if len(held) == 0 {
			var none Record
			return none, false, nil
		}
		record := held[0]
		held = held[1:]
		return record, true, nil
	}})
}

// drop lets go of what was gathered.
func (records *recordsInOrder[Record]) drop() {
	records.held, records.heldBytes, records.ends = nil, 0, nil
	if records.spool == nil {
		return
	}
	_ = records.spool.Close()
	_ = os.Remove(records.spool.Name())
	records.spool = nil
}

// recordsRead are the records read back, the parts with records left on a
// heap, the one whose next record comes first on top.
type recordsRead[Record recordInOrder[Record]] []*recordsPart[Record]

// recordsPart is one part's records in order: the first of them not passed
// yet, and what follows it.
type recordsPart[Record recordInOrder[Record]] struct {
	first Record
	next  func() (Record, bool, error)
}

func (read *recordsRead[Record]) take(part *recordsPart[Record]) error {
	first, more, err := part.next()
	if err != nil || !more {
		return err
	}
	part.first = first
	heap.Push(read, part)
	return nil
}

// first is the next record, false once all are passed.
func (read recordsRead[Record]) first() (Record, bool) {
	if len(read) == 0 {
		var none Record
		return none, false
	}
	return read[0].first, true
}

// pass goes past the next record.
func (read *recordsRead[Record]) pass() error {
	return read.take(heap.Pop(read).(*recordsPart[Record]))
}

func (read recordsRead[Record]) Len() int { return len(read) }
func (read recordsRead[Record]) Less(left, right int) bool {
	return read[left].first.compare(read[right].first) < 0
}
func (read recordsRead[Record]) Swap(left, right int) {
	read[left], read[right] = read[right], read[left]
}
func (read *recordsRead[Record]) Push(part any) {
	*read = append(*read, part.(*recordsPart[Record]))
}
func (read *recordsRead[Record]) Pop() any {
	last := len(*read) - 1
	part := (*read)[last]
	(*read)[last] = nil
	*read = (*read)[:last]
	return part
}
