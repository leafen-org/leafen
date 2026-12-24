package composed

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"

	"golang.org/x/text/unicode/norm"
)

// JSON is encoded JSON with each of its strings as it is kept (Text), read
// string by string: what a string says is put together, not the letters
// that write it. A line break is written "\n" and a tab "\t", so a mark that
// follows one would otherwise be put together with the n or the t, and the
// JSON would no longer read; a letter written as an escape ("\u1100") is
// put together with the parts beside it. JSON whose strings are so already
// comes back itself, byte for byte, and so does text that isn't JSON, for
// what reads it to refuse.
func JSON(encoded []byte) []byte {
	if norm.NFC.IsNormal(encoded) && !bytes.Contains(encoded, []byte(`\u`)) {
		return encoded
	}
	kept, err := io.ReadAll(JSONReader(bytes.NewReader(encoded)))
	if err != nil || bytes.Equal(kept, encoded) {
		return encoded
	}
	return kept
}

// JSONReader reads JSON as JSON gives it, as it streams. Text outside its
// strings is put together as it comes, so a text that is no JSON reads as
// Text gives it too.
func JSONReader(source io.Reader) io.Reader {
	return &jsonReader{source: bufio.NewReader(source)}
}

// jsonReader holds a string until its end, and text between strings until a
// place where nothing after it is put together with what comes before.
type jsonReader struct {
	source  *bufio.Reader
	ready   []byte
	between []byte
	err     error
}

// mostHeldBetween is as much text between strings as is held while no place
// in it ends what may be put together; past it, it goes as it is.
const mostHeldBetween = 64 << 10

func (reader *jsonReader) Read(into []byte) (int, error) {
	for len(reader.ready) == 0 && reader.err == nil {
		reader.err = reader.next()
	}
	if len(reader.ready) == 0 {
		return 0, reader.err
	}
	read := copy(into, reader.ready)
	reader.ready = reader.ready[read:]
	return read, nil
}

// next reads on to the next string's end, or as far as the source gives.
func (reader *jsonReader) next() error {
	chunk, err := reader.source.ReadSlice('"')
	reader.between = append(reader.between, chunk...)
	switch {
	case err == bufio.ErrBufferFull:
		at := norm.NFC.LastBoundary(reader.between)
		if at <= 0 && len(reader.between) < mostHeldBetween {
			return nil
		}
		if at <= 0 {
			at = len(reader.between)
		}
		reader.ready = append([]byte(nil), keptBytes(reader.between[:at])...)
		reader.between = append(reader.between[:0], reader.between[at:]...)
		return nil
	case err != nil:
		reader.ready = append([]byte(nil), keptBytes(reader.between)...)
		reader.between = reader.between[:0]
		return err
	}
	// A quote nothing comes after is a starter, which ends what is put together.
	reader.ready = append([]byte(nil), keptBytes(reader.between[:len(reader.between)-1])...)
	reader.between = reader.between[:0]
	literal, err := reader.literal()
	if err != nil {
		reader.ready = append(reader.ready, literal...)
		return err
	}
	reader.ready = append(reader.ready, keptString(literal)...)
	return nil
}

// literal reads the string a quote just read starts: its quotes and what is
// between them, as written.
func (reader *jsonReader) literal() ([]byte, error) {
	literal := []byte{'"'}
	for {
		chunk, err := reader.source.ReadSlice('"')
		literal = append(literal, chunk...)
		if err == bufio.ErrBufferFull {
			continue
		}
		if err != nil {
			return literal, err
		}
		// A quote after an odd number of backslashes is one the string holds.
		backslashes := 0
		for at := len(literal) - 2; at > 0 && literal[at] == '\\'; at-- {
			backslashes++
		}
		if backslashes%2 == 0 {
			return literal, nil
		}
	}
}

// keptString is a JSON string, quotes and all, written as its text is kept:
// itself when its text is so already.
func keptString(literal []byte) []byte {
	if bytes.IndexByte(literal, '\\') < 0 {
		// Written as it reads: its quotes are put together with nothing.
		return keptBytes(literal)
	}
	text := ""
	if json.Unmarshal(literal, &text) != nil {
		return literal
	}
	kept := Text(text)
	if kept == text {
		return literal
	}
	written := bytes.Buffer{}
	encoder := json.NewEncoder(&written)
	encoder.SetEscapeHTML(false)
	if encoder.Encode(kept) != nil {
		return literal
	}
	return bytes.TrimSuffix(written.Bytes(), []byte("\n"))
}
