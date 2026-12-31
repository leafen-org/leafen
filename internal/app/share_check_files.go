//go:build !leafen_noapps

package app

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/filetext"
)

// All a shared file has is looked through, whatever kind its parts are: every
// file in it, and every text and value in those (share_check_values.go,
// share_check_words.go). A kind a later Leafen has is read the same way, as its
// archive and its JSON. What runs or is packed ends it; what is only there to be
// read is taken out beside the report, for whoever reviews it.

const (
	shareFindingsMost = 200
	shareListedMost   = 5000
	// shareTextMost bounds a text read whole, and shareEntryMost a file of an archive.
	shareTextMost  = 64 << 20
	shareEntryMost = 1 << 30
	// shareSaidMost is a thing's words told in the report itself; longer ones stand in a file.
	shareSaidMost = 1000
)

type shareLook struct {
	ctx    context.Context
	report *shareCheck
	folder string
	part   int
	// doored says the part's lines went by the door a page comes in by, which finds what in them reaches outside.
	doored bool
	// said are the words of the part being read, each after where it is, and made the files written.
	said strings.Builder
	made int
	// read is how many letters of the whole file there are to read so far.
	read int
	// named are the names of kinds, colours and the like already put before the reviewer.
	named map[string]bool
	// fields are the names of fields put before the reviewer, in the whole file: most are the services' own, and the same in each part.
	fields map[string]bool
}

func (looks *shareLook) found(rule, where, quote string) {
	if len(looks.report.Findings) < shareFindingsMost {
		looks.report.Findings = append(looks.report.Findings, shareFinding{Rule: rule, Part: looks.part, Where: onOneLine(where), Quote: appOneLine(quote, 200)})
	}
}

// list puts a thing before whoever reviews it, whole: words too many for the
// report go in a file beside it.
func (looks *shareLook) list(thing shareListed) {
	if len(looks.report.Listed) >= shareListedMost {
		if len(looks.report.Listed) == shareListedMost {
			looks.found(shareFoundUnlisted, thing.Where, fmt.Sprintf("over %d things to decide on", shareListedMost))
		}
		return
	}
	thing.Part, thing.Where = looks.part, onOneLine(thing.Where)
	if utf8.RuneCountInString(thing.Text) > shareSaidMost && thing.Path == "" {
		if at, err := looks.takeOut(thing.What+" "+thing.Where, ".txt", []byte(thing.Text)); err == nil {
			thing.Path, thing.Text = at, string([]rune(thing.Text)[:shareSaidMost])
		} else {
			looks.found(shareFoundUnlisted, thing.Where, "its words couldn't be written: "+err.Error())
		}
	}
	looks.report.Listed = append(looks.report.Listed, thing)
}

func (looks *shareLook) risky(where string, why bringin.RiskyKind) {
	switch why {
	case "":
	case bringin.RiskyMacro:
		looks.found(shareFoundMacro, where, "it has macros")
	case bringin.RiskyPacked:
		looks.found(shareFoundPacked, where, "an archive isn't taken, whatever is in it")
	default:
		looks.found(shareFoundRuns, where, "it runs on a computer")
	}
}

// takeOut writes something to be read beside the report, by a name of its own
// making: what a browser would run is written as text.
func (looks *shareLook) takeOut(where, ending string, data []byte) (string, error) {
	looks.made++
	name := fmt.Sprintf("%d-%d-%s%s", looks.part, looks.made, safeFileWord(path.Base(where)), ending)
	if err := os.MkdirAll(filepath.Join(looks.folder, "read"), 0o755); err != nil {
		return "", err
	}
	return "read/" + name, os.WriteFile(filepath.Join(looks.folder, "read", name), data, 0o644)
}

func safeFileWord(name string) string {
	safe := strings.Map(func(letter rune) rune {
		if letter < 128 && (unicode.IsLetter(letter) || unicode.IsDigit(letter) || letter == '-') {
			return letter
		}
		return '-'
	}, name)
	return safe[max(0, len(safe)-60):]
}

// file reads one file of a part; the part itself is an archive of its service's.
func (looks *shareLook) file(name string, data *io.SectionReader, deep int) error {
	if err := looks.ctx.Err(); err != nil {
		return err
	}
	head := make([]byte, 512)
	n, err := data.ReadAt(head, 0)
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	head = head[:n]
	if deep == 0 {
		return looks.archive(name, data)
	}
	why, err := bringin.Risky(path.Base(name), data, data.Size())
	if err != nil {
		return err
	}
	if why != "" {
		looks.risky(name, why)
		return nil
	}
	if data.Size() == 0 {
		return nil
	}
	kind := filetext.KindOf("", name)
	packed := bytes.HasPrefix(head, []byte("PK\x03\x04"))
	switch {
	case packed && kind == "":
		looks.risky(name, bringin.RiskyPacked)
		return nil
	case kind != "":
		return looks.document(name, kind, packed, data)
	case utf8.Valid(trimHalfRune(head)) && !bytes.ContainsRune(head, 0):
		return looks.text(name, head, data, deep)
	}
	return looks.document(name, "", false, data)
}

func trimHalfRune(head []byte) []byte {
	for cut := 0; cut < utf8.UTFMax && cut < len(head); cut++ {
		if utf8.Valid(head[:len(head)-cut]) {
			return head[:len(head)-cut]
		}
	}
	return head
}

// archive reads a part: its service's own files, and people's, one after another.
func (looks *shareLook) archive(name string, data *io.SectionReader) error {
	archive, err := zip.NewReader(data, data.Size())
	if err != nil {
		looks.found(shareFoundKind, name, "it can't be looked into")
		return nil
	}
	files := map[string]*io.SectionReader{}
	for _, entry := range archive.File {
		if entry.FileInfo().IsDir() {
			continue
		}
		where := name + "/" + entry.Name
		looks.letters(where+" (its name)", entry.Name)
		if entry.UncompressedSize64 > shareEntryMost {
			looks.found(shareFoundKind, where, "a file too large to look through")
			continue
		}
		opened, err := looks.unpacked(entry)
		if err != nil {
			looks.found(shareFoundKind, where, "a file that can't be read")
			continue
		}
		if entry.Name == workspaceExportFilesDataPath || entry.Name == workspaceExportFilesIndexPath {
			files[entry.Name] = opened
			continue
		}
		if err := looks.file(where, opened, 1); err != nil {
			return err
		}
	}
	return looks.pageFiles(name, files[workspaceExportFilesIndexPath], files[workspaceExportFilesDataPath])
}

// unpacked is an archive's file as one that can be read anywhere: in memory where
// it is small, else in a file that goes as the program ends.
func (looks *shareLook) unpacked(entry *zip.File) (*io.SectionReader, error) {
	opened, err := entry.Open()
	if err != nil {
		return nil, err
	}
	defer opened.Close()
	if entry.UncompressedSize64 <= shareTextMost {
		data, err := io.ReadAll(io.LimitReader(opened, shareTextMost+1))
		if err != nil {
			return nil, err
		}
		return io.NewSectionReader(bytes.NewReader(data), 0, int64(len(data))), nil
	}
	spool, err := os.CreateTemp("", "leafen-share-check-*")
	if err != nil {
		return nil, err
	}
	_ = os.Remove(spool.Name())
	size, err := io.Copy(spool, io.LimitReader(opened, shareEntryMost+1))
	if err != nil {
		return nil, errors.Join(err, spool.Close())
	}
	return io.NewSectionReader(spool, 0, size), nil
}

// pageFiles are a page's files, which stand one after another in one, each by
// its line of the index.
func (looks *shareLook) pageFiles(name string, index, data *io.SectionReader) error {
	if data == nil || data.Size() == 0 && (index == nil || index.Size() == 0) {
		return nil
	}
	if index == nil {
		looks.found(shareFoundKind, name, "files with nothing to say which they are")
		return nil
	}
	listed, err := io.ReadAll(io.NewSectionReader(index, 0, index.Size()))
	if err != nil {
		return err
	}
	end := int64(0)
	for raw := range bytes.Lines(listed) {
		line, err := decodeWorkspaceImportArchiveFile(bytes.TrimSuffix(raw, []byte("\n")), "", end)
		if err != nil {
			looks.found(shareFoundKind, name, "its files' index can't be read: "+err.Error())
			return nil
		}
		looks.letters(name+"/files/"+line.SourceID+"/"+line.Name+" (its name)", line.Name)
		// As it is kept once it is brought in (pages_bring_in_said.go).
		if line, err = line.broughtAs(); err != nil {
			looks.found(shareFoundKind, name, "its files' index can't be read: "+err.Error())
			return nil
		}
		where := name + "/files/" + line.SourceID + "/" + line.Name
		if line.Bytes > data.Size()-end {
			looks.found(shareFoundKind, where, "a file that isn't where its index says")
			return nil
		}
		if err := looks.file(where, io.NewSectionReader(data, end, line.Bytes), 2); err != nil {
			return err
		}
		end += line.Bytes
	}
	if end != data.Size() {
		looks.found(shareFoundKind, name, "files its index doesn't have")
	}
	return nil
}

// text reads a file of words: a service's own values, what a browser runs, or lines.
func (looks *shareLook) text(name string, head []byte, data *io.SectionReader, deep int) error {
	if data.Size() > shareTextMost {
		looks.found(shareFoundUnlisted, name, "a text too large to read")
		return nil
	}
	raw, err := io.ReadAll(io.NewSectionReader(data, 0, data.Size()))
	if err != nil {
		return err
	}
	kind := strings.ToLower(path.Ext(name))
	switch {
	case kind == ".html", kind == ".htm", kind == ".xhtml", kind == ".svg", kind == ".css", strings.HasPrefix(http.DetectContentType(head), "text/html"):
		return looks.code(name, string(raw))
	}
	if values, ok := jsonValues(raw); ok {
		looks.values(name, values)
	} else {
		looks.words(name, string(raw))
	}
	if deep > 1 {
		return looks.document(name, "", false, data)
	}
	return nil
}
