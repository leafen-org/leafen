package filetext

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"io"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
)

// The words of Hangul documents are read as those of Office files are
// (filetext.go): an HWPX file is a zip of XML sections, whose
// paragraphs' runs hold the text; an HWP 5 file is a compound file whose
// BodyText sections hold records, compressed unless the header says not, and
// whose paragraph text records hold the text with its controls among it. A
// file locked by a password keeps its words; one saved for distribution, which
// anyone opens, is read (hwp_distributed.go).

// hwpxText reads an HWPX file's sections in their numbers' order, a
// section that fails kept as the file's failure and the rest read.
func hwpxText(archive *zip.Reader, collected *textCollector) error {
	sections := map[int]*zip.File{}
	for name, file := range zipParts(archive) {
		number, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(name, "Contents/section"), ".xml"))
		if err == nil && strings.HasPrefix(name, "Contents/section") && number >= 0 {
			sections[number] = file
		}
	}
	for _, number := range slices.Sorted(maps.Keys(sections)) {
		if collected.done() {
			break
		}
		reader, err := sections[number].Open()
		if err != nil {
			collected.fail(err)
			continue
		}
		collected.fail(xmlText(collected.part(reader), map[string]bool{"t": true}, map[string]bool{"p": true}, "", collected))
		reader.Close()
	}
	return nil
}

// hwpSignature is what an HWP file's header starts with.
const hwpSignature = "HWP Document File"

const (
	hwpTagParaText      = 67
	hwpHeaderCompressed = 1 << 0
	hwpHeaderPassword   = 1 << 1
	hwpHeaderDistribute = 1 << 2
	hwpMaxSections      = 4096
)

// hwpText reads an HWP 5 file's sections in their order.
func hwpText(source io.ReaderAt, size int64, collected *textCollector) error {
	file, err := openCompoundFile(source, size, collected)
	if err != nil {
		return err
	}
	header, err := file.stream("FileHeader")
	if err != nil {
		return err
	}
	if len(header) < 40 || !bytes.HasPrefix(header, []byte(hwpSignature)) {
		return errors.New("not an HWP 5 file")
	}
	properties := binary.LittleEndian.Uint32(header[36:40])
	if hwpShut(header) {
		return nil
	}
	prefix := "BodyText/Section"
	if properties&hwpHeaderDistribute != 0 {
		prefix = hwpDistributePrefix
	}
	// The sections in their numbers' order, a section that fails kept as the
	// file's failure and the rest read; past hwpMaxSections the file is
	// read in part.
	numbers := []int{}
	for path := range file.pathsToStream {
		if number, err := strconv.Atoi(strings.TrimPrefix(path, prefix)); err == nil && number >= 0 && strings.HasPrefix(path, prefix) {
			numbers = append(numbers, number)
		}
	}
	if len(numbers) == 0 {
		return errors.New("an HWP file with no section")
	}
	slices.Sort(numbers)
	if len(numbers) > hwpMaxSections {
		numbers, collected.cut = numbers[:hwpMaxSections], true
	}
	for _, number := range numbers {
		if collected.done() {
			break
		}
		section, err := file.stream(prefix + strconv.Itoa(number))
		if err == nil && prefix == hwpDistributePrefix {
			section, err = hwpDistributed(section)
		}
		if err != nil {
			collected.fail(err)
			continue
		}
		var records io.ReadCloser = io.NopCloser(bytes.NewReader(section))
		if properties&hwpHeaderCompressed != 0 {
			records = flate.NewReader(bytes.NewReader(section))
		}
		collected.fail(hwpSectionText(collected.part(records), collected))
		records.Close()
	}
	return nil
}

// hwpSectionText reads a section's paragraph text records.
func hwpSectionText(records io.Reader, collected *textCollector) error {
	var word [4]byte
	for !collected.done() {
		if _, err := io.ReadFull(records, word[:]); err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				return nil
			}
			return err
		}
		header := binary.LittleEndian.Uint32(word[:])
		tag, length := header&0x3ff, int64(header>>20)
		if length == 0xfff {
			if _, err := io.ReadFull(records, word[:]); err != nil {
				return nil
			}
			length = int64(binary.LittleEndian.Uint32(word[:]))
		}
		if length > maxPartBytes {
			return errors.New("an HWP record is too large")
		}
		if tag != hwpTagParaText {
			if _, err := io.CopyN(io.Discard, records, length); err != nil {
				return nil
			}
			continue
		}
		// The record's length is the file's word: its bytes are read as they
		// come, not set aside first.
		body, err := io.ReadAll(io.LimitReader(records, length))
		if err != nil || int64(len(body)) < length {
			return nil
		}
		collected.add(hwpParagraphText(body))
	}
	return nil
}

// hwpParagraphText decodes a paragraph's UTF-16 text, leaving out its
// controls: an inline or extended control takes eight units, a character
// control one; a line break, a tab and a fixed space read as themselves.
func hwpParagraphText(body []byte) string {
	units := make([]uint16, 0, len(body)/2)
	for index := 0; index+1 < len(body); {
		unit := binary.LittleEndian.Uint16(body[index:])
		switch {
		case unit >= 32:
			units = append(units, unit)
			index += 2
		case unit == 10 || unit == 13:
			units = append(units, '\n')
			index += 2
		case unit == 9:
			units = append(units, ' ')
			index += 16
		case unit == 30 || unit == 31:
			units = append(units, ' ')
			index += 2
		case unit == 0 || unit >= 24:
			index += 2
		default:
			index += 16
		}
	}
	return string(utf16.Decode(units))
}

var errCompoundStreamMissing = errors.New("no such stream in the compound file")

const (
	compoundEndOfChain   = 0xfffffffe
	compoundMaxDirectory = 1 << 16
)

var compoundSignature = []byte{0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1}

// compoundFile reads the streams of a compound file, as an HWP 5 file is
// kept: sectors chained by an allocation table, small streams in a mini
// stream with its own table, and a directory of named entries.
type compoundFile struct {
	source        io.ReaderAt
	size          int64
	sectorSize    int64
	miniSize      int64
	miniCutoff    uint64
	fat, miniFAT  []uint32
	miniStream    []byte
	entries       []compoundEntry
	pathsToStream map[string]int
	// collected keeps the budget the file's sectors are read against.
	collected *textCollector
}

type compoundEntry struct {
	name               string
	kind               byte
	left, right, child uint32
	start              uint32
	length             uint64
}

func openCompoundFile(source io.ReaderAt, size int64, collected *textCollector) (*compoundFile, error) {
	header := make([]byte, 512)
	if _, err := source.ReadAt(header, 0); err != nil {
		return nil, err
	}
	if !bytes.Equal(header[:8], compoundSignature) {
		return nil, errors.New("not a compound file")
	}
	sectorShift, miniShift := binary.LittleEndian.Uint16(header[0x1e:]), binary.LittleEndian.Uint16(header[0x20:])
	if sectorShift != 9 && sectorShift != 12 || miniShift != 6 {
		return nil, errors.New("unknown compound file sector size")
	}
	file := &compoundFile{
		source: source, size: size, sectorSize: 1 << sectorShift, miniSize: 1 << miniShift,
		miniCutoff: uint64(binary.LittleEndian.Uint32(header[0x38:])), collected: collected,
	}
	// The allocation table's sectors: the header's first 109, then a chain.
	// The table holds an entry a sector of the file, so it takes no more of
	// its sectors than that: a chain that names more — one that names its
	// own sector over and over — would only grow it.
	perSector := int(file.sectorSize / 4)
	fileSectors := int((size + file.sectorSize - 1) / file.sectorSize)
	tableSectors := (fileSectors + perSector - 1) / perSector
	fatSectors := []uint32{}
	take := func(sector uint32) {
		if sector < compoundEndOfChain && len(fatSectors) < tableSectors {
			fatSectors = append(fatSectors, sector)
		}
	}
	for index := 0; index < 109; index++ {
		take(binary.LittleEndian.Uint32(header[0x4c+index*4:]))
	}
	next := binary.LittleEndian.Uint32(header[0x44:])
	for hops := 0; next < compoundEndOfChain && len(fatSectors) < tableSectors; hops++ {
		if hops > fileSectors {
			return nil, errors.New("the compound file's table chain loops")
		}
		sector, err := file.sector(next)
		if err != nil {
			return nil, err
		}
		for index := 0; index < perSector-1; index++ {
			take(binary.LittleEndian.Uint32(sector[index*4:]))
		}
		next = binary.LittleEndian.Uint32(sector[(perSector-1)*4:])
	}
	file.fat = make([]uint32, 0, len(fatSectors)*perSector)
	for _, number := range fatSectors {
		sector, err := file.sector(number)
		if err != nil {
			return nil, err
		}
		for index := 0; index < perSector; index++ {
			file.fat = append(file.fat, binary.LittleEndian.Uint32(sector[index*4:]))
		}
	}
	directory, err := file.chain(binary.LittleEndian.Uint32(header[0x30:]), 0)
	if err != nil {
		return nil, err
	}
	// Past compoundMaxDirectory entries the rest are left out, the file
	// read in part if any of them is in use.
	if len(directory) > compoundMaxDirectory*128 {
		for offset := compoundMaxDirectory * 128; offset+128 <= len(directory); offset += 128 {
			if directory[offset+0x42] != 0 {
				collected.cut = true
				break
			}
		}
		directory = directory[:compoundMaxDirectory*128]
	}
	for offset := 0; offset+128 <= len(directory); offset += 128 {
		entry := directory[offset : offset+128]
		// The name's length counts its closing null.
		units := make([]uint16, 0, 32)
		for index := 0; index < int(binary.LittleEndian.Uint16(entry[0x40:]))/2-1 && index < 32; index++ {
			units = append(units, binary.LittleEndian.Uint16(entry[index*2:]))
		}
		file.entries = append(file.entries, compoundEntry{
			name: string(utf16.Decode(units)), kind: entry[0x42],
			left: binary.LittleEndian.Uint32(entry[0x44:]), right: binary.LittleEndian.Uint32(entry[0x48:]),
			child: binary.LittleEndian.Uint32(entry[0x4c:]), start: binary.LittleEndian.Uint32(entry[0x74:]),
			length: binary.LittleEndian.Uint64(entry[0x78:]),
		})
	}
	if len(file.entries) == 0 || file.entries[0].kind != 5 {
		return nil, errors.New("the compound file has no root")
	}
	if sectorShift == 9 {
		for index := range file.entries {
			file.entries[index].length &= 0xffffffff
		}
	}
	file.pathsToStream = map[string]int{}
	file.walk(file.entries[0].child, "", make([]bool, len(file.entries)))
	root := file.entries[0]
	if root.length > 0 {
		if file.miniStream, err = file.chain(root.start, root.length); err != nil {
			return nil, err
		}
		miniTable, err := file.chain(binary.LittleEndian.Uint32(header[0x3c:]), 0)
		if err != nil {
			return nil, err
		}
		for index := 0; index+4 <= len(miniTable); index += 4 {
			file.miniFAT = append(file.miniFAT, binary.LittleEndian.Uint32(miniTable[index:]))
		}
	}
	return file, nil
}

// walk names each stream by its path, through the directory's sibling
// trees, each entry once: a tree may be a long chain, or name an entry
// above it.
func (file *compoundFile) walk(id uint32, prefix string, walked []bool) {
	if id >= uint32(len(file.entries)) || walked[id] {
		return
	}
	walked[id] = true
	entry := file.entries[id]
	file.walk(entry.left, prefix, walked)
	file.walk(entry.right, prefix, walked)
	switch entry.kind {
	case 1:
		file.walk(entry.child, prefix+entry.name+"/", walked)
	case 2:
		if _, known := file.pathsToStream[prefix+entry.name]; !known {
			file.pathsToStream[prefix+entry.name] = int(id)
		}
	}
}

func (file *compoundFile) sector(number uint32) ([]byte, error) {
	offset := (int64(number) + 1) * file.sectorSize
	if offset < 0 || offset+file.sectorSize > file.size+file.sectorSize {
		return nil, errors.New("a compound file sector is outside the file")
	}
	sector := make([]byte, file.sectorSize)
	read, err := file.source.ReadAt(sector, offset)
	if err != nil && !(errors.Is(err, io.EOF) && read > 0) {
		return nil, err
	}
	file.collected.spend(len(sector))
	return sector, nil
}

// chain reads the sectors from start on, up to length bytes when given. A
// file whose budget runs out mid-chain keeps what was read, as a file read
// in part.
func (file *compoundFile) chain(start uint32, length uint64) ([]byte, error) {
	data := make([]byte, 0, min(length, uint64(file.size), MaxSourceBytes))
	for sector, hops := start, 0; sector < compoundEndOfChain && !file.collected.done() && (length == 0 || uint64(len(data)) < length); hops++ {
		if hops > len(file.fat) || int64(len(data)) > MaxSourceBytes {
			return nil, errors.New("the compound file's chain loops")
		}
		block, err := file.sector(sector)
		if err != nil {
			return nil, err
		}
		data = append(data, block...)
		if int(sector) >= len(file.fat) {
			break
		}
		sector = file.fat[sector]
	}
	if length > 0 && uint64(len(data)) > length {
		data = data[:length]
	}
	return data, nil
}

// stream reads the stream at a path, from the mini stream when it is small.
func (file *compoundFile) stream(path string) ([]byte, error) {
	return file.head(path, math.MaxUint64)
}

// head reads the stream at a path up to most bytes of it.
func (file *compoundFile) head(path string, most uint64) ([]byte, error) {
	id, ok := file.pathsToStream[path]
	if !ok {
		return nil, errCompoundStreamMissing
	}
	entry := file.entries[id]
	if entry.length >= file.miniCutoff {
		return file.chain(entry.start, min(entry.length, most))
	}
	data := make([]byte, 0, entry.length)
	for sector, hops := entry.start, 0; sector < compoundEndOfChain && uint64(len(data)) < entry.length; hops++ {
		offset := int64(sector) * file.miniSize
		if hops > len(file.miniFAT) || offset+file.miniSize > int64(len(file.miniStream)) || int(sector) >= len(file.miniFAT) {
			return nil, errors.New("the compound file's mini stream is broken")
		}
		data = append(data, file.miniStream[offset:offset+file.miniSize]...)
		sector = file.miniFAT[sector]
	}
	if uint64(len(data)) > entry.length {
		data = data[:entry.length]
	}
	return data, nil
}
