package bringin

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"hash/crc32"
	"io"
	"strings"

	"leafen.org/leafen/internal/meant"
)

// A file is written one way only: About, then each part in its order, stored
// whole one after another with nothing between them, then the ZIP's list of
// them. Any ZIP program opens it; what reads it here holds it to that one way
// to the byte, so there is no ZIP that one reader sees one way and another
// another, nothing that unpacks to more than it is, and nothing in it that
// About doesn't name. A file another program packed again is not one.

// FileMost bounds a file, whose sizes and places so fit a ZIP's own fields.
const FileMost = 4<<30 - 1

// The refusals of a file, by their codes.
const (
	CodeNotShare = "LEAFEN_SHARE_FILE_OTHER"
	CodeDamaged  = "LEAFEN_SHARE_FILE_DAMAGED"
	CodeNewer    = "LEAFEN_SHARE_FILE_NEWER"
	CodeTooLarge = "LEAFEN_SHARE_FILE_TOO_LARGE"
	CodeLeaves   = "LEAFEN_SHARE_FILE_LEAVES" // leaves.go
)

// errNotShare is what isn't a share file at all: another ZIP, a page's HTML.
func errNotShare() error { return &Refusal{Code: CodeNotShare, Why: meant.ShareNotShare} }

func errDamaged() error { return &Refusal{Code: CodeDamaged, Why: meant.ShareDamaged} }

// errPartDamaged is a part whose bytes aren't those About counted.
func errPartDamaged(part Part) error {
	if part.Title == "" {
		return errDamaged()
	}
	return &Refusal{Code: CodeDamaged, Why: meant.SharePartDamaged(meant.Name(part.Title))}
}

// errNewer is a file of a later format. needs is the version it names, said
// only where it is one: it is the file's word.
func errNewer(needs string) error {
	if Version(needs) {
		return &Refusal{Code: CodeNewer, Why: meant.ShareNewer(meant.Name(needs))}
	}
	return &Refusal{Code: CodeNewer, Why: meant.ShareNewerUnknown}
}

// ErrTooLarge is a file of more bytes than most.
func ErrTooLarge(most int64) error {
	return &Refusal{Code: CodeTooLarge, Why: meant.ShareTooLarge(meant.Name(sizeWords(most)))}
}

// sizeWords is a size as a person reads it, to the nearest of its unit.
func sizeWords(size int64) string {
	units := []string{"B", "KB", "MB", "GB"}
	unit := 0
	for ; size >= 1000 && unit < len(units)-1; unit++ {
		size = (size + 512) / 1024
	}
	return fmt.Sprintf("%d%s", size, units[unit])
}

// The ZIP's own records, as they are here: stored, of one day for every file,
// with no flag and nothing beside the name.
const (
	entryHeader = 30
	listEntry   = 46
	listEnd     = 22
	// HeadBytes are what AboutSize reads.
	HeadBytes int64 = entryHeader + int64(len(AboutEntry))
)

type entry struct {
	name  string
	size  int64
	crc   uint32
	place int64
}

func (one entry) header() []byte {
	head := make([]byte, entryHeader, entryHeader+len(one.name))
	copy(head, "PK\x03\x04")
	binary.LittleEndian.PutUint16(head[4:], 20)
	one.shared(head[6:])
	return append(head, one.name...)
}

// firstDay is the first a ZIP can say, 1980-01-01.
const firstDay = 1<<5 | 1

// shared are the fields a file's header and its line in the list both have.
func (one entry) shared(head []byte) {
	binary.LittleEndian.PutUint16(head[6:], firstDay)
	binary.LittleEndian.PutUint32(head[8:], one.crc)
	binary.LittleEndian.PutUint32(head[12:], uint32(one.size))
	binary.LittleEndian.PutUint32(head[16:], uint32(one.size))
	binary.LittleEndian.PutUint16(head[20:], uint16(len(one.name)))
}

// end is the entry's place after its bytes.
func (one entry) end() int64 { return one.place + entryHeader + int64(len(one.name)) + one.size }

// listOf is the ZIP's list of its entries, with its end.
func listOf(entries []entry) []byte {
	list, place := []byte{}, int64(0)
	for _, one := range entries {
		head := make([]byte, listEntry)
		copy(head, "PK\x01\x02")
		binary.LittleEndian.PutUint16(head[4:], 20)
		binary.LittleEndian.PutUint16(head[6:], 20)
		one.shared(head[8:])
		binary.LittleEndian.PutUint32(head[42:], uint32(one.place))
		list, place = append(append(list, head...), one.name...), one.end()
	}
	end := make([]byte, listEnd)
	copy(end, "PK\x05\x06")
	binary.LittleEndian.PutUint16(end[8:], uint16(len(entries)))
	binary.LittleEndian.PutUint16(end[10:], uint16(len(entries)))
	binary.LittleEndian.PutUint32(end[12:], uint32(len(list)))
	binary.LittleEndian.PutUint32(end[16:], uint32(place))
	return append(list, end...)
}

func partName(n int) string { return fmt.Sprintf(PartEntry, n) }

// meter counts what goes through it.
type meter struct {
	sum  hash.Hash
	crc  hash.Hash32
	size int64
}

func newMeter() *meter { return &meter{sum: sha256.New(), crc: crc32.NewIEEE()} }

func (counted *meter) Write(bytes []byte) (int, error) {
	counted.sum.Write(bytes)
	counted.crc.Write(bytes)
	counted.size += int64(len(bytes))
	return len(bytes), nil
}

func (counted *meter) digest() string { return hex.EncodeToString(counted.sum.Sum(nil)) }

// copyAll copies a source, stopping as ctx ends or once it passed most bytes.
func copyAll(ctx context.Context, to io.Writer, from io.Reader, most int64) error {
	buffer, passed := make([]byte, 256<<10), int64(0)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := from.Read(buffer)
		if passed += int64(n); passed > most {
			return ErrTooLarge(most)
		}
		if n > 0 {
			if _, err := to.Write(buffer[:n]); err != nil {
				return err
			}
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// Write writes a file of about's parts, each read from open by its N, and
// answers About as the file has it: the parts' sizes and digests, and the
// file's own size, are counted here. Each part is read twice, and must be the
// same both times. What About says is held to what may not leave as the parts
// were when they were made (Private.Watch).
func Write(ctx context.Context, out io.Writer, about About, private *Private, open func(n int) (io.ReadCloser, error)) (About, error) {
	about.Format, about.FormatVersion = Format, FormatVersion
	about = about.short()
	entries := make([]entry, 1, len(about.Parts)+1)
	var held int64
	for index := range about.Parts {
		part := &about.Parts[index]
		part.N = index + 1
		counted := newMeter()
		if err := readPart(ctx, counted, open, part.N, FileMost-held); err != nil {
			return About{}, err
		}
		part.Bytes, part.SHA256 = counted.size, counted.digest()
		held += part.Bytes
		entries = append(entries, entry{name: partName(part.N), size: part.Bytes, crc: counted.crc.Sum32()})
	}
	// The file's size is in About, which is in the file: longer digits make it longer once or twice, then it stands.
	var said []byte
	for {
		var err error
		if said, err = json.Marshal(about); err != nil {
			return About{}, err
		}
		entries[0] = entry{name: AboutEntry, size: int64(len(said)), crc: crc32.ChecksumIEEE(said)}
		for index := 1; index < len(entries); index++ {
			entries[index].place = entries[index-1].end()
		}
		size := entries[len(entries)-1].end() + int64(len(listOf(entries)))
		if size == about.Bytes {
			break
		}
		about.Bytes = size
	}
	if about.Bytes > FileMost {
		return About{}, ErrTooLarge(FileMost)
	}
	if len(said) > AboutMost || !about.stands() {
		return About{}, errors.New("share file: what it would say of itself is not what one may say")
	}
	if _, err := private.Watch(io.Discard, about.Title).Write(said); err != nil {
		return About{}, err
	}
	if _, err := out.Write(append(entries[0].header(), said...)); err != nil {
		return About{}, err
	}
	for index, part := range about.Parts {
		if _, err := out.Write(entries[index+1].header()); err != nil {
			return About{}, err
		}
		counted := newMeter()
		if err := readPart(ctx, io.MultiWriter(out, counted), open, part.N, FileMost); err != nil {
			return About{}, err
		}
		if counted.size != part.Bytes || counted.digest() != part.SHA256 {
			return About{}, fmt.Errorf("share file: part %d changed while the file was written", part.N)
		}
	}
	_, err := out.Write(listOf(entries))
	return about, err
}

func readPart(ctx context.Context, to io.Writer, open func(n int) (io.ReadCloser, error), n int, most int64) (err error) {
	from, err := open(n)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, from.Close()) }()
	return copyAll(ctx, to, from, most)
}

// AboutSize reads how long a file's About is from its first HeadBytes bytes,
// for whoever gets a file from somewhere and asks no more of it than that
// before it knows it is one.
func AboutSize(head []byte) (int64, error) {
	if int64(len(head)) < HeadBytes || !bytes.HasPrefix(head, []byte("PK\x03\x04")) || string(head[entryHeader:HeadBytes]) != AboutEntry {
		return 0, errNotShare()
	}
	said := entry{name: AboutEntry, size: int64(binary.LittleEndian.Uint32(head[18:])), crc: binary.LittleEndian.Uint32(head[14:])}
	if !bytes.Equal(head[:HeadBytes], said.header()) || said.size > AboutMost {
		return 0, errDamaged()
	}
	return said.size, nil
}

// File is a file that stands as one may: About's parts are where they are to
// be, in their order and at their sizes. Their bytes are read by Verify.
type File struct {
	About About

	source  io.ReaderAt
	entries []entry
}

// OpenFile reads a file's shape. It refuses with a *Refusal what is no share
// file, a damaged one or a later format's; any other error is a read that failed.
func OpenFile(source io.ReaderAt, size int64) (*File, error) {
	head, err := readAt(source, 0, min(size, HeadBytes))
	if err != nil {
		return nil, err
	}
	aboutSize, err := AboutSize(head)
	if err != nil {
		return nil, err
	}
	if size > FileMost {
		return nil, ErrTooLarge(FileMost)
	}
	if HeadBytes+aboutSize > size {
		return nil, errDamaged()
	}
	said, err := readAt(source, HeadBytes, aboutSize)
	if err != nil {
		return nil, err
	}
	about, err := ParseAbout(said)
	if err != nil {
		return nil, err
	}
	first := entry{name: AboutEntry, size: aboutSize, crc: crc32.ChecksumIEEE(said)}
	if about.Bytes != size || !bytes.Equal(head, first.header()) {
		return nil, errDamaged()
	}
	entries := []entry{first}
	for _, part := range about.Parts {
		one := entry{name: partName(part.N), size: part.Bytes, place: entries[len(entries)-1].end()}
		if one.end() > size {
			return nil, errPartDamaged(part)
		}
		header, err := readAt(source, one.place, entryHeader+int64(len(one.name)))
		if err != nil {
			return nil, err
		}
		if one.crc = binary.LittleEndian.Uint32(header[14:]); !bytes.Equal(header, one.header()) {
			return nil, errPartDamaged(part)
		}
		entries = append(entries, one)
	}
	list, place := listOf(entries), entries[len(entries)-1].end()
	if place+int64(len(list)) != size {
		return nil, errDamaged()
	}
	if written, err := readAt(source, place, int64(len(list))); err != nil {
		return nil, err
	} else if !bytes.Equal(written, list) {
		return nil, errDamaged()
	}
	return &File{About: about, source: source, entries: entries}, nil
}

func readAt(source io.ReaderAt, at, size int64) ([]byte, error) {
	read := make([]byte, size)
	n, err := source.ReadAt(read, at)
	if int64(n) == size {
		return read, nil
	}
	if errors.Is(err, io.EOF) {
		return nil, errDamaged()
	}
	return nil, err
}

// Part is a part's bytes, nil for one the file doesn't have.
func (file *File) Part(n int) *io.SectionReader {
	if n < 1 || n >= len(file.entries) {
		return nil
	}
	one := file.entries[n]
	return io.NewSectionReader(file.source, one.end()-one.size, one.size)
}

// Verify reads every part through and holds it to its digest: nothing of a
// file is brought in before all of it is what it says.
func (file *File) Verify(ctx context.Context) error {
	for _, part := range file.About.Parts {
		counted := newMeter()
		if err := copyAll(ctx, counted, file.Part(part.N), part.Bytes); err != nil {
			return err
		}
		if counted.size != part.Bytes || counted.digest() != part.SHA256 || counted.crc.Sum32() != file.entries[part.N].crc {
			return errPartDamaged(part)
		}
	}
	return nil
}

// AsRole is how a part's own format names a role where it would name a person.
func AsRole(id string) string { return RoleMark + id }

// RoleOf is the role a part's own format names there, "" where it names none.
func RoleOf(named string) string {
	id, marked := strings.CutPrefix(named, RoleMark)
	if !marked || !rolePattern.MatchString(id) {
		return ""
	}
	return id
}
