package platform

import (
	"archive/zip"
	"bufio"
	"compress/flate"
	"context"
	"encoding/binary"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"time"

	"leafen.org/leafen/internal/zipentry"
)

// takeoutPartMost is what one part of a bundle takes at most, as an export of
// a drive is cut: what is bigger than that by itself is a part of its own.
var takeoutPartMost int64 = 2 << 30

// takeoutRoomEach is how much is written between two looks at the disk's room.
const takeoutRoomEach = 32 << 20

// takeoutParts writes a bundle's zips, one after another, into its folder.
type takeoutParts struct {
	ctx    context.Context
	folder string
	// top is the folder everything in the bundle stands in, so that the parts
	// unpacked together make one; modified the time of what has none of its own.
	top      string
	modified time.Time
	room     func() error

	file    *os.File
	archive *zip.Writer
	// written is what the part under way takes with the list a zip ends with,
	// and looked how much of it was written at the last look at the disk.
	written, looked int64
	entries         int
	failed          bool
	made            []takeoutPart
}

// takeoutEntry is one file of a bundle, or a folder where its name ends with a
// slash. size is how much it holds, or about as much as it takes.
type takeoutEntry struct {
	name     string
	size     int64
	modified time.Time
	packed   bool
}

// Write writes to the part under way.
func (parts *takeoutParts) Write(bytes []byte) (int, error) {
	if err := parts.ctx.Err(); err != nil {
		return 0, err
	}
	if parts.written-parts.looked >= takeoutRoomEach {
		if err := parts.room(); err != nil {
			return 0, err
		}
		parts.looked = parts.written
	}
	count, err := parts.file.Write(bytes)
	parts.written += int64(count)
	parts.failed = parts.failed || err != nil
	return count, err
}

// begin has the part under way be one with room for so many bytes more.
func (parts *takeoutParts) begin(size int64) error {
	if parts.file != nil && parts.entries > 0 && parts.written+size > takeoutPartMost {
		if err := parts.finish(); err != nil {
			return err
		}
	}
	if parts.file != nil {
		return nil
	}
	file, err := os.OpenFile(filepath.Join(parts.folder, takeoutPartFile(len(parts.made)+1)), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	parts.file, parts.archive, parts.written, parts.looked, parts.entries = file, zip.NewWriter(parts), 0, 0, 0
	return nil
}

// put puts a file in, read to its end, or a folder.
func (parts *takeoutParts) put(entry takeoutEntry, from io.Reader) error {
	if err := parts.begin(entry.size); err != nil {
		return err
	}
	header := zipentry.File(parts.top+entry.name, zip.Deflate)
	if entry.packed {
		header.Method = zip.Store
	}
	if from == nil {
		header = zipentry.Folder(parts.top + entry.name)
	}
	if header.Modified = entry.modified; header.Modified.IsZero() {
		header.Modified = parts.modified
	}
	into, err := parts.archive.CreateHeader(header)
	if err != nil {
		return err
	}
	parts.entries++
	if from == nil {
		return nil
	}
	_, err = io.Copy(into, from)
	return err
}

// spooled puts a CSV file in as it is written. How much it takes is known only
// once it is, so it is packed beside the parts first.
func (parts *takeoutParts) spooled(name string, write func(out *csvOut) error) error {
	spool, err := os.CreateTemp(parts.folder, "table-*")
	if err != nil {
		return err
	}
	defer os.Remove(spool.Name())
	defer spool.Close()
	packed, err := flate.NewWriter(spool, flate.DefaultCompression)
	if err != nil {
		return err
	}
	sum := crc32.NewIEEE()
	out := &csvOut{into: bufio.NewWriterSize(io.MultiWriter(packed, sum, lookedAt{parts}), 64<<10)}
	if err := out.begin(); err != nil {
		return err
	}
	if err := write(out); err != nil {
		return err
	}
	if err := out.into.Flush(); err != nil {
		return err
	}
	if err := packed.Close(); err != nil {
		return err
	}
	size, err := spool.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	if _, err := spool.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if err := parts.begin(size); err != nil {
		return err
	}
	header := zipentry.Packed(parts.top+name, zip.Deflate)
	header.CRC32, header.CompressedSize64, header.UncompressedSize64 = sum.Sum32(), uint64(size), uint64(out.bytes)
	header.Extra = zipTime(parts.modified)
	header.SetModTime(parts.modified)
	into, err := parts.archive.CreateRaw(header)
	if err != nil {
		return err
	}
	parts.entries++
	_, err = io.Copy(into, spool)
	return err
}

// zipTime is a time as an entry of a zip has it beside the one of its own,
// which says no time zone.
func zipTime(at time.Time) []byte {
	field := binary.LittleEndian.AppendUint16(nil, 0x5455)
	field = binary.LittleEndian.AppendUint16(field, 5)
	return binary.LittleEndian.AppendUint32(append(field, 1), uint32(at.Unix()))
}

// lookedAt looks at the disk's room, and whether the work goes on, as what is
// packed beside the parts is written.
type lookedAt struct{ parts *takeoutParts }

func (look lookedAt) Write(bytes []byte) (int, error) {
	if err := look.parts.ctx.Err(); err != nil {
		return 0, err
	}
	return len(bytes), look.parts.room()
}

// finish ends the part under way.
func (parts *takeoutParts) finish() error {
	if parts.file == nil {
		return nil
	}
	err := parts.archive.Close()
	info, unread := parts.file.Stat()
	closed := parts.file.Close()
	parts.file, parts.archive = nil, nil
	for _, each := range []error{err, unread, closed} {
		if each != nil {
			return each
		}
	}
	parts.made = append(parts.made, takeoutPart{Bytes: info.Size()})
	return nil
}

// broken says a part's own writing failed, so that no other entry goes in it.
func (parts *takeoutParts) broken() bool { return parts.failed }

// end closes what a making that stopped left open.
func (parts *takeoutParts) end() {
	if parts.file != nil {
		_ = parts.file.Close()
	}
}
