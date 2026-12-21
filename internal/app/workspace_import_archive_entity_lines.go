package app

import (
	"bufio"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"unicode/utf8"
)

// A page's text document comes in a bundle on a line of its own, its state
// in hexadecimal, twice its size, and a page edited and emptied very many
// times keeps a state of tens of MB. Read whole, decoded, encoded again and
// kept in the import's map, such a line was held several times over, so a
// bundle's lines were refused past 8 MiB — though the server that wrote the
// bundle wrote them, and a workspace with one such page couldn't be moved.
//
// Such a line is now read as it comes: its page and format as JSON, each
// state's hexadecimal only checked, and where it lies in the bundle kept in
// place of it; its texts are taken out of the state read from there, decoded
// as it is read (workspace_import_archive_prepare_text.go). A state may be as
// large as a share of the memory the server plans for, as taking the texts
// out holds the state and the document it makes. Any other line is read
// whole, up to a smaller share.

// workspaceImportArchiveYgoLineHead is how a text document's line begins as
// a bundle writes it; a line written otherwise is read whole.
const workspaceImportArchiveYgoLineHead = `{"kind":"` + workspaceExportItemYgo + `","value":{`

// workspaceImportArchiveLineWindowBytes is how much of a line read whole is
// read from the file at once.
const workspaceImportArchiveLineWindowBytes = 64 << 10

// workspaceImportArchiveLineBytes is the longest line read whole: a
// thirty-second of the memory planned for (16 MiB on 512 MiB, 64 MiB on
// 2 GiB), never under 8 MiB.
func workspaceImportArchiveLineBytes() int64 {
	limit, _ := serverMemoryLimit()
	return max(limit/32, workspaceImportArchiveDirectBytes)
}

// workspaceImportArchiveYgoStateBytes is the largest text document state a
// line may bring: a sixteenth of the memory planned for (32 MiB on 512 MiB,
// 128 MiB on 2 GiB), never under 4 MiB.
func workspaceImportArchiveYgoStateBytes() int64 {
	limit, _ := serverMemoryLimit()
	return max(limit/16, workspaceImportArchiveDirectBytes/2)
}

// readWorkspaceImportArchiveLine reads a line whole, up to limit bytes.
func readWorkspaceImportArchiveLine(
	file *os.File,
	dataOffset, entryBytes, logicalOffset, limit int64,
) ([]byte, error) {
	remaining := entryBytes - logicalOffset
	if remaining <= 0 || limit < 2 {
		return nil, workspaceImportInputError()
	}
	// A line's own window, as small as most lines: one of 1 MiB for each
	// line came to 10 GB allocated for a page of 10,000 blocks.
	reader := bufio.NewReaderSize(
		io.NewSectionReader(file, dataOffset+logicalOffset, min(remaining, limit+1)),
		int(min(remaining, limit+1, workspaceImportArchiveLineWindowBytes)),
	)
	line, err := reader.ReadBytes('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, workspaceImportInputError()
	}
	if int64(len(line)) > limit {
		return nil, workspaceImportInvalid(fmt.Sprintf("the line is longer than %d bytes", limit))
	}
	if len(line) < 2 || line[len(line)-1] != '\n' || !utf8.Valid(line[:len(line)-1]) {
		return nil, workspaceImportInvalid(workspaceImportArchiveLineShape)
	}
	return line, nil
}

// workspaceImportArchiveYgoPlace is where a state's hexadecimal lies in the
// bundle's file: its first digit's offset and its digits.
type workspaceImportArchiveYgoPlace struct {
	Offset int64 `json:"offset"`
	Digits int64 `json:"digits"`
}

// read decodes the state from the bundle's file at path.
func (place *workspaceImportArchiveYgoPlace) read(path string) ([]byte, error) {
	if place.Digits%2 != 0 || place.Digits < 0 || place.Offset < 0 {
		return nil, workspaceImportInputError()
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, workspaceImportStorageErrorAt(err, "archive-text-state-open")
	}
	defer file.Close()
	state := make([]byte, place.Digits/2)
	reader := hex.NewDecoder(bufio.NewReaderSize(
		io.NewSectionReader(file, place.Offset, place.Digits), workspaceExportReaderWindowBytes,
	))
	if _, err := io.ReadFull(reader, state); err != nil {
		return nil, workspaceImportInvalid("a text document's state isn't hexadecimal")
	}
	return state, nil
}

// workspaceImportArchiveYgoLineReader reads a text document's line from the
// bundle's file, from base, the line's first byte.
type workspaceImportArchiveYgoLineReader struct {
	reader *bufio.Reader
	base   int64
	at     int64
}

// errWorkspaceImportArchiveYgoLineOther marks a line not written the way a
// bundle writes one; it is read whole.
var errWorkspaceImportArchiveYgoLineOther = errors.New("a text document's line read whole")

// readWorkspaceImportArchiveYgoLine reads the entities' line at
// logicalOffset as it comes when it is a text document's line as a bundle
// writes it: the line's entity, its state's place in the file in place of
// its hexadecimal, and the line's length. A line that isn't is nil.
func readWorkspaceImportArchiveYgoLine(
	file *os.File,
	dataOffset, entryBytes, logicalOffset int64,
) (*workspaceImportArchiveEntity, int64, error) {
	remaining := entryBytes - logicalOffset
	head := [len(workspaceImportArchiveYgoLineHead)]byte{}
	if remaining <= int64(len(head)) {
		return nil, 0, nil
	}
	if _, err := file.ReadAt(head[:], dataOffset+logicalOffset); err != nil {
		return nil, 0, workspaceImportStorageErrorAt(err, "archive-entity-line-head")
	}
	if string(head[:]) != workspaceImportArchiveYgoLineHead {
		return nil, 0, nil
	}
	lines := &workspaceImportArchiveYgoLineReader{
		base: dataOffset + logicalOffset,
		reader: bufio.NewReaderSize(io.NewSectionReader(file, dataOffset+logicalOffset, remaining),
			workspaceExportReaderWindowBytes),
	}
	lines.discard(len(head))
	value, err := lines.value()
	if errors.Is(err, errWorkspaceImportArchiveYgoLineOther) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	return &workspaceImportArchiveEntity{Kind: workspaceExportItemYgo, Value: value}, lines.at, nil
}

// value reads the line's value after its head, to the line's end.
func (lines *workspaceImportArchiveYgoLineReader) value() (map[string]any, error) {
	value := map[string]any{}
	for first := true; ; first = false {
		sign, err := lines.byte()
		if err != nil {
			return nil, err
		}
		if sign == '}' {
			break
		}
		if !first {
			if sign != ',' {
				return nil, errWorkspaceImportArchiveYgoLineOther
			}
			if sign, err = lines.byte(); err != nil {
				return nil, err
			}
		}
		if sign != '"' {
			return nil, errWorkspaceImportArchiveYgoLineOther
		}
		key, err := lines.short('"')
		if err != nil {
			return nil, err
		}
		if sign, err := lines.byte(); err != nil || sign != ':' {
			return nil, errWorkspaceImportArchiveYgoLineOther
		}
		switch key {
		case "pageId":
			if sign, err := lines.byte(); err != nil || sign != '"' {
				return nil, errWorkspaceImportArchiveYgoLineOther
			}
			id, err := lines.short('"')
			if err != nil {
				return nil, err
			}
			value[key] = id
		case "formatVersion":
			raw, err := lines.number()
			if err != nil {
				return nil, err
			}
			version := 0
			if json.Unmarshal(raw, &version) != nil {
				return nil, errWorkspaceImportArchiveYgoLineOther
			}
			value[key] = version
		case "stateHex", "structuralStateHex":
			place, err := lines.state()
			if err != nil {
				return nil, err
			}
			if place.Digits > 0 {
				value[workspaceImportArchiveYgoPlaceKeys[key]] = place
			}
		default:
			return nil, errWorkspaceImportArchiveYgoLineOther
		}
	}
	if sign, err := lines.byte(); err != nil || sign != '}' {
		return nil, errWorkspaceImportArchiveYgoLineOther
	}
	if sign, err := lines.byte(); err != nil || sign != '\n' {
		return nil, errWorkspaceImportArchiveYgoLineOther
	}
	return value, nil
}

// workspaceImportArchiveYgoPlaceKeys names where a line's state is kept
// for the hexadecimal it was given as.
var workspaceImportArchiveYgoPlaceKeys = map[string]string{
	"stateHex": "stateAt", "structuralStateHex": "structuralStateAt",
}

// state reads past a state's hexadecimal, checking each digit, to its
// place; one larger than the server takes is refused.
func (lines *workspaceImportArchiveYgoLineReader) state() (workspaceImportArchiveYgoPlace, error) {
	if sign, err := lines.byte(); err != nil || sign != '"' {
		return workspaceImportArchiveYgoPlace{}, errWorkspaceImportArchiveYgoLineOther
	}
	place := workspaceImportArchiveYgoPlace{Offset: lines.base + lines.at}
	for {
		part, err := lines.reader.ReadSlice('"')
		lines.at += int64(len(part))
		digits := part
		if err == nil {
			digits = part[:len(part)-1]
		} else if !errors.Is(err, bufio.ErrBufferFull) {
			return place, workspaceImportInvalid(workspaceImportArchiveLineShape)
		}
		for _, digit := range digits {
			if !('0' <= digit && digit <= '9' || 'a' <= digit && digit <= 'f' || 'A' <= digit && digit <= 'F') {
				return place, errWorkspaceImportArchiveYgoLineOther
			}
		}
		place.Digits += int64(len(digits))
		if limit := workspaceImportArchiveYgoStateBytes(); place.Digits/2 > limit {
			return place, workspaceImportInvalid(fmt.Sprintf(
				"its text document is larger than the %d bytes a server with this memory takes", limit))
		}
		if err == nil {
			break
		}
	}
	if place.Digits%2 != 0 {
		return place, workspaceImportInvalid("a text document's state isn't hexadecimal")
	}
	return place, nil
}

// short reads a short JSON string's letters to its end; one with an escape
// is read as JSON reads it.
func (lines *workspaceImportArchiveYgoLineReader) short(end byte) (string, error) {
	raw := []byte{'"'}
	for len(raw) <= 4*maxGraphIdentifierLength {
		sign, err := lines.byte()
		if err != nil {
			return "", err
		}
		raw = append(raw, sign)
		if sign == '\\' {
			next, err := lines.byte()
			if err != nil {
				return "", err
			}
			raw = append(raw, next)
			continue
		}
		if sign == end {
			text := ""
			if !utf8.Valid(raw) || json.Unmarshal(raw, &text) != nil {
				return "", errWorkspaceImportArchiveYgoLineOther
			}
			return text, nil
		}
	}
	return "", errWorkspaceImportArchiveYgoLineOther
}

// number reads a JSON number's text.
func (lines *workspaceImportArchiveYgoLineReader) number() ([]byte, error) {
	raw := []byte{}
	for len(raw) < 32 {
		sign, err := lines.reader.ReadByte()
		if err != nil {
			return nil, workspaceImportInvalid(workspaceImportArchiveLineShape)
		}
		if sign == ',' || sign == '}' {
			_ = lines.reader.UnreadByte()
			return raw, nil
		}
		lines.at++
		raw = append(raw, sign)
	}
	return nil, errWorkspaceImportArchiveYgoLineOther
}

func (lines *workspaceImportArchiveYgoLineReader) byte() (byte, error) {
	sign, err := lines.reader.ReadByte()
	if err != nil {
		return 0, workspaceImportInvalid(workspaceImportArchiveLineShape)
	}
	lines.at++
	return sign, nil
}

func (lines *workspaceImportArchiveYgoLineReader) discard(count int) {
	discarded, _ := lines.reader.Discard(count)
	lines.at += int64(discarded)
}

// workspaceImportArchiveYgoState is a text document's state as its line
// gave it: in hexadecimal, or read from the bundle at path where the line
// left it; found says whether it gave one.
func workspaceImportArchiveYgoState(
	path, given string,
	place *workspaceImportArchiveYgoPlace,
) ([]byte, bool, error) {
	if place != nil {
		state, err := place.read(path)
		return state, true, err
	}
	if given == "" {
		return nil, false, nil
	}
	state, err := hex.DecodeString(given)
	if err != nil {
		return nil, true, workspaceImportInvalid("a text document's state isn't hexadecimal")
	}
	return state, true, nil
}
