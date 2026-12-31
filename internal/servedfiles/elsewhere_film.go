package servedfiles

import (
	"encoding/binary"
	"io"
)

// A film of the MP4 and QuickTime kind is boxes one after another, each saying
// how long it is and what it holds. Its header (moov), the first there is,
// holds the film's tracks, or names other films to play in its stead (rmra).

const (
	filmHeader = "moov"
	namesFilms = "rmra"
	// mostBoxes is how many boxes of one kind are gone over: a film has its
	// header long before, and one that hasn't is played by nothing here.
	mostBoxes = 4096
	// boxesRead is how much is read at a time to go over them.
	boxesRead = 4 << 10
)

// filmNamesAnother is whether a film's header names other films to play. A
// file of another kind reads as no boxes, and is none.
func filmNamesAnother(content io.ReadSeeker) (bool, error) {
	size, err := content.Seek(0, io.SeekEnd)
	if err != nil {
		return false, err
	}
	boxes := &boxReader{content: content}
	header, from, to, err := boxes.find(filmHeader, 0, size)
	if err != nil || header != boxFound {
		return header == boxesUnread, err
	}
	names, _, _, err := boxes.find(namesFilms, from, to)
	return names != boxesNone, err
}

// boxesAnswer is what looking for a box came to.
type boxesAnswer int

const (
	boxesNone boxesAnswer = iota
	boxFound
	// boxesUnread is where there were more than are gone over.
	boxesUnread
)

type boxReader struct {
	content io.ReadSeeker
	part    []byte
	at      int64
}

// find is the first box of a kind from one place in the file to another, and
// where what it holds begins and ends.
func (boxes *boxReader) find(kind string, from, to int64) (boxesAnswer, int64, int64, error) {
	for range mostBoxes {
		if from+8 > to {
			return boxesNone, 0, 0, nil
		}
		head, err := boxes.read(from, 16)
		if err != nil || len(head) < 8 {
			return boxesNone, 0, 0, err
		}
		long, holds := int64(binary.BigEndian.Uint32(head)), from+8
		switch {
		case long == 0:
			long = to - from
		case long == 1 && len(head) == 16:
			long, holds = int64(binary.BigEndian.Uint64(head[8:])), from+16
		}
		if string(head[4:8]) == kind {
			return boxFound, holds, min(max(from+long, holds), to), nil
		}
		if long < holds-from || long > to-from {
			return boxesNone, 0, 0, nil
		}
		from += long
	}
	return boxesUnread, 0, 0, nil
}

// read is so many of the file's bytes from a place in it, fewer at its end.
func (boxes *boxReader) read(from int64, count int) ([]byte, error) {
	if start := from - boxes.at; start < 0 || start+int64(count) > int64(len(boxes.part)) {
		if _, err := boxes.content.Seek(from, io.SeekStart); err != nil {
			return nil, err
		}
		part, err := io.ReadAll(io.LimitReader(boxes.content, boxesRead))
		if err != nil {
			return nil, err
		}
		boxes.part, boxes.at = part, from
	}
	start := from - boxes.at
	return boxes.part[start:min(start+int64(count), int64(len(boxes.part)))], nil
}
