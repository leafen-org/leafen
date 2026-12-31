package bringin

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"
)

// The files of before the office documents that are ZIPs — doc, xls, ppt, hwp,
// a Windows installer — are small file systems of their own (OLE compound
// files). What they hold is told by the names in their directory, and where
// those don't say, by the first of what is in them.

const oleMagic = "\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1"

const (
	oleEnd = 0xfffffffe // the last sector of a chain
	// oleSectorsMost and oleStreamMost bound what is read of one.
	oleSectorsMost = 1 << 20
	oleStreamMost  = 64 << 20
)

// installers are the root IDs of the Windows installer's files: a package, a patch and a transform.
var installers = []string{"\x84\x10\x0c\x00", "\x86\x10\x0c\x00", "\x82\x10\x0c\x00"}

const installerRest = "\x00\x00\x00\x00\xc0\x00\x00\x00\x00\x00\x00\x46"

var errOLE = errors.New("share file: a document’s own file system doesn’t read")

type oleFile struct {
	source     io.ReaderAt
	size       int64
	sector     int64
	small      int64
	smallUnder int64
	next       []uint32
	smallNext  []uint32
	// smallIn holds the small streams.
	smallIn []byte
	entries []oleEntry
}

type oleEntry struct {
	name  string
	kind  byte // 1 a storage, 2 a stream, 5 the root
	class string
	start uint32
	size  int64
}

// oleRisky says why one is risky. One that doesn't read, or is shut with a
// password, can't be looked into.
func oleRisky(source io.ReaderAt, size int64) RiskyKind {
	file, err := openOLE(source, size)
	if err != nil {
		return RiskyPacked
	}
	hangul := file.has("FileHeader") && file.has("DocInfo")
	for _, one := range file.entries {
		if one.kind == 5 && slices.ContainsFunc(installers, func(begins string) bool { return one.class == begins+installerRest }) {
			return RiskyProgram
		}
	}
	for _, one := range file.entries {
		switch strings.ToLower(one.name) {
		case "encryptedpackage":
			return RiskyPacked
		case "_vba_project", "_vba_project_cur", "macros", "vba", "vbaproject.bin":
			return RiskyMacro
		case "defaultjscript":
			if hangul && file.hangulScript(one) {
				return RiskyMacro
			}
		case "workbook", "book":
			if one.kind == 2 && file.sheetMacros(one) {
				return RiskyMacro
			}
		case "powerpoint document":
			if one.kind == 2 && file.slideMacros(one) {
				return RiskyMacro
			}
		}
	}
	return ""
}

func (file *oleFile) has(name string) bool {
	return slices.ContainsFunc(file.entries, func(one oleEntry) bool { return one.name == name })
}

func openOLE(source io.ReaderAt, size int64) (*oleFile, error) {
	head := make([]byte, 512)
	if n, _ := source.ReadAt(head, 0); n < len(head) {
		return nil, errOLE
	}
	shift, smallShift := binary.LittleEndian.Uint16(head[30:]), binary.LittleEndian.Uint16(head[32:])
	if (shift != 9 && shift != 12) || smallShift != 6 {
		return nil, errOLE
	}
	file := &oleFile{source: source, size: size, sector: 1 << shift, small: 1 << smallShift, smallUnder: int64(binary.LittleEndian.Uint32(head[56:]))}
	// Where the table of what follows each sector is: 109 places in the header, more in a chain of their own.
	tables := []uint32{}
	for at := 76; at < 512; at += 4 {
		tables = append(tables, binary.LittleEndian.Uint32(head[at:]))
	}
	for more, seen := binary.LittleEndian.Uint32(head[68:]), 0; more < oleEnd; seen++ {
		if int64(seen)*file.sector > size || seen > oleSectorsMost/128 {
			return nil, errOLE
		}
		held, err := file.read(more)
		if err != nil {
			return nil, err
		}
		for at := 0; at < len(held)-4; at += 4 {
			tables = append(tables, binary.LittleEndian.Uint32(held[at:]))
		}
		more = binary.LittleEndian.Uint32(held[len(held)-4:])
	}
	for _, table := range tables {
		if table >= oleEnd-2 {
			continue
		}
		held, err := file.read(table)
		if err != nil || len(file.next) > oleSectorsMost*8 {
			return nil, errOLE
		}
		for at := 0; at < len(held); at += 4 {
			file.next = append(file.next, binary.LittleEndian.Uint32(held[at:]))
		}
	}
	directory, err := file.chain(binary.LittleEndian.Uint32(head[48:]), oleStreamMost)
	if err != nil {
		return nil, err
	}
	for ; len(directory) >= 128; directory = directory[128:] {
		if directory[66] == 0 {
			continue
		}
		letters := make([]uint16, 0, 32)
		for at := 0; at < min(int(binary.LittleEndian.Uint16(directory[64:])), 64)-2; at += 2 {
			letters = append(letters, binary.LittleEndian.Uint16(directory[at:]))
		}
		held := int64(binary.LittleEndian.Uint64(directory[120:]))
		if file.sector == 512 {
			held &= 0xffffffff
		}
		file.entries = append(file.entries, oleEntry{name: string(utf16.Decode(letters)), kind: directory[66], class: string(directory[80:96]),
			start: binary.LittleEndian.Uint32(directory[116:]), size: held})
	}
	if len(file.entries) == 0 || file.entries[0].kind != 5 {
		return nil, errOLE
	}
	if first := binary.LittleEndian.Uint32(head[60:]); first < oleEnd {
		held, err := file.chain(first, oleStreamMost)
		if err != nil {
			return nil, err
		}
		for at := 0; at+4 <= len(held); at += 4 {
			file.smallNext = append(file.smallNext, binary.LittleEndian.Uint32(held[at:]))
		}
		if file.smallIn, err = file.chain(file.entries[0].start, oleStreamMost); err != nil {
			return nil, err
		}
	}
	return file, nil
}

// read reads a sector. The last may be cut short, as some programs leave it.
func (file *oleFile) read(sector uint32) ([]byte, error) {
	at := (int64(sector) + 1) * file.sector
	if at >= file.size {
		return nil, errOLE
	}
	held := make([]byte, file.sector)
	if n, _ := file.source.ReadAt(held[:min(file.sector, file.size-at)], at); int64(n) < min(file.sector, file.size-at) {
		return nil, errOLE
	}
	return held, nil
}

// chain reads the sectors from one on, to most bytes.
func (file *oleFile) chain(sector uint32, most int64) ([]byte, error) {
	held := []byte{}
	for steps := 0; sector < oleEnd && int64(len(held)) < most; steps++ {
		if int64(sector) >= int64(len(file.next)) || steps > len(file.next) {
			return nil, errOLE
		}
		one, err := file.read(sector)
		if err != nil {
			return nil, err
		}
		held, sector = append(held, one...), file.next[sector]
	}
	return held, nil
}

// stream reads what a name holds, to oleStreamMost bytes.
func (file *oleFile) stream(one oleEntry) ([]byte, error) {
	most := min(one.size, oleStreamMost)
	if one.size >= file.smallUnder {
		held, err := file.chain(one.start, most)
		if err == nil && int64(len(held)) < most {
			err = errOLE
		}
		return held[:min(int64(len(held)), most)], err
	}
	held := make([]byte, 0, one.size)
	for sector := one.start; int64(len(held)) < most; {
		if int64(sector) >= int64(len(file.smallNext)) || (int64(sector)+1)*file.small > int64(len(file.smallIn)) {
			return nil, errOLE
		}
		held = append(held, file.smallIn[int64(sector)*file.small:(int64(sector)+1)*file.small]...)
		sector = file.smallNext[sector]
	}
	return held[:most], nil
}

// sheetMacros says whether an old workbook has a sheet of macros of the time
// before Visual Basic, or can't be told: its records come one after another,
// each sheet's before the end of the first part.
func (file *oleFile) sheetMacros(one oleEntry) bool {
	held, err := file.stream(one)
	if err != nil {
		return true
	}
	for len(held) >= 4 {
		kind, length := binary.LittleEndian.Uint16(held), int(binary.LittleEndian.Uint16(held[2:]))
		held = held[4:]
		if length > len(held) {
			return true
		}
		switch kind {
		case 0x0a: // the end of the first part
			return false
		case 0x2f: // a password: what follows doesn't read
			return true
		case 0x85: // a sheet: where it is, whether it is hidden, what it is
			if length >= 6 && held[5] == 1 {
				return true
			}
		}
		held = held[length:]
	}
	return false
}

// slideMacros says whether an old presentation says it has macros, whose own
// storage is packed out of sight of the directory's names.
func (file *oleFile) slideMacros(one oleEntry) bool {
	held, err := file.stream(one)
	if err != nil || one.size > oleStreamMost {
		return true
	}
	atom := []byte("\x02\x00\x00\x04\x0c\x00\x00\x00")
	for {
		at := bytes.Index(held, atom)
		if at < 0 || at+16 > len(held) {
			return false
		}
		if binary.LittleEndian.Uint32(held[at+12:]) != 0 {
			return true
		}
		held = held[at+1:]
	}
}

// hangulScript says whether a Hangul document has a script someone wrote, or
// can't be told. Every such document has one, of four texts, each after its
// length: empty, or what the program puts there, which does nothing.
func (file *oleFile) hangulScript(one oleEntry) bool {
	held, err := file.stream(one)
	if err != nil {
		return true
	}
	if unpacked, err := io.ReadAll(io.LimitReader(flate.NewReader(bytes.NewReader(held)), 4<<20)); err == nil && len(unpacked) > 0 {
		held = unpacked
	}
	script := strings.Builder{}
	for range 4 {
		if len(held) < 4 {
			return true
		}
		length := int64(binary.LittleEndian.Uint32(held)) * 2
		if held = held[4:]; length > int64(len(held)) {
			return true
		}
		letters := make([]uint16, 0, length/2)
		for at := int64(0); at < length; at += 2 {
			letters = append(letters, binary.LittleEndian.Uint16(held[at:]))
		}
		script.WriteString(string(utf16.Decode(letters)) + "\n")
		held = held[length:]
	}
	left := hangulComment.ReplaceAllString(script.String(), "")
	return hangulDefault.ReplaceAllString(strings.Join(strings.Fields(left), ""), "") != ""
}

var (
	hangulComment = regexp.MustCompile("//[^\n\r\u2028\u2029]*")
	// What the program puts there: two names, and functions that do nothing.
	hangulDefault = regexp.MustCompile(`^varDocuments=XHwpDocuments;varDocument=Documents\.Active_XHwpDocument;|functionOnDocument_\w+\(\)\{\}`)
)
