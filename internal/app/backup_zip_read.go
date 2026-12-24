package app

import (
	"archive/zip"
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"os"
)

// Reading a backup's zip a part of its list at a time (backup_zip.go): each
// part is handed to the standard library's reader as a zip of its own, whose
// files lie where they do in the whole one.

// zipEnd is what the end of a zip says of its list.
type zipEnd struct {
	// listAt is where the list begins, as the zip's end has it, and endAt
	// where that end begins.
	listAt, listBytes, endAt int64
	listed                   uint64
}

// readZipEnd reads the end of a zip from its last bytes, which begin at an
// offset of it.
func readZipEnd(last []byte, begins int64) (zipEnd, error) {
	little := binary.LittleEndian
	for at := len(last) - zipEndBytes; at >= 0; at-- {
		// A comment may follow, and be no longer than what is left.
		if little.Uint32(last[at:]) != zipEndSignature || int(little.Uint16(last[at+20:])) != len(last)-at-zipEndBytes {
			continue
		}
		end := zipEnd{listed: uint64(little.Uint16(last[at+10:])), listBytes: int64(little.Uint32(last[at+12:])),
			listAt: int64(little.Uint32(last[at+16:])), endAt: begins + int64(at)}
		wide := at - zip64LocatorBytes - zip64EndBytes
		if wide < 0 || little.Uint32(last[at-zip64LocatorBytes:]) != zip64LocatorSign || little.Uint32(last[wide:]) != zip64EndSignature {
			return end, end.check()
		}
		end = zipEnd{listed: little.Uint64(last[wide+32:]), listBytes: int64(little.Uint64(last[wide+40:])),
			listAt: int64(little.Uint64(last[wide+48:])), endAt: begins + int64(wide)}
		return end, end.check()
	}
	return zipEnd{}, zip.ErrFormat
}

func (end zipEnd) check() error {
	if end.listAt < 0 || end.listBytes < 0 || end.listBytes > end.endAt || end.listed > uint64(end.listBytes)/zipListedHeaderBytes {
		return zip.ErrFormat
	}
	return nil
}

// eachBackupZipFile hands over each file of the zip at path, in the order of
// its list; fs.SkipAll ends it early. A file is read only while it is handed
// over.
func eachBackupZipFile(path string, visit func(*zip.File) error) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	// The end lies in the last bytes, however long its comment.
	last := make([]byte, min(info.Size(), 1<<16+zipEndBytes+zip64LocatorBytes+zip64EndBytes))
	if _, err := file.ReadAt(last, info.Size()-int64(len(last))); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	end, err := readZipEnd(last, info.Size()-int64(len(last)))
	if err != nil {
		return err
	}
	begins := end.endAt - end.listBytes
	list := bufio.NewReaderSize(io.NewSectionReader(file, begins, end.listBytes), 64<<10)
	for left := end.listed; left > 0; {
		files := min(left, backupZipPart)
		part, err := readZipListed(list, int(files))
		if err != nil {
			return err
		}
		left -= files
		// Its offsets count from where the whole zip's do.
		tail := append(part, zipEndOf(files, uint64(len(part)), uint64(end.listAt), uint64(begins)+uint64(len(part)), true)...)
		reader, err := zip.NewReader(zipPartReader{file, begins, tail}, begins+int64(len(tail)))
		if err != nil {
			return err
		}
		for _, one := range reader.File {
			if err := visit(one); errors.Is(err, fs.SkipAll) {
				return nil
			} else if err != nil {
				return err
			}
		}
	}
	if _, err := list.ReadByte(); !errors.Is(err, io.EOF) {
		return errors.Join(err, zip.ErrFormat)
	}
	return nil
}

// readZipListed reads the next files of a zip's list as they are written there.
func readZipListed(list *bufio.Reader, files int) ([]byte, error) {
	part := []byte{}
	for range files {
		at := len(part)
		part = append(part, make([]byte, zipListedHeaderBytes)...)
		if _, err := io.ReadFull(list, part[at:]); err != nil {
			return nil, zipListCut(err)
		}
		little := binary.LittleEndian
		if little.Uint32(part[at:]) != zipListedSignature {
			return nil, zip.ErrFormat
		}
		rest := int(little.Uint16(part[at+28:])) + int(little.Uint16(part[at+30:])) + int(little.Uint16(part[at+32:]))
		from := len(part)
		part = append(part, make([]byte, rest)...)
		if _, err := io.ReadFull(list, part[from:]); err != nil {
			return nil, zipListCut(err)
		}
	}
	return part, nil
}

// zipListCut is a list that ends before its files do.
func zipListCut(err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return zip.ErrFormat
	}
	return err
}

// zipPartReader is a zip up to where its list begins, then another end.
type zipPartReader struct {
	file   io.ReaderAt
	begins int64
	tail   []byte
}

func (reader zipPartReader) ReadAt(buffer []byte, at int64) (int, error) {
	read := 0
	if at < reader.begins {
		count, err := reader.file.ReadAt(buffer[:min(int64(len(buffer)), reader.begins-at)], at)
		if read = count; err != nil || read == len(buffer) {
			return read, err
		}
	}
	from := at + int64(read) - reader.begins
	if from >= int64(len(reader.tail)) {
		return read, io.EOF
	}
	read += copy(buffer[read:], reader.tail[from:])
	if read < len(buffer) {
		return read, io.EOF
	}
	return read, nil
}
