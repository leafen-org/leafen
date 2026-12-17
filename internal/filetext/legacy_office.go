package filetext

import (
	"encoding/binary"
	"errors"
	"io"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

// The words of Office 97–2003 files are read as those of newer ones are
// (filetext.go). Each is a compound file, as an HWP 5 file is
// (hwp.go): a Word document keeps its text in pieces its table
// stream lists, a PowerPoint presentation in text records among its slides'
// records, an Excel workbook in a table of shared strings and in its cells
// and sheet names. A file locked by a password keeps its words; one older
// than Office 97 is not read. Everything a file says about lengths and
// places is checked against what it holds, as it may be broken or made to
// mislead.

func legacyOfficeText(kind string, source io.ReaderAt, size int64, collected *textCollector) error {
	file, err := openCompoundFile(source, size, collected)
	if err != nil {
		return err
	}
	switch kind {
	case "doc":
		return wordText(file, collected)
	case "xls":
		return excelText(file, collected)
	default:
		return powerPointText(file, collected)
	}
}

// legacyLines gathers decoded characters into lines for the collector.
type legacyLines struct {
	line      strings.Builder
	collected *textCollector
}

func (lines *legacyLines) put(character rune) {
	if character == '\n' {
		lines.flush()
		return
	}
	lines.line.WriteRune(character)
	if lines.line.Len() > 1<<16 {
		lines.flush()
	}
}

func (lines *legacyLines) flush() {
	lines.collected.add(lines.line.String())
	lines.line.Reset()
}

const (
	wordIdentifier   = 0xa5ec
	wordFirstFib97   = 0x00c1
	wordEncrypted    = 0x0100
	wordTableOne     = 0x0200
	wordPieceSqueeze = 0x40000000
	// wordMaxFieldDepth is how deep fields nest before one is only counted.
	wordMaxFieldDepth = 64
	// wordCharactersAtOnce are the characters between looks at the budget.
	wordCharactersAtOnce = 1 << 12
)

// wordText reads a Word 97–2003 document's pieces of text in their order,
// leaving out field codes, keeping what the fields show.
func wordText(file *compoundFile, collected *textCollector) error {
	document, err := file.stream("WordDocument")
	if err != nil {
		return err
	}
	if len(document) < 0x1aa || binary.LittleEndian.Uint16(document) != wordIdentifier {
		return errors.New("not a Word document")
	}
	flags := binary.LittleEndian.Uint16(document[0x0a:])
	if flags&wordEncrypted != 0 {
		return nil
	}
	if binary.LittleEndian.Uint16(document[2:]) < wordFirstFib97 {
		return errors.New("a Word document older than Word 97")
	}
	tableName := "0Table"
	if flags&wordTableOne != 0 {
		tableName = "1Table"
	}
	table, err := file.stream(tableName)
	if err != nil {
		return err
	}
	clxAt, clxLength := uint64(binary.LittleEndian.Uint32(document[0x1a2:])), uint64(binary.LittleEndian.Uint32(document[0x1a6:]))
	if clxLength == 0 || clxAt+clxLength > uint64(len(table)) {
		return errors.New("the Word document's piece table is outside its table stream")
	}
	clx := table[clxAt : clxAt+clxLength]
	// The formatting entries come before the piece table.
	at := 0
	for at < len(clx) && clx[at] == 0x01 {
		if at+3 > len(clx) {
			return errors.New("the Word document's piece table is broken")
		}
		at += 3 + int(binary.LittleEndian.Uint16(clx[at+1:]))
	}
	if at+5 > len(clx) || clx[at] != 0x02 {
		return errors.New("the Word document has no piece table")
	}
	plcLength := uint64(binary.LittleEndian.Uint32(clx[at+1:]))
	if uint64(at+5)+plcLength > uint64(len(clx)) || plcLength < 16 {
		return errors.New("the Word document's piece table is broken")
	}
	plc := clx[at+5 : uint64(at+5)+plcLength]
	pieces := (len(plc) - 4) / 12
	lines := &legacyLines{collected: collected}
	// Fields nest: a code runs from 0x13 to 0x14, what it shows to 0x15.
	// The open fields are kept 64 deep, coding counting those still in their
	// code; a field begun past that depth is counted only, its characters
	// left out until it ends.
	fields, coding, beyond := make([]bool, 0, wordMaxFieldDepth), 0, 0
	put := func(character rune) {
		switch {
		case character == 0x13 && len(fields) < wordMaxFieldDepth && beyond == 0:
			fields = append(fields, true)
			coding++
		case character == 0x13:
			beyond++
		case character == 0x14 && beyond == 0 && len(fields) > 0 && fields[len(fields)-1]:
			fields[len(fields)-1] = false
			coding--
		case character == 0x15 && beyond > 0:
			beyond--
		case character == 0x15 && len(fields) > 0:
			if fields[len(fields)-1] {
				coding--
			}
			fields = fields[:len(fields)-1]
		case character == 0x14 || character == 0x15 || coding > 0 || beyond > 0:
		case character == 0x0d || character == 0x07 || character == 0x0b || character == 0x0c:
			lines.put('\n')
		case character == 0x09 || character == 0xa0:
			lines.put(' ')
		case character == 0x1e:
			lines.put('-')
		case character < 0x20:
		default:
			lines.put(character)
		}
	}
	// Each piece's characters count against the file's budget, two bytes
	// each, however often the pieces name the same text.
	for piece := 0; piece < pieces && !collected.done(); piece++ {
		start, end := binary.LittleEndian.Uint32(plc[piece*4:]), binary.LittleEndian.Uint32(plc[piece*4+4:])
		if end <= start {
			continue
		}
		count := uint64(end - start)
		descriptor := plc[4*(pieces+1)+piece*8:]
		at := binary.LittleEndian.Uint32(descriptor[2:])
		if at&wordPieceSqueeze != 0 {
			offset := uint64(at&^wordPieceSqueeze) / 2
			if offset+count > uint64(len(document)) {
				collected.fail(errors.New("a Word document piece is outside the document"))
				continue
			}
			for index, character := range document[offset : offset+count] {
				if index%wordCharactersAtOnce == 0 {
					if collected.done() {
						break
					}
					collected.spend(2 * min(wordCharactersAtOnce, int(count)-index))
				}
				put(charmap.Windows1252.DecodeByte(character))
			}
		} else {
			offset := uint64(at)
			if offset+count*2 > uint64(len(document)) {
				collected.fail(errors.New("a Word document piece is outside the document"))
				continue
			}
			units := document[offset : offset+count*2]
			for index := 0; index+1 < len(units); index += 2 {
				if index%(2*wordCharactersAtOnce) == 0 {
					if collected.done() {
						break
					}
					collected.spend(min(2*wordCharactersAtOnce, len(units)-index))
				}
				character := rune(binary.LittleEndian.Uint16(units[index:]))
				if utf16.IsSurrogate(character) && index+3 < len(units) {
					if pair := utf16.DecodeRune(character, rune(binary.LittleEndian.Uint16(units[index+2:]))); pair != utf8.RuneError {
						character = pair
						index += 2
					}
				}
				put(character)
			}
		}
	}
	lines.flush()
	return nil
}

const (
	powerPointMainMaster    = 0x03f8
	powerPointTextChars     = 0x0fa0
	powerPointTextBytes     = 0x0fa8
	powerPointEncryptedUser = 0xf3d1c4df
)

// powerPointText reads a PowerPoint 97–2003 presentation's text records in
// their order — the slides' and the notes' — leaving out the masters'
// placeholder text.
func powerPointText(file *compoundFile, collected *textCollector) error {
	if user, err := file.stream("Current User"); err == nil && len(user) >= 16 &&
		binary.LittleEndian.Uint32(user[12:]) == powerPointEncryptedUser {
		return nil
	}
	stream, err := file.stream("PowerPoint Document")
	if err != nil {
		return err
	}
	lines := &legacyLines{collected: collected}
	var walk func(start, end, depth int)
	walk = func(start, end, depth int) {
		for at := start; at+8 <= end && !collected.done(); {
			// Each record's head counts against the file's budget, however
			// deep its containers nest.
			collected.spend(8)
			version, kind := binary.LittleEndian.Uint16(stream[at:]), binary.LittleEndian.Uint16(stream[at+2:])
			body, length := at+8, int(binary.LittleEndian.Uint32(stream[at+4:]))
			if length < 0 || length > end-body {
				return
			}
			switch {
			case version&0x0f == 0x0f && kind != powerPointMainMaster:
				if depth >= 64 {
					collected.cut = true
				} else {
					walk(body, body+length, depth+1)
				}
			case kind == powerPointTextChars:
				units := make([]uint16, length/2)
				for index := range units {
					units[index] = binary.LittleEndian.Uint16(stream[body+index*2:])
				}
				powerPointLine(lines, []rune(string(utf16.Decode(units))))
			case kind == powerPointTextBytes:
				characters := make([]rune, length)
				for index, character := range stream[body : body+length] {
					characters[index] = rune(character)
				}
				powerPointLine(lines, characters)
			}
			at = body + length
		}
	}
	walk(0, len(stream), 0)
	lines.flush()
	return nil
}

// powerPointLine puts a text record's characters, its paragraphs and
// vertical tabs breaking lines.
func powerPointLine(lines *legacyLines, characters []rune) {
	for _, character := range characters {
		switch {
		case character == '\r' || character == 0x0b:
			lines.put('\n')
		case character == '\t':
			lines.put(' ')
		case character < 0x20:
		default:
			lines.put(character)
		}
	}
	lines.put('\n')
}
