package app

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
)

// A moved workspace's history file is read as it comes, never a line at a
// time: a checkpoint's line holds a whole page several times over, base64
// in JSON, and read whole, decoded and then unpacked it held five times its
// length (2026-12-21: a 56 MB line took a 512 MiB server past its memory).
// Each column a checkpoint or an event keeps is read from the file straight
// into the bytes it is kept as, sized from its length before it is read, and
// the rest of a line — its page, a version, a span, a bookmark — as JSON, as
// it always was. What a line holds is the columns it keeps, as they are
// kept.

// workspaceMoveHistoryReader reads the file's lines from an offset.
type workspaceMoveHistoryReader struct {
	file   *os.File
	reader *bufio.Reader
	// at is the offset in the file of the reader's next byte; start, of the
	// line's first.
	at, start int64
}

func newWorkspaceMoveHistoryReader(file *os.File, offset int64) *workspaceMoveHistoryReader {
	return &workspaceMoveHistoryReader{file: file, at: offset,
		reader: bufio.NewReaderSize(io.NewSectionReader(file, offset, math.MaxInt64-offset), 1<<20)}
}

var errWorkspaceMoveHistoryLine = workspaceImportInvalid("a line of the moved workspace's history isn't one Leafen reads")

// next is the next line and its length; io.EOF where the file ends.
func (lines *workspaceMoveHistoryReader) next() (workspaceMoveHistoryLine, int64, error) {
	lines.start = lines.at
	entry := workspaceMoveHistoryLine{}
	if _, err := lines.reader.Peek(1); errors.Is(err, io.EOF) {
		return entry, 0, io.EOF
	}
	err := lines.object(func(key string) error {
		switch key {
		case "page":
			return lines.text(&entry.Page)
		case "end":
			return lines.text(&entry.End)
		case "checkpoint":
			return lines.checkpoint(&entry.Checkpoint)
		case "event":
			return lines.event(&entry.Event)
		case "version":
			return lines.value(&entry.Version)
		case "blockSpan":
			return lines.value(&entry.BlockSpan)
		case "textSpan":
			return lines.value(&entry.TextSpan)
		case "bookmark":
			return lines.value(&entry.Bookmark)
		}
		return lines.skip(nil)
	})
	if err != nil {
		return entry, 0, err
	}
	if sign, err := lines.sign(); errors.Is(err, io.EOF) {
		return entry, 0, workspaceImportInvalid("the moved workspace's history doesn't end with a line")
	} else if err != nil || sign != '\n' {
		return entry, 0, errors.Join(errWorkspaceMoveHistoryLine, err)
	}
	return entry, lines.at - lines.start, nil
}

// checkpoint reads a checkpoint's row, its columns as they are kept.
func (lines *workspaceMoveHistoryReader) checkpoint(into **workspaceMoveHistoryCheckpoint) error {
	if null, err := lines.null(); null || err != nil {
		return err
	}
	row := &workspaceMoveHistoryCheckpoint{}
	*into = row
	return lines.object(func(key string) error {
		switch key {
		case "versionCursor":
			return lines.value(&row.VersionCursor)
		case "createdAt":
			return lines.value(&row.CreatedAt)
		case "pageJson":
			return lines.bytes(&row.PageJSON)
		case "blocksJson":
			return lines.bytes(&row.BlocksJSON)
		case "structuralState":
			return lines.bytes(&row.StructuralState)
		case "collaborationState":
			return lines.bytes(&row.CollaborationState)
		case "databasesJson":
			return lines.bytes(&row.DatabasesJSON)
		}
		return lines.skip(nil)
	})
}

// event reads an event's row, its payload as it is kept.
func (lines *workspaceMoveHistoryReader) event(into **workspaceMoveHistoryEvent) error {
	if null, err := lines.null(); null || err != nil {
		return err
	}
	row := &workspaceMoveHistoryEvent{}
	*into = row
	return lines.object(func(key string) error {
		switch key {
		case "versionCursor":
			return lines.value(&row.VersionCursor)
		case "createdAt":
			return lines.value(&row.CreatedAt)
		case "kind":
			return lines.text(&row.Kind)
		case "payload":
			return lines.bytes(&row.Payload)
		}
		return lines.skip(nil)
	})
}

// object reads a JSON object, each member's value by member after its key.
func (lines *workspaceMoveHistoryReader) object(member func(key string) error) error {
	if sign, err := lines.sign(); err != nil || sign != '{' {
		return errors.Join(errWorkspaceMoveHistoryLine, err)
	}
	for first := true; ; first = false {
		sign, err := lines.sign()
		if err != nil {
			return errors.Join(errWorkspaceMoveHistoryLine, err)
		}
		if sign == '}' {
			return nil
		}
		if !first {
			if sign != ',' {
				return errWorkspaceMoveHistoryLine
			}
			if sign, err = lines.sign(); err != nil {
				return errors.Join(errWorkspaceMoveHistoryLine, err)
			}
		}
		if sign != '"' {
			return errWorkspaceMoveHistoryLine
		}
		_ = lines.back()
		key := ""
		if err := lines.text(&key); err != nil {
			return err
		}
		if sign, err := lines.sign(); err != nil || sign != ':' {
			return errors.Join(errWorkspaceMoveHistoryLine, err)
		}
		if err := member(key); err != nil {
			return err
		}
	}
}

// bytes reads a base64 string into the bytes it says, sized before they
// are read: its length is found first, then it is read again from the
// file, decoding as it goes.
func (lines *workspaceMoveHistoryReader) bytes(into *[]byte) error {
	if null, err := lines.null(); null || err != nil {
		return err
	}
	if sign, err := lines.sign(); err != nil || sign != '"' {
		return errors.Join(errWorkspaceMoveHistoryLine, err)
	}
	from, length := lines.at, int64(0)
	for {
		part, err := lines.slice('"')
		length += int64(len(part))
		if err == nil {
			length--
			break
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return errors.Join(errWorkspaceMoveHistoryLine, err)
		}
	}
	if length%4 != 0 {
		return errWorkspaceMoveHistoryLine
	}
	size := length / 4 * 3
	if length > 0 {
		var last [2]byte
		if _, err := lines.file.ReadAt(last[:], from+length-2); err != nil {
			return workspaceImportStorageError(err)
		}
		for _, sign := range last {
			if sign == '=' {
				size--
			}
		}
	}
	value := make([]byte, size)
	decoder := base64.NewDecoder(base64.StdEncoding, io.NewSectionReader(lines.file, from, length))
	if _, err := io.ReadFull(decoder, value); err != nil {
		return errors.Join(errWorkspaceMoveHistoryLine, err)
	}
	if read, _ := decoder.Read(make([]byte, 1)); read > 0 {
		return errWorkspaceMoveHistoryLine
	}
	*into = value
	return nil
}

// text reads a JSON string; value, any other JSON value: each as
// json.Unmarshal reads it.
func (lines *workspaceMoveHistoryReader) text(into *string) error {
	return lines.value(into)
}

func (lines *workspaceMoveHistoryReader) value(into any) error {
	raw := []byte{}
	if err := lines.skip(&raw); err != nil {
		return err
	}
	if json.Unmarshal(raw, into) != nil {
		return errWorkspaceMoveHistoryLine
	}
	return nil
}

// null reads a null where one is next.
func (lines *workspaceMoveHistoryReader) null() (bool, error) {
	sign, err := lines.sign()
	if err != nil {
		return false, errors.Join(errWorkspaceMoveHistoryLine, err)
	}
	_ = lines.back()
	if sign != 'n' {
		return false, nil
	}
	raw := []byte{}
	if err := lines.skip(&raw); err != nil || string(raw) != "null" {
		return false, errors.Join(errWorkspaceMoveHistoryLine, err)
	}
	return true, nil
}

// skip reads past the next JSON value, keeping its text in kept if given.
func (lines *workspaceMoveHistoryReader) skip(kept *[]byte) error {
	keep := func(part ...byte) {
		if kept != nil {
			*kept = append(*kept, part...)
		}
	}
	depth := 0
	for {
		sign, err := lines.sign()
		if err != nil {
			return errors.Join(errWorkspaceMoveHistoryLine, err)
		}
		switch sign {
		case '"':
			keep(sign)
			for escaped := false; ; {
				part, err := lines.slice('"')
				keep(part...)
				if err != nil && !errors.Is(err, bufio.ErrBufferFull) {
					return errors.Join(errWorkspaceMoveHistoryLine, err)
				}
				body := part
				if err == nil {
					body = part[:len(part)-1]
				}
				for _, letter := range body {
					escaped = letter == '\\' && !escaped
				}
				if err == nil && !escaped {
					break
				}
				if err == nil {
					escaped = false
				}
			}
		case '{', '[':
			keep(sign)
			depth++
			continue
		case '}', ']':
			if depth == 0 {
				return errWorkspaceMoveHistoryLine
			}
			keep(sign)
			depth--
		case ',', ':':
			if depth == 0 {
				return errWorkspaceMoveHistoryLine
			}
			keep(sign)
			continue
		case '\n':
			return errWorkspaceMoveHistoryLine
		default:
			// A number, true, false or null, to the sign after it.
			keep(sign)
			for {
				next, err := lines.byte()
				if err != nil {
					return errors.Join(errWorkspaceMoveHistoryLine, err)
				}
				if next == ',' || next == '}' || next == ']' || next == ':' || next == '\n' || isJSONSpace(next) {
					_ = lines.back()
					break
				}
				keep(next)
			}
		}
		if depth == 0 {
			return nil
		}
	}
}

// sign is the next byte past JSON's spaces.
func (lines *workspaceMoveHistoryReader) sign() (byte, error) {
	for {
		next, err := lines.byte()
		if err != nil || !isJSONSpace(next) {
			return next, err
		}
	}
}

func isJSONSpace(sign byte) bool { return sign == ' ' || sign == '\t' || sign == '\r' }

func (lines *workspaceMoveHistoryReader) byte() (byte, error) {
	if err := lines.within(1); err != nil {
		return 0, err
	}
	next, err := lines.reader.ReadByte()
	if err == nil {
		lines.at++
	}
	return next, err
}

func (lines *workspaceMoveHistoryReader) back() error {
	err := lines.reader.UnreadByte()
	if err == nil {
		lines.at--
	}
	return err
}

func (lines *workspaceMoveHistoryReader) slice(delimiter byte) ([]byte, error) {
	part, err := lines.reader.ReadSlice(delimiter)
	lines.at += int64(len(part))
	if within := lines.within(0); within != nil {
		return nil, within
	}
	return part, err
}

// within refuses a line longer than a line may be.
func (lines *workspaceMoveHistoryReader) within(more int64) error {
	if lines.at+more-lines.start > workspaceMoveHistoryLineBytes {
		return workspaceImportInvalid("a line of the moved workspace's history is too long")
	}
	return nil
}
