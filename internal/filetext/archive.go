package filetext

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/korean"
)

// A ZIP is found by what is in it: the names of its files, and the words of
// those a reader here takes and of those that are text. It is somebody's
// upload like any other, so what looking into one costs is bounded, within the
// budget every file has (budget.go): how much of its list is read, how many
// files it is looked into for, how much of each and how many words in all. An
// archive inside it is known by its name alone, a file kept by a password too.

const (
	// ArchiveKind is the kind of a ZIP, which SearchKindOf gives beside those of KindOf.
	ArchiveKind = "zip"
	// archiveListBytes is the most of a ZIP's list of files read, some tens
	// of thousands of names, and archiveFilesMost how many of them are gone
	// through.
	archiveListBytes = 8 << 20
	archiveFilesMost = 20_000
	// archiveRunesMost is the most characters kept of all a ZIP holds,
	// archiveNameRunes of the names in it, and archiveFileRunes of any one
	// file, so a long log leaves room for what comes after it. A person may
	// have thousands of ZIPs, and an index holds many times what it is given.
	archiveRunesMost = 200_000
	archiveNameRunes = 100_000
	archiveFileRunes = 20_000
	// archiveTextBytes is the most read of a text file in a ZIP, and
	// archiveHeadBytes how much of a file tells whether it is one.
	archiveTextBytes = 1 << 20
	archiveHeadBytes = 4 << 10
)

// SearchKindOf is which reader finds a file by what is in it: KindOf's, or a
// ZIP's, whose words are for a search alone.
func SearchKindOf(contentType, name string) string {
	if kind := KindOf(contentType, name); kind != "" {
		return kind
	}
	switch strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0])) {
	case "application/zip", "application/x-zip-compressed", "application/x-zip":
		return ArchiveKind
	}
	if strings.EqualFold(path.Ext(name), ".zip") {
		return ArchiveKind
	}
	return ""
}

// archiveText reads a ZIP: the names of its files first, so that each is found
// however much the ones before it say, then their words.
func archiveText(source io.ReaderAt, size int64, collected *textCollector) error {
	list := &listReader{from: source, left: archiveListBytes}
	archive, err := zip.NewReader(list, size)
	if err != nil {
		if list.left <= 0 {
			collected.cut = true
			return nil
		}
		return err
	}
	list.read = true
	files := archive.File
	if len(files) > archiveFilesMost {
		files, collected.cut = files[:archiveFilesMost], true
	}
	collected.most = archiveNameRunes
	inKorean, names, within := NamedInKorean(archive), make([]string, len(files)), ""
	for at, file := range files {
		name := ArchiveName(file.Name, inKorean && file.NonUTF8)
		if name == "" || file.FileInfo().IsDir() || madeBySystem(name) {
			continue
		}
		names[at] = name
		if folder := path.Dir(name); folder != within && folder != "." {
			collected.add(folder)
			within = folder
		}
		collected.add(path.Base(name))
	}
	seen := map[int64]bool{}
	for at, file := range files {
		collected.most = min(archiveRunesMost, collected.runes+archiveFileRunes)
		if collected.done() {
			break
		}
		if names[at] == "" {
			continue
		}
		// Kept by a password: its name is all there is of it.
		if file.Flags&0x1 != 0 {
			collected.cut = true
			continue
		}
		// Files that share their bytes are read once (zipParts).
		if offset, err := file.DataOffset(); err != nil || seen[offset] {
			continue
		} else {
			seen[offset] = true
		}
		archivedText(file, names[at], collected)
	}
	return nil
}

// archivedText reads the words of one file in a ZIP. One that fails, whatever
// it is, leaves the rest to be read.
func archivedText(file *zip.File, name string, collected *textCollector) {
	defer func() {
		if recovered := recover(); recovered != nil {
			collected.fail(fmt.Errorf("the reader of %s failed: %v", path.Ext(name), recovered))
		}
	}()
	packed, err := file.Open()
	if err != nil {
		collected.fail(err)
		return
	}
	defer packed.Close()
	part := collected.part(packed)
	if kind := KindOf("", name); kind != "" {
		content, err := io.ReadAll(part)
		if err == nil && !part.stopped {
			err = kindText(kind, bytes.NewReader(content), int64(len(content)), collected)
		}
		collected.fail(err)
		return
	}
	content := make([]byte, archiveHeadBytes)
	read, err := io.ReadFull(part, content)
	content = content[:read]
	if err == nil && looksText(content) {
		var rest []byte
		rest, err = io.ReadAll(io.LimitReader(part, archiveTextBytes-archiveHeadBytes))
		content = append(content, rest...)
	}
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		collected.fail(err)
		return
	}
	if !looksText(content[:min(len(content), archiveHeadBytes)]) {
		return
	}
	if len(content) == archiveTextBytes {
		collected.cut = true
		content = wholeLines(content)
	}
	if text, _, told := ReadText(content); told {
		collected.add(text)
	}
}

// looksText says whether a file that begins so may be text: it holds no
// character a text doesn't, but for UTF-16's, which its mark tells or, with
// none, its bytes do (unmarkedUTF16).
func looksText(head []byte) bool {
	if bytes.HasPrefix(head, []byte{0xff, 0xfe}) || bytes.HasPrefix(head, []byte{0xfe, 0xff}) {
		return true
	}
	if _, name, _ := unmarkedUTF16(head[:len(head)&^1]); name != "" {
		return true
	}
	return !slices.ContainsFunc(head, func(one byte) bool { return one < 0x08 || one > 0x0d && one < 0x20 && one != 0x1b })
}

// wholeLines is a text cut at a length, up to its last whole line.
func wholeLines(content []byte) []byte {
	if at := bytes.LastIndexByte(content, '\n'); at > 0 {
		// Two bytes a character, where UTF-16 is.
		return content[:at&^1]
	}
	return content
}

// madeBySystem says whether a file in a ZIP is one a system puts beside the
// person's own, which they never see.
func madeBySystem(name string) bool {
	base := path.Base(name)
	return strings.HasPrefix(name, "__MACOSX/") || strings.HasPrefix(base, "._") || base == ".DS_Store" || base == "Thumbs.db"
}

// listReader reads a ZIP's list so far and no further, and once that is read
// whatever is asked of the ZIP.
type listReader struct {
	from io.ReaderAt
	left int64
	read bool
}

func (list *listReader) ReadAt(buffer []byte, offset int64) (int, error) {
	if !list.read {
		if list.left -= int64(len(buffer)); list.left <= 0 {
			return 0, io.ErrShortBuffer
		}
	}
	return list.from.ReadAt(buffer, offset)
}

// ArchiveName is a file's path in an archive as it is shown: within the
// archive, its folders parted by /, "" for none.
func ArchiveName(name string, inKorean bool) string {
	return strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(ArchiveText(name, inKorean), `\`, "/")), "/")
}

// ArchiveText is a name in an archive as text: one in no said encoding is
// read as UTF-8 where it is, else, or where the archive's names are in it, in
// the Korean code page (949) that archives made on a Korean Windows name
// their files in. Its letters are spelled as the archive has them.
func ArchiveText(name string, inKorean bool) string {
	if inKorean || !utf8.ValidString(name) {
		if read, err := korean.EUCKR.NewDecoder().String(name); err == nil && !strings.ContainsRune(read, utf8.RuneError) {
			name = read
		}
	}
	return strings.ToValidUTF8(name, "\uFFFD")
}

// NamedInKorean says whether a ZIP's names that say no encoding are in the
// Korean code page: one of them isn't UTF-8, so the others aren't either,
// though a short one may read as it.
func NamedInKorean(zipped *zip.Reader) bool {
	return slices.ContainsFunc(zipped.File, func(entry *zip.File) bool { return entry.NonUTF8 && !utf8.ValidString(entry.Name) })
}
