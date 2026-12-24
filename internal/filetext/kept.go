package filetext

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"strconv"
	"time"
)

// Whether a password keeps a file's content from whoever has the file. The
// words of such a file aren't read (filetext.go), and a service that keeps
// something drawn of a file beside it — its first page's picture, its pages
// — asks here first: who may see the file isn't who has its password, and
// what was drawn would show them what it keeps shut. It is told by the
// content alone, whatever the file is called, from what the file says of
// itself in the clear.

// Keeping is how a file's content is kept.
type Keeping int

const (
	// KeptOpen is a file whoever has it reads, or no file of a kind this
	// package knows a password of.
	KeptOpen Keeping = iota
	// KeptShut is one that opens by its password alone.
	KeptShut
	// KeptEncrypted is a PDF whose content is encrypted: it asks for a
	// password, or anyone opens it and only what is done with it is
	// restricted. Who draws PDFs knows which, by opening it.
	KeptEncrypted
)

// Kept says how a file's content is kept. An error is a file that can't be
// made out, of a kind that may be kept by a password.
func Kept(source io.ReaderAt, size int64) (Keeping, error) {
	head := make([]byte, min(size, 1<<10))
	if _, err := source.ReadAt(head, 0); err != nil && !errors.Is(err, io.EOF) {
		return KeptOpen, err
	}
	collected := &textCollector{deadline: time.Now().Add(readTimeLimit)}
	shut, err := false, error(nil)
	switch {
	case bytes.HasPrefix(head, compoundSignature):
		file, openErr := openCompoundFile(source, size, collected)
		if openErr != nil {
			return KeptOpen, openErr
		}
		shut, err = compoundShut(file)
	case bytes.HasPrefix(head, []byte("PK")):
		// One whose parts can't be told says nothing of a password: a newer
		// Office file kept by one is no ZIP.
		archive, _ := zip.NewReader(source, size)
		if archive == nil {
			return KeptOpen, nil
		}
		shut, err = archiveShut(archive, collected)
	case bytes.HasPrefix(head, []byte(hwpSignature)):
		// HWP 3.0 and before: what follows the signature's 30 bytes says it 96 in.
		shut = len(head) >= 128 && binary.LittleEndian.Uint16(head[126:]) != 0
	case bytes.Contains(head, []byte("%PDF-")):
		encrypted, err := pdfEncrypted(source, size)
		if encrypted {
			return KeptEncrypted, err
		}
		return KeptOpen, err
	}
	if shut {
		return KeptShut, err
	}
	return KeptOpen, err
}

// compoundShut is whether a compound file is kept by a password: a newer
// Office file whole, put in one as an encrypted package; a Word, Excel or
// PowerPoint 97–2003 file or an HWP 5 file, by its own mark.
func compoundShut(file *compoundFile) (bool, error) {
	for _, one := range []struct {
		stream string
		shut   func(head []byte) bool
	}{
		{"EncryptedPackage", func([]byte) bool { return true }},
		{"FileHeader", hwpShut},
		{"WordDocument", wordShut},
		{"Workbook", excelShut},
		{"Book", excelShut},
		{"Current User", powerPointShut},
	} {
		head, err := file.head(one.stream, compoundHeadMost)
		if errors.Is(err, errCompoundStreamMissing) {
			continue
		}
		if err != nil || one.shut(head) {
			return err == nil, err
		}
	}
	return false, nil
}

// compoundHeadMost is how much of a stream's start says whether a password
// keeps it.
const compoundHeadMost = 4 << 10

func hwpShut(header []byte) bool {
	return len(header) >= 40 && bytes.HasPrefix(header, []byte(hwpSignature)) && binary.LittleEndian.Uint32(header[36:])&hwpHeaderPassword != 0
}

func wordShut(document []byte) bool {
	return len(document) >= 12 && binary.LittleEndian.Uint16(document) == wordIdentifier && binary.LittleEndian.Uint16(document[10:])&wordEncrypted != 0
}

// excelShut looks among the records a workbook starts with, before the first
// that says anything of its content.
func excelShut(book []byte) bool {
	for at := 0; at+4 <= len(book); {
		kind, length := binary.LittleEndian.Uint16(book[at:]), int(binary.LittleEndian.Uint16(book[at+2:]))
		if kind == excelFilePass {
			return true
		}
		if kind == excelBoundSheet {
			return false
		}
		at += 4 + length
	}
	return false
}

func powerPointShut(user []byte) bool {
	return len(user) >= 16 && binary.LittleEndian.Uint32(user[12:]) == powerPointEncryptedUser
}

// archiveShut is whether a Hangul (HWPX) or an OpenDocument file's list of
// its parts says that they are encrypted.
func archiveShut(archive *zip.Reader, collected *textCollector) (bool, error) {
	for _, file := range archive.File {
		if file.Name != "META-INF/manifest.xml" {
			continue
		}
		reader, err := file.Open()
		if err != nil {
			return false, err
		}
		list, err := io.ReadAll(collected.part(reader))
		reader.Close()
		return bytes.Contains(list, []byte("encryption-data")), err
	}
	return false, nil
}

// pdfEncrypted is whether a PDF's content is encrypted: whether the
// dictionary its reader starts from, the newest section's — a table's
// trailer, or a stream's own —, names how. Neither is ever encrypted or
// packed. A PDF whose newest section isn't where it says is gone through
// whole, as a reader mending it does.
func pdfEncrypted(source io.ReaderAt, size int64) (bool, error) {
	tail := make([]byte, min(size, 1<<10))
	if _, err := source.ReadAt(tail, size-int64(len(tail))); err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}
	var from int64
	if at := bytes.LastIndex(tail, []byte("startxref")); at >= 0 {
		if fields := bytes.Fields(tail[at+len("startxref"):]); len(fields) > 0 {
			if offset, err := strconv.ParseInt(string(fields[0]), 10, 64); err == nil && offset > 0 && offset < size && pdfSectionAt(source, offset) {
				from = offset
			}
		}
	}
	ends := [][]byte{[]byte("startxref"), []byte("stream")}
	if from == 0 {
		ends = nil
	}
	return names(io.NewSectionReader(source, from, size-from), []byte("/Encrypt"), ends)
}

// pdfSectionAt says whether a cross-reference section begins at a place: a
// table's "xref", or a stream's "12 0 obj".
func pdfSectionAt(source io.ReaderAt, offset int64) bool {
	head := make([]byte, 64)
	read, _ := source.ReadAt(head, offset)
	fields := bytes.Fields(head[:read])
	if len(fields) > 0 && bytes.HasPrefix(fields[0], []byte("xref")) {
		return true
	}
	return len(fields) > 2 && bytes.HasPrefix(fields[2], []byte("obj")) && pdfDigits(fields[0]) && pdfDigits(fields[1])
}

func pdfDigits(word []byte) bool {
	return len(bytes.Trim(word, "0123456789")) == 0
}

// names is whether a word comes in what is read before any of the ends does.
func names(source io.Reader, word []byte, ends [][]byte) (bool, error) {
	const most = 16 // longer than the word and the ends
	held, window := 0, make([]byte, 64<<10)
	for {
		read, err := io.ReadFull(source, window[held:])
		held += read
		seen := window[:held]
		found, ended := bytes.Index(seen, word), -1
		for _, end := range ends {
			if at := bytes.Index(seen, end); at >= 0 && (ended < 0 || at < ended) {
				ended = at
			}
		}
		if found >= 0 || ended >= 0 {
			return found >= 0 && (ended < 0 || found < ended), nil
		}
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		// What a word may begin in goes on into the next read.
		held = copy(window, seen[len(seen)-most:])
	}
}
