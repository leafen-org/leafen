package app

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

// renameJSON copies the JSON text from in to out with each string that
// names a person here — a value or a key — renamed, as it reads it: the
// text outside strings and every string that can't be a person's ID go
// through as they came, and only a string short enough to be one is held
// until its end. The text isn't decoded, so a large column costs what it
// reads and writes, and its keys, numbers and spaces stay as they were.
// changed says whether a person was renamed.
func (people workspaceMoveHistoryPeople) renameJSON(out io.Writer, in io.Reader) (changed bool, err error) {
	longest := 0
	for source := range people {
		longest = max(longest, len(source))
	}
	// A string written with every letter escaped (\uXXXX) is six times its
	// ID's length.
	holdMost := 6*longest + 1
	reader := bufio.NewReaderSize(in, 64<<10)
	writer := bufio.NewWriterSize(out, 64<<10)
	held := make([]byte, 0, holdMost)
	for {
		// Outside a string, up to the quote that opens the next.
		run, err := reader.ReadSlice('"')
		if _, werr := writer.Write(run); werr != nil {
			return changed, werr
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if errors.Is(err, io.EOF) {
			return changed, writer.Flush()
		}
		if err != nil {
			return changed, err
		}
		// Inside it, up to the quote that closes it: one after an even run
		// of backslashes.
		held, holding, backslashes := held[:0], true, 0
		for {
			part, err := reader.ReadSlice('"')
			if err != nil && !errors.Is(err, bufio.ErrBufferFull) {
				return changed, errors.Join(errWorkspaceMoveJSONUnended, err)
			}
			closed := err == nil
			body := part
			if closed {
				body = part[:len(part)-1]
			}
			if trailing := len(body) - len(bytes.TrimRight(body, `\`)); trailing == len(body) {
				backslashes += trailing
			} else {
				backslashes = trailing
			}
			ends := closed && backslashes%2 == 0
			if closed && !ends {
				backslashes = 0
			}
			if holding && len(held)+len(part) <= holdMost {
				held = append(held, part...)
			} else {
				if holding {
					if _, err := writer.Write(held); err != nil {
						return changed, err
					}
					holding = false
				}
				if _, err := writer.Write(part); err != nil {
					return changed, err
				}
			}
			if !ends {
				continue
			}
			if holding {
				renamed, ok, err := people.renamedString(held[:len(held)-1])
				if err != nil {
					return changed, err
				}
				if ok {
					changed, held = true, renamed
				}
				if _, err := writer.Write(held); err != nil {
					return changed, err
				}
			}
			break
		}
	}
}

var errWorkspaceMoveJSONUnended = errors.New("a string of the moved workspace's history doesn't end")

// renamedString is a string's text (between its quotes), renamed, with its
// closing quote, where it names a person here.
func (people workspaceMoveHistoryPeople) renamedString(text []byte) ([]byte, bool, error) {
	value := string(text)
	if bytes.IndexByte(text, '\\') >= 0 {
		if err := json.Unmarshal(append(append([]byte{'"'}, text...), '"'), &value); err != nil {
			return nil, false, err
		}
	}
	next, ok := people.person(value)
	if !ok {
		return nil, false, nil
	}
	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(next); err != nil {
		return nil, false, err
	}
	// Its opening quote is written already.
	return bytes.TrimSuffix(encoded.Bytes(), []byte("\n"))[1:], true, nil
}
