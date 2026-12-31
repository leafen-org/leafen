package servedfiles

import (
	"bytes"
	"errors"
	"io"
	"os"
)

// begun is a file whose start is read once and given from here after: one read
// from another server isn't asked for twice, once to tell what it is and once
// to go out.
type begun struct {
	content io.ReadSeeker
	start   []byte
	// at is where whoever reads it is, and under where content is.
	at, under int64
}

// begin is a file, at its beginning, whose start may be read first. A file of
// the system's own stays one, which the system sends by itself.
func begin(content io.ReadSeeker) (io.ReadSeeker, error) {
	if _, here := content.(*os.File); here {
		return content, nil
	}
	start, err := io.ReadAll(io.LimitReader(content, startRead))
	if err != nil {
		return nil, err
	}
	return &begun{content: content, start: bytes.Clone(start), under: int64(len(start))}, nil
}

func (file *begun) Read(into []byte) (int, error) {
	if file.at < int64(len(file.start)) {
		n := copy(into, file.start[file.at:])
		file.at += int64(n)
		return n, nil
	}
	if file.under != file.at {
		if _, err := file.content.Seek(file.at, io.SeekStart); err != nil {
			return 0, err
		}
		file.under = file.at
	}
	n, err := file.content.Read(into)
	file.at += int64(n)
	file.under = file.at
	return n, err
}

func (file *begun) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		offset += file.at
	case io.SeekEnd:
		size, err := file.content.Seek(0, io.SeekEnd)
		if err != nil {
			return 0, err
		}
		file.under = size
		offset += size
	default:
		return 0, errors.New("servedfiles: no such place to count from")
	}
	if offset < 0 {
		return 0, errors.New("servedfiles: a place before the file's beginning")
	}
	file.at = offset
	return offset, nil
}
