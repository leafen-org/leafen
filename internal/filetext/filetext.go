// Package filetext reads the words of office and PDF files — pdf, docx,
// xlsx, pptx, HWP, HWPX, OpenDocument (odt, ods, odp) and older Office (doc,
// xls, ppt), and what a ZIP holds — lightly: the text only, no layout, a line a paragraph, cell or
// slide line. It is how the documents and every service beside them find a
// file by the words in it without anyone opening it: each keeps the text it
// reads beside its own file and searches it as it searches its own words.
//
// A file is someone's upload, so it may be broken or made to mislead: what
// reading one costs is bounded whatever it says of itself (budget.go), and
// the reading runs in a process of its own where the platform gives one
// (apart.go), so a file that still gets the better of a reader ends as
// unread and never takes the server down.
//
// The package keeps to the standard library, the PDF reader and the
// character sets of older Korean, Japanese and Chinese files, so a service
// built on it carries nothing of the documents' code or of PocketBase.
package filetext

import (
	"archive/zip"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// MaxSourceBytes is the largest file read: one past it is left unread,
	// as one whose words are only partly known.
	MaxSourceBytes = 64 << 20
	// MaxRunes are the most characters of a file's words Extract gives.
	MaxRunes = 2_000_000
	// maxPartBytes is the most of one part of a file — a zip's XML part, an
	// HWP section, a PDF page's content — read.
	maxPartBytes = 32 << 20
)

// Extract reads a file's words, at most MaxRunes of them, and whether it
// stopped short of the rest; kind is the reader KindOf gave the file, and
// size the bytes source holds. A reader that trips over a file fails it,
// never the program.
func Extract(kind string, source io.ReaderAt, size int64) (text string, cut bool, err error) {
	return ExtractContext(context.Background(), kind, source, size)
}

// ExtractContext is Extract that gives up when ctx ends, as when the server
// stops: a reading in a process of its own is ended then.
func ExtractContext(ctx context.Context, kind string, source io.ReaderAt, size int64) (text string, cut bool, err error) {
	read, err := ReadContext(ctx, kind, source, size)
	return read.Text, read.Cut, err
}

// Reading is what is read of a file: its words, whether they stop short of the
// rest, and whether it holds edits somebody suggested that wait to be taken or
// turned down — a Word file's tracked changes, an HWPX's and an OpenDocument
// text's. SuggestedUnseen says that some of a file that may hold them wasn't
// looked at — larger than is read, its reading stopped at a bound or failed
// part way — and none was seen in the rest: whether it holds any isn't known.
// Looking for them goes on past the words kept (MaxRunes), within the file's
// budget, so a long text is looked at to its end.
//
// UnreadPages are a PDF's pages, by number from 1 and at most the first
// thousand of them, with words that couldn't be read — in a font whose codes
// say nothing of their letters, or in a part of the page that is broken: Text
// has the rest of what they say. A ZIP that holds such a PDF is Cut.
type Reading struct {
	Text            string
	Cut             bool
	Suggested       bool
	SuggestedUnseen bool
	UnreadPages     []int
}

// NotesSuggested says whether reading a kind of file looks for suggested
// edits: those of a Word file, an HWPX and an OpenDocument text.
func NotesSuggested(kind string) bool { return kind == "docx" || kind == "hwpx" || kind == "odt" }

// ReadContext is ExtractContext with all that is read of a file.
func ReadContext(ctx context.Context, kind string, source io.ReaderAt, size int64) (Reading, error) {
	if size > MaxSourceBytes {
		return Reading{Cut: true, SuggestedUnseen: NotesSuggested(kind)}, nil
	}
	if read, err, ran := extractApart(ctx, kind, source, size); ran {
		return read, err
	}
	return extractHere(kind, source, size, time.Now().Add(readTimeLimit))
}

// extractHere reads a file in this process, giving up at deadline with the
// words read by then.
func extractHere(kind string, source io.ReaderAt, size int64, deadline time.Time) (read Reading, err error) {
	collected := &textCollector{deadline: deadline, seeking: NotesSuggested(kind)}
	defer func() {
		if recovered := recover(); recovered != nil {
			collected.fail(fmt.Errorf("the %s reader failed: %v", kind, recovered))
		}
		read.Text, read.Cut, err = collected.result()
		// A ZIP's own are none, whatever the files in it hold.
		read.Suggested = err == nil && collected.suggested && NotesSuggested(kind)
		read.SuggestedUnseen = collected.seeking && !read.Suggested && (collected.over || collected.partStopped || collected.err != nil)
		if kind == ArchiveKind {
			read.Cut = read.Cut || err == nil && len(collected.unreadPages) > 0
		} else if err == nil {
			read.UnreadPages = collected.unreadPages
		}
	}()
	if kind == ArchiveKind {
		collected.fail(archiveText(source, size, collected))
	} else {
		collected.fail(kindText(kind, source, size, collected))
	}
	return
}

// kindText reads a file of a kind KindOf gives.
func kindText(kind string, source io.ReaderAt, size int64, collected *textCollector) error {
	// A Hangul file is read as what it is, whichever of the two its type says.
	if kind == "hwp" && isZip(source) {
		kind = "hwpx"
	}
	switch kind {
	case "pdf":
		return pdfText(source, size, collected)
	case "docx", "xlsx", "pptx", "hwpx", "odt", "ods", "odp":
		archive, err := zip.NewReader(source, size)
		if err != nil {
			return err
		}
		// One a password keeps shut keeps its words (kept.go).
		if shut, err := archiveShut(archive, collected); err != nil || shut {
			return err
		}
		switch kind {
		case "hwpx":
			return hwpxText(archive, collected)
		case "odt", "ods", "odp":
			return odfText(archive, kind, collected)
		}
		return ooxmlText(archive, kind, collected)
	case "hwp":
		return hwpText(source, size, collected)
	case "doc", "xls", "ppt":
		return legacyOfficeText(kind, source, size, collected)
	}
	return errors.New("no reader for this file")
}

func isZip(source io.ReaderAt) bool {
	var head [4]byte
	_, err := source.ReadAt(head[:], 0)
	return err == nil && string(head[:]) == "PK\x03\x04"
}

var ooxmlNumbered = regexp.MustCompile(`(\d+)\.xml$`)

// ooxmlText reads the words of an Office Open XML file: a document's body,
// headers and footers; a workbook's sheet names, shared strings and cells;
// a presentation's slides in their order.
func ooxmlText(archive *zip.Reader, kind string, collected *textCollector) error {
	parts := zipParts(archive)
	matching := func(prefix string) []string {
		type numbered struct {
			name   string
			number int
			has    bool
		}
		found := []numbered{}
		for name := range parts {
			if strings.HasPrefix(name, prefix) && strings.HasSuffix(name, ".xml") && !strings.Contains(name[len(prefix):], "/") {
				entry := numbered{name: name}
				if match := ooxmlNumbered.FindStringSubmatch(name); match != nil {
					entry.number, _ = strconv.Atoi(match[1])
					entry.has = true
				}
				found = append(found, entry)
			}
		}
		sort.Slice(found, func(left, right int) bool {
			a, b := found[left], found[right]
			if a.has && b.has && a.number != b.number {
				return a.number < b.number
			}
			return a.name < b.name
		})
		names := make([]string, len(found))
		for index, entry := range found {
			names[index] = entry.name
		}
		return names
	}
	// A part that fails is kept as the file's failure and the rest are read.
	read := func(name string, text map[string]bool, line map[string]bool, attribute string) {
		file, ok := parts[name]
		if !ok || collected.done() {
			return
		}
		reader, err := file.Open()
		if err != nil {
			collected.fail(err)
			return
		}
		defer reader.Close()
		collected.fail(xmlText(collected.part(reader), text, line, attribute, collected))
	}
	switch kind {
	case "docx":
		names := append([]string{"word/document.xml"}, matching("word/header")...)
		for _, name := range append(names, matching("word/footer")...) {
			read(name, map[string]bool{"t": true}, map[string]bool{"p": true, "tab": true, "br": true}, "")
		}
	case "xlsx":
		read("xl/workbook.xml", nil, nil, "name")
		read("xl/sharedStrings.xml", map[string]bool{"t": true}, map[string]bool{"si": true}, "")
		for _, name := range matching("xl/worksheets/") {
			read(name, map[string]bool{"t": true, "v": true}, map[string]bool{"c": true}, "t")
		}
	case "pptx":
		for _, name := range matching("ppt/slides/") {
			read(name, map[string]bool{"t": true}, map[string]bool{"p": true}, "")
		}
	}
	return nil
}

// zipParts are a zip's entries by name. Entries that share their bytes with
// one read before are left out: a zip may name the same bytes a hundred
// thousand times, which would read them as often.
func zipParts(archive *zip.Reader) map[string]*zip.File {
	parts := map[string]*zip.File{}
	seen := map[int64]bool{}
	for _, file := range archive.File {
		offset, err := file.DataOffset()
		if err != nil || seen[offset] {
			continue
		}
		seen[offset] = true
		parts[file.Name] = file
	}
	return parts
}

// suggestedEdits are the elements a suggested edit is written with, by the
// prefix their writers give them: Word's insertions, deletions, moves and
// changes of form (tracked changes), HWPX's insertions and deletions, and the
// changes an OpenDocument text lists.
var suggestedEdits = map[string]bool{
	"w:ins": true, "w:del": true, "w:moveFrom": true, "w:moveTo": true, "w:cellIns": true, "w:cellDel": true, "w:cellMerge": true,
	"w:rPrChange": true, "w:pPrChange": true, "w:sectPrChange": true, "w:tblPrChange": true, "w:trPrChange": true, "w:tcPrChange": true,
	"w:tblGridChange": true, "w:tblPrExChange": true, "w:numberingChange": true,
	"hp:insertBegin": true, "hp:deleteBegin": true, "text:changed-region": true,
}

// xmlText collects the character data of the elements named in text, ending
// a line at the elements named in line. With attribute "name" it takes the
// sheet names; with "t" it skips cells whose value is a shared string's
// number, the string itself being read from the shared strings. A part
// whose reading stopped at its limit or the file's budget keeps the words
// read, the file marked as read in part.
func xmlText(reader *partReader, text, line map[string]bool, attribute string, collected *textCollector) error {
	decoder := xml.NewDecoder(reader)
	decoder.Strict = false
	current := strings.Builder{}
	inText, sharedCell := false, false
	flush := func() {
		collected.add(current.String())
		current.Reset()
	}
	for !collected.done() {
		token, err := decoder.RawToken()
		if err == io.EOF {
			break
		}
		if err != nil {
			if reader.stopped {
				break
			}
			return err
		}
		switch element := token.(type) {
		case xml.StartElement:
			name := element.Name.Local
			if suggestedEdits[element.Name.Space+":"+name] {
				collected.suggested = true
			}
			if attribute == "name" && name == "sheet" {
				for _, attr := range element.Attr {
					if attr.Name.Local == "name" {
						collected.add(attr.Value)
					}
				}
			}
			if attribute == "t" && name == "c" {
				sharedCell = false
				for _, attr := range element.Attr {
					if attr.Name.Local == "t" && attr.Value == "s" {
						sharedCell = true
					}
				}
			}
			inText = text[name] && !(name == "v" && sharedCell)
		case xml.EndElement:
			name := element.Name.Local
			if text[name] {
				inText = false
			}
			if line[name] {
				if name == "tab" {
					current.WriteByte(' ')
				} else {
					flush()
				}
			}
		case xml.CharData:
			if inText {
				current.Write(element)
				current.WriteByte(' ')
				// A line that runs on without end is taken in pieces.
				if current.Len() > maxLineBytes {
					flush()
				}
			}
		}
	}
	flush()
	return nil
}
