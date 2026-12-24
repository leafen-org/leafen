package app

import (
	"bytes"
	"compress/flate"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"sync"
)

// History keeps its rows deflated (2026-10-18, losing nothing: the same
// bytes come back): an event's payload and a checkpoint's columns start
// with pageHistoryDeflated and the content's length, then the deflated
// content. Neither JSON nor an encoded ygo state starts so — an empty
// state is those two zero bytes and nothing after — so rows written before
// read as they are. Typing into a page, events took 42% less and
// checkpoints 73% less.

var pageHistoryDeflated = []byte{0, 0, 'L', 'Z'}

const (
	pageHistoryDeflatedHeader = 8
	// Shorter content stays as it is: the header and deflate's own framing
	// would outweigh it.
	pageHistoryDeflateFrom = 96
)

var errPageHistoryDeflatedInvalid = errors.New("a history row's deflated content doesn't read back")

var pageHistoryWriters = sync.Pool{New: func() any {
	writer, _ := flate.NewWriter(io.Discard, flate.DefaultCompression)
	return writer
}}

var pageHistoryReaders = sync.Pool{New: func() any { return flate.NewReader(bytes.NewReader(nil)) }}

// packPageHistory is content as a history row keeps it.
func packPageHistory(raw []byte) []byte {
	if len(raw) < pageHistoryDeflateFrom || len(raw) > 1<<31 || isPackedPageHistory(raw) {
		return raw
	}
	var out bytes.Buffer
	out.Grow(len(raw)/3 + pageHistoryDeflatedHeader)
	out.Write(pageHistoryDeflated)
	_ = binary.Write(&out, binary.BigEndian, uint32(len(raw)))
	writer := pageHistoryWriters.Get().(*flate.Writer)
	defer pageHistoryWriters.Put(writer)
	writer.Reset(&out)
	if _, err := writer.Write(raw); err != nil || writer.Close() != nil || out.Len() >= len(raw) {
		return raw
	}
	return out.Bytes()
}

// packPageHistoryText is packPageHistory for a text column. Packed content
// always goes in as bytes, never as text, whose zero bytes a reader could
// cut.
func packPageHistoryText(raw string) any {
	return pageHistoryKeptText(packPageHistory([]byte(raw)))
}

// pageHistoryKeptText is a text column's content as it goes in: packed, as
// bytes; else as the text it is.
func pageHistoryKeptText(kept []byte) any {
	if isPackedPageHistory(kept) {
		return kept
	}
	return string(kept)
}

func isPackedPageHistory(stored []byte) bool {
	return len(stored) >= pageHistoryDeflatedHeader && bytes.Equal(stored[:len(pageHistoryDeflated)], pageHistoryDeflated)
}

// unpackPageHistory is a history row's content as it was written.
func unpackPageHistory(stored []byte) ([]byte, error) {
	if !isPackedPageHistory(stored) {
		return stored, nil
	}
	size := binary.BigEndian.Uint32(stored[len(pageHistoryDeflated):pageHistoryDeflatedHeader])
	reader := pageHistoryReaders.Get().(io.ReadCloser)
	defer pageHistoryReaders.Put(reader)
	if err := reader.(flate.Resetter).Reset(bytes.NewReader(stored[pageHistoryDeflatedHeader:]), nil); err != nil {
		return nil, err
	}
	raw := make([]byte, size)
	if _, err := io.ReadFull(reader, raw); err != nil {
		return nil, errors.Join(errPageHistoryDeflatedInvalid, err)
	}
	return raw, nil
}

// unpackPageHistoryText is unpackPageHistory for a text column.
func unpackPageHistoryText(stored string) (string, error) {
	if !isPackedPageHistory([]byte(stored)) {
		return stored, nil
	}
	raw, err := unpackPageHistory([]byte(stored))
	return string(raw), err
}

// pageHistoryRawLength is a row's content length as written, from its
// first pageHistoryDeflatedHeader bytes and its stored length.
func pageHistoryRawLength(head []byte, stored int64) int64 {
	if !isPackedPageHistory(head) {
		return stored
	}
	return int64(binary.BigEndian.Uint32(head[len(pageHistoryDeflated):pageHistoryDeflatedHeader]))
}

// pageHistoryStoredPart is a kept row's first bytes and its length.
type pageHistoryStoredPart struct {
	Head   []byte `db:"head"`
	Stored int64  `db:"stored"`
}

func pageHistoryWrittenBytes(parts []pageHistoryStoredPart) int64 {
	total := int64(0)
	for _, part := range parts {
		total += pageHistoryRawLength(part.Head, part.Stored)
	}
	return total
}

// pageHistoryPacker packs what is written to it as packPageHistory packs
// content, as it comes: what it holds is what it has packed, never the
// content itself, so a column of tens of megabytes is packed again without
// being held unpacked. Content shorter than pageHistoryDeflateFrom stays as
// it is; longer content stays packed even where packing didn't shorten it,
// which reads back the same.
type pageHistoryPacker struct {
	out    bytes.Buffer
	head   []byte
	writer *flate.Writer
	size   int64
}

// newPageHistoryPacker is a packer for content that packs to about hint bytes.
func newPageHistoryPacker(hint int) *pageHistoryPacker {
	packer := &pageHistoryPacker{}
	packer.out.Grow(hint + hint/8 + pageHistoryDeflatedHeader)
	return packer
}

func (packer *pageHistoryPacker) Write(part []byte) (int, error) {
	if packer.size += int64(len(part)); packer.size > math.MaxUint32 {
		return 0, errPageHistoryTooLarge
	}
	if packer.writer == nil {
		if len(packer.head)+len(part) < pageHistoryDeflateFrom {
			packer.head = append(packer.head, part...)
			return len(part), nil
		}
		// The content's length goes in the header once it is known.
		packer.out.Write(pageHistoryDeflated)
		packer.out.Write(make([]byte, pageHistoryDeflatedHeader-len(pageHistoryDeflated)))
		packer.writer = pageHistoryWriters.Get().(*flate.Writer)
		packer.writer.Reset(&packer.out)
		if _, err := packer.writer.Write(packer.head); err != nil {
			return 0, err
		}
		packer.head = nil
	}
	return packer.writer.Write(part)
}

// packed is the content as a history row keeps it.
func (packer *pageHistoryPacker) packed() ([]byte, error) {
	if packer.writer == nil {
		return packer.head, nil
	}
	err := packer.writer.Close()
	pageHistoryWriters.Put(packer.writer)
	packer.writer = nil
	if err != nil {
		return nil, err
	}
	packed := packer.out.Bytes()
	binary.BigEndian.PutUint32(packed[len(pageHistoryDeflated):pageHistoryDeflatedHeader], uint32(packer.size))
	return packed, nil
}

var errPageHistoryTooLarge = errors.New("a history row's content is longer than a row keeps")

// pageHistoryContent reads a history row's content as it was written,
// unpacking it as it is read; done gives back what reading it took.
func pageHistoryContent(stored []byte) (content io.Reader, done func()) {
	if !isPackedPageHistory(stored) {
		return bytes.NewReader(stored), func() {}
	}
	reader := pageHistoryReaders.Get().(io.ReadCloser)
	if reader.(flate.Resetter).Reset(bytes.NewReader(stored[pageHistoryDeflatedHeader:]), nil) != nil {
		pageHistoryReaders.Put(reader)
		return &pageHistoryUnpacking{failed: errPageHistoryDeflatedInvalid}, func() {}
	}
	size := int64(binary.BigEndian.Uint32(stored[len(pageHistoryDeflated):pageHistoryDeflatedHeader]))
	return &pageHistoryUnpacking{from: reader, left: size}, func() { pageHistoryReaders.Put(reader) }
}

// pageHistoryUnpacking gives a packed row's content, as long as its header
// says, as unpackPageHistory reads it.
type pageHistoryUnpacking struct {
	from   io.Reader
	left   int64
	failed error
}

func (unpacking *pageHistoryUnpacking) Read(into []byte) (int, error) {
	if unpacking.failed != nil {
		return 0, unpacking.failed
	}
	if unpacking.left <= 0 {
		return 0, io.EOF
	}
	if int64(len(into)) > unpacking.left {
		into = into[:unpacking.left]
	}
	read, err := unpacking.from.Read(into)
	unpacking.left -= int64(read)
	if errors.Is(err, io.EOF) && unpacking.left > 0 {
		return read, errors.Join(errPageHistoryDeflatedInvalid, io.ErrUnexpectedEOF)
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return read, errors.Join(errPageHistoryDeflatedInvalid, err)
	}
	return read, nil
}
