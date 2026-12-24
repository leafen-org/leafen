package app

import (
	"encoding/json"
	"io"
)

// The lists the replica keeps at the place — of its files, in pieces
// (replica_files.go), and of the files a server taken over left behind
// (replica_left_behind.go) — and each snapshot's list of its files
// (scheduled_backup_manifest_read.go) are read a value at a time, never
// whole: what is held meanwhile is one value of a list, and what a reader
// keeps is its own choice, however long the list there. What says a list's
// form is known before any of its values is taken, and a list is whole once
// read without an error: a reader keeps nothing of one that failed.

const (
	// replicaListValueMost is how long one value of a list may run: a file's
	// path, size and content are short.
	replicaListValueMost = 1 << 20
	// replicaListMost is how much of a list is read at all.
	replicaListMost = 1 << 30
)

// replicaListReader reads one list; invalid is its failure when the list
// isn't of the shape it reads.
type replicaListReader struct {
	decoder *json.Decoder
	invalid error
}

func newReplicaListReader(reader io.Reader, invalid error) *replicaListReader {
	input := &replicaListInput{reader: io.LimitReader(reader, replicaListMost), invalid: invalid}
	input.decoder = json.NewDecoder(input)
	return &replicaListReader{decoder: input.decoder, invalid: invalid}
}

// object reads an object, handing each of its names in turn to field, which
// reads that name's value (value, values or skip).
func (list *replicaListReader) object(field func(name string) error) error {
	if err := list.delim('{'); err != nil {
		return err
	}
	for list.decoder.More() {
		token, err := list.decoder.Token()
		if err != nil {
			return err
		}
		name, ok := token.(string)
		if !ok {
			return list.invalid
		}
		if err := field(name); err != nil {
			return err
		}
	}
	return list.delim('}')
}

// value reads the next value into target.
func (list *replicaListReader) value(target any) error {
	return list.decoder.Decode(target)
}

// skip reads past a value no reader takes.
func (list *replicaListReader) skip() error {
	return list.decoder.Decode(&json.RawMessage{})
}

// values reads an array, or null for none, a value at a time, each read by
// one with value.
func (list *replicaListReader) values(one func() error) error {
	token, err := list.decoder.Token()
	if err != nil || token == nil {
		return err
	}
	if token != json.Delim('[') {
		return list.invalid
	}
	for list.decoder.More() {
		if err := one(); err != nil {
			return err
		}
	}
	return list.delim(']')
}

// end reads past the list's value: nothing but space follows it.
func (list *replicaListReader) end() error {
	token, err := list.decoder.Token()
	if err == io.EOF {
		return nil
	}
	if err == nil && token != nil {
		err = list.invalid
	}
	return err
}

func (list *replicaListReader) delim(want json.Delim) error {
	token, err := list.decoder.Token()
	if err == nil && token != want {
		err = list.invalid
	}
	return err
}

// replicaListInput is a list as its decoder reads it, refused once more than
// replicaListValueMost waits read past where the decoder stands: a value
// that long isn't one a list holds.
type replicaListInput struct {
	reader  io.Reader
	decoder *json.Decoder
	read    int64
	invalid error
}

func (input *replicaListInput) Read(buffer []byte) (int, error) {
	if input.read-input.decoder.InputOffset() > replicaListValueMost {
		return 0, input.invalid
	}
	count, err := input.reader.Read(buffer)
	input.read += int64(count)
	return count, err
}
