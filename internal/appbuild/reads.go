package appbuild

import (
	"bytes"
	"errors"
	"io"
	"os"
)

// ErrOver is ReadAtMost's for a file longer than was asked for.
var ErrOver = errors.New("the file is larger than is read")

// ReadAtMost is a file's bytes, and ErrOver for one of more than most, which
// isn't read: an app's folder may hold files of any size, and a command that
// looks through them would hold the largest whole only to pass it by.
func ReadAtMost(name string, most int64) ([]byte, error) {
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() > most {
		return nil, ErrOver
	}
	content := bytes.Buffer{}
	content.Grow(int(info.Size()) + bytes.MinRead)
	// One that grew since, or that tells no size.
	if read, err := content.ReadFrom(io.LimitReader(file, most+1)); err != nil {
		return nil, err
	} else if read > most {
		return nil, ErrOver
	}
	return content.Bytes(), nil
}
