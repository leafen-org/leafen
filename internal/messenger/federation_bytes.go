package messenger

import (
	"errors"
	"fmt"
	"io"
	"net/http"

	"leafen.org/leafen/internal/messenger/store"
)

// hostBytes are a file's bytes on the server that keeps it, read and sought
// in as a file here is, so it goes out by the one way files go out
// (internal/servedfiles): from any place in it, as a film is played on, and
// cut off where its host breaks off, never ending as if it were whole.
type hostBytes struct {
	// ask asks the host for the file, from a place in it.
	ask func(from int64) (*http.Response, error)

	size, at int64
	// body is the host's answer being read, and place where in the file it is.
	body  io.ReadCloser
	place int64
}

var errHostFile = errors.New("messenger: a file's host answered something else")

// begin asks for the file from its start: store.ErrNotFound for one its
// host doesn't give, hostSaidPlain for one it refuses for an address read
// on the way.
func (file *hostBytes) begin() error {
	answer, err := file.ask(0)
	if err != nil {
		return err
	}
	if answer.StatusCode == http.StatusNotFound {
		answer.Body.Close()
		return store.ErrNotFound
	}
	if refused := hostPlain(answer); refused != nil {
		answer.Body.Close()
		return refused
	}
	if answer.StatusCode != http.StatusOK || answer.ContentLength < 0 || answer.ContentLength > maxFileSize {
		answer.Body.Close()
		return errHostFile
	}
	file.size, file.body, file.place = answer.ContentLength, answer.Body, 0
	return nil
}

func (file *hostBytes) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekCurrent:
		offset += file.at
	case io.SeekEnd:
		offset += file.size
	}
	if offset < 0 {
		return file.at, errors.New("messenger: sought before a file's start")
	}
	file.at = offset
	return offset, nil
}

func (file *hostBytes) Read(into []byte) (int, error) {
	if file.at >= file.size {
		return 0, io.EOF
	}
	if file.body == nil || file.place != file.at {
		if err := file.goTo(file.at); err != nil {
			return 0, err
		}
	}
	if left := file.size - file.at; int64(len(into)) > left {
		into = into[:left]
	}
	read, err := file.body.Read(into)
	file.at, file.place = file.at+int64(read), file.place+int64(read)
	if errors.Is(err, io.EOF) {
		if err = nil; file.at < file.size && read == 0 {
			err = io.ErrUnexpectedEOF
		}
	}
	return read, err
}

// goTo has the host's answer begin at a place in the file.
func (file *hostBytes) goTo(from int64) error {
	file.Close()
	answer, err := file.ask(from)
	if err != nil {
		return err
	}
	right := answer.StatusCode == http.StatusOK && from == 0 && answer.ContentLength == file.size ||
		answer.StatusCode == http.StatusPartialContent && answer.Header.Get("Content-Range") == fmt.Sprintf("bytes %d-%d/%d", from, file.size-1, file.size)
	if !right {
		answer.Body.Close()
		return errHostFile
	}
	file.body, file.place = answer.Body, from
	return nil
}

func (file *hostBytes) Close() {
	if file.body != nil {
		_ = file.body.Close()
		file.body = nil
	}
}
