package filetraces

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"path"
	"strings"
)

// An office document is an archive of parts: a Word, Excel or PowerPoint one,
// an OpenDocument one, a Hangul one (hwpx). Each part goes as it is, packed as
// it was, but for those that name someone (parts.go), written again without,
// and the pictures and films in it, as what they show. What is known to be
// there and isn't read is said (Said.MayName): a signature, an object of
// another program, a Hangul document's earlier versions.

const (
	entriesMost = 20000
	// unpackedMost is the most read of a document's parts unpacked, and
	// insideMost how deep a document inside a document is read.
	unpackedMost = 8 * sourceMost
	insideMost   = 2
)

// document is one being written again.
type document struct {
	kind   documentKind
	author string
	said   *Said
	left   int64
	inside int
	// called are the writers a workbook's comments list, as they were.
	called []string
	// hidden are an OpenDocument's styles that hide a sheet.
	hidden map[string]bool
	style  string
}

type documentKind int

const (
	documentOOXML documentKind = iota + 1
	documentODF
	documentHWPX
)

// cleanDocument writes an office document again; errUnread is an archive
// that is none.
func cleanDocument(source io.ReaderAt, size int64, out io.Writer, author string, said *Said, inside int) error {
	archive, err := zip.NewReader(source, size)
	if err != nil {
		return unreadArchive(source, err)
	}
	if len(archive.File) > entriesMost {
		return ErrTooLarge
	}
	written := &document{kind: kindOfDocument(archive), author: author, said: said, left: unpackedMost, inside: inside, hidden: map[string]bool{}}
	if written.kind == 0 {
		return errUnread
	}
	into := zip.NewWriter(out)
	for _, entry := range archive.File {
		if err := written.part(entry, into); err != nil {
			return err
		}
	}
	return into.Close()
}

// unreadArchive tells a disk that couldn't be read from an archive that can't be.
func unreadArchive(source io.ReaderAt, err error) error {
	if read, ok := source.(*readerAt); ok && read.failed != nil {
		return read.failed
	}
	return errors.Join(errUnread, err)
}

func kindOfDocument(archive *zip.Reader) documentKind {
	for _, entry := range archive.File {
		switch strings.ToLower(entry.Name) {
		case "[content_types].xml":
			return documentOOXML
		case "mimetype":
			content, err := entry.Open()
			if err != nil {
				return 0
			}
			said, _ := io.ReadAll(io.LimitReader(content, 200))
			_ = content.Close()
			switch kind := string(said); {
			case strings.HasPrefix(kind, "application/vnd.oasis.opendocument."):
				return documentODF
			case strings.HasPrefix(kind, "application/hwp+zip"):
				return documentHWPX
			}
		}
	}
	return 0
}

// part writes one part: as it is, or anew where that changes it.
func (written *document) part(entry *zip.File, into *zip.Writer) error {
	name := strings.ToLower(strings.ReplaceAll(entry.Name, `\`, "/"))
	if signs(name) || written.kind == documentHWPX && strings.Contains(name, "history") {
		written.said.MayName = true
	}
	cleaned, changed, err := written.cleaned(name, entry)
	if err != nil {
		return err
	}
	// What an archive says of an entry's file on its maker's computer stays behind.
	header := entry.FileHeader
	header.Extra, header.Comment, header.Flags = nil, "", header.Flags&^0x8
	if !changed {
		raw, err := entry.OpenRaw()
		if err != nil {
			return err
		}
		to, err := into.CreateRaw(&header)
		if err == nil {
			_, err = io.Copy(to, raw)
		}
		return err
	}
	return packEntry(into, header, cleaned)
}

// cleaned is a part's new bytes, and whether they differ from those it has.
func (written *document) cleaned(name string, entry *zip.File) ([]byte, bool, error) {
	if entry.Flags&0x1 != 0 {
		return nil, false, errUnread // a document with a password
	}
	rule := written.ruleOf(name)
	held := isHeldFile(name)
	if rule == nil && !held {
		if strings.HasSuffix(name, ".bin") && strings.Contains(name, "/embeddings/") {
			written.said.MayName = true
		}
		return nil, false, nil
	}
	if written.left -= int64(min(entry.UncompressedSize64, 1<<62)); written.left < 0 {
		return nil, false, ErrTooLarge
	}
	content, err := entry.Open()
	if err != nil {
		return nil, false, err
	}
	defer content.Close()
	if held {
		return written.held(content)
	}
	// Looked at first: a part of a long document nothing is changed in isn't held.
	changed, err := editXML(content, io.Discard, rule)
	if err != nil || !changed {
		return nil, false, err
	}
	again, err := entry.Open()
	if err != nil {
		return nil, false, err
	}
	defer again.Close()
	anew := heldBytes{}
	before := *written.said
	_, err = editXML(again, &anew, written.ruleOf(name))
	*written.said = before // counted once
	return anew.Bytes(), true, err
}

// isHeldFile says whether a part is a file the document holds: a picture, a
// film, a sound, or a document of its own.
func isHeldFile(name string) bool {
	for _, folder := range []string{"/media/", "pictures/", "bindata/", "media/", "thumbnails/"} {
		if strings.HasPrefix(name, strings.TrimPrefix(folder, "/")) || strings.Contains(name, folder) {
			return !strings.HasSuffix(name, ".xml") && !strings.HasSuffix(name, ".rels")
		}
	}
	return strings.HasPrefix(name, "docprops/thumbnail.") || strings.Contains(name, "/embeddings/") && !strings.HasSuffix(name, ".bin") && !strings.HasSuffix(name, ".rels")
}

// held is a file inside the document as it goes out; one that can't be
// read stays as it is, and is said.
func (written *document) held(content io.Reader) ([]byte, bool, error) {
	was, err := io.ReadAll(io.LimitReader(content, heldMost+1))
	if err != nil {
		return nil, false, err
	}
	anew, said := heldBytes{}, Said{}
	err = ErrTooLarge
	if len(was) <= heldMost {
		err = written.heldAnew(was, &anew, &said)
	}
	switch {
	case errors.Is(err, errNoMaker):
		return nil, false, nil
	case err != nil:
		written.said.MayName = true
		return nil, false, nil
	}
	written.said.MayName = written.said.MayName || said.MayName
	return anew.Bytes(), !bytes.Equal(anew.Bytes(), was), nil
}

// errNoMaker is a kind of file that keeps nothing of who made it.
var errNoMaker = errors.New("filetraces: nothing to take out")

func (written *document) heldAnew(was []byte, anew *heldBytes, said *Said) error {
	head := was[:min(len(was), 4096)]
	switch kind := KindOfPicture(head); {
	case kind == PictureJPEG || kind == PicturePNG || kind == PictureGIF || kind == PictureWebP:
		return CopyPicture(kind, bytes.NewReader(was), anew)
	case kind == PictureSVG:
		_, err := editXML(bytes.NewReader(was), anew, wordsRules(said, written.author))
		return err
	case bytes.HasPrefix(was, []byte("PK\x03\x04")):
		if written.inside >= insideMost {
			return ErrTooLarge
		}
		return cleanDocument(bytes.NewReader(was), int64(len(was)), anew, written.author, said, written.inside+1)
	case isMedia(head):
		cleaned, err := CleanMedia(bytes.NewReader(was))
		if err == nil && len(cleaned) == 0 {
			err = errUnread
		}
		if err != nil {
			return err
		}
		_, err = anew.Write(cleaned)
		return err
	case namesItsMaker(head):
		return errUnread
	}
	return errNoMaker
}

func signs(name string) bool {
	return strings.HasPrefix(name, "_xmlsignatures/") || name == "meta-inf/documentsignatures.xml" || name == "meta-inf/signature.xml"
}

// localPlace is what stays of a link to a place on a computer — its last
// part —, and whether it is one: the way there names whose computer it was.
func localPlace(address string) (string, bool) {
	lower := strings.ToLower(address)
	if !strings.HasPrefix(lower, "file:") && !strings.HasPrefix(address, `\\`) && !(len(lower) > 2 && lower[0] >= 'a' && lower[0] <= 'z' && lower[1] == ':' && (lower[2] == '\\' || lower[2] == '/')) {
		return address, false
	}
	last := path.Base(strings.ReplaceAll(address, `\`, "/"))
	if last == "." || last == "/" {
		last = ""
	}
	return last, true
}
