// Package sheetrows reads the sheets of an Office Open XML workbook (.xlsx)
// with the names their first row gives their columns, and adds a row under
// the last of a sheet: what a workflow of the messenger does to an office
// sheet ("시트에 행 추가"). Everything else the workbook holds — the other
// sheets, styles, formulas, pictures — is copied byte for byte; the sheet
// written to keeps every row it had and gains one at its end.
//
// A workbook is someone's file, so what reading one costs is bounded
// whatever it says of itself: its parts are read as they unpack, never held
// whole, to a bound in all and for a time, and one past them is
// ErrTooLarge. Where the platform starts processes, it is read in one of
// its own (apart.go).
package sheetrows

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/filetext"
)

// Column is one a sheet's first row names: its letters ("C") and its name.
type Column struct {
	Ref  string `json:"ref"`
	Name string `json:"name"`
}

// Tab is a sheet of the workbook, by its name, with its named columns.
type Tab struct {
	Name    string   `json:"name"`
	Columns []Column `json:"columns"`
}

// Errors a workbook gives: not one, no sheet of that name, no names in its
// first row to put the values under, and one past what a workbook is read
// to.
var (
	ErrNotWorkbook = errors.New("sheetrows: not an .xlsx workbook")
	ErrNoSheet     = errors.New("sheetrows: no sheet of that name")
	ErrNoColumns   = errors.New("sheetrows: the sheet's first row names no columns")
	ErrTooLarge    = errors.New("sheetrows: the workbook is too large to read")
)

// What reading a workbook may cost.
const (
	// unpackedMost is the most of its parts read unpacked, one read twice
	// counted twice: twice what a file's words are read of (filetext), as a
	// sheet a row is added to is read twice, to its end and as it is written.
	unpackedMost = 2 * filetext.MaxDecodedBytes
	// timeMost is how long reading it may take.
	timeMost = 60 * time.Second
	// sheetsMost is the most sheets it may name, as many as a spreadsheet
	// program opens, and relationsMost the most relationships of its parts.
	sheetsMost    = 10_000
	relationsMost = 4 * sheetsMost
	// columnsMost is the most columns a sheet has (XFD), and namesMost the
	// most of the names of its sheets and their columns given, in all.
	columnsMost = 1 << 14
	namesMost   = 4 << 20
	// nameLongest is the most of a column's name read: as much as a cell
	// holds, 32,767 characters.
	nameLongest = 4 * 32767
)

type workbook struct {
	ctx    context.Context
	reader *zip.Reader
	parts  map[string]*zip.File
	sheets []sheetPart
	// left is what reading may still take unpacked, and over says it ran
	// out; named is what the names given take.
	left  int64
	over  bool
	named int
}

type sheetPart struct{ name, path string }

func open(ctx context.Context, data []byte) (*workbook, error) {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, ErrNotWorkbook
	}
	book := &workbook{ctx: ctx, reader: reader, parts: map[string]*zip.File{}, left: unpackedMost}
	for _, file := range reader.File {
		if book.parts[file.Name] == nil {
			book.parts[file.Name] = file
		}
	}
	targets := map[string]string{}
	err = book.each("xl/_rels/workbook.xml.rels", false, func(token xml.Token) error {
		if one, ok := token.(xml.StartElement); ok && one.Name.Local == "Relationship" {
			if len(targets) == relationsMost {
				return ErrTooLarge
			}
			target := attr(one, "Target")
			if strings.HasPrefix(target, "/") {
				target = strings.TrimPrefix(target, "/")
			} else {
				target = path.Join("xl", target)
			}
			targets[attr(one, "Id")] = target
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = book.each("xl/workbook.xml", false, func(token xml.Token) error {
		one, ok := token.(xml.StartElement)
		if !ok || one.Name.Local != "sheet" {
			return nil
		}
		if len(book.sheets) == sheetsMost {
			return ErrTooLarge
		}
		if target := targets[attrIn(one, "id", "relationships")]; target != "" {
			book.sheets = append(book.sheets, sheetPart{name: attr(one, "name"), path: target})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return book, nil
}

// part opens a part to be read within what reading may still take.
func (book *workbook) part(name string) (io.ReadCloser, error) {
	file := book.parts[name]
	if file == nil {
		return nil, ErrNotWorkbook
	}
	opened, err := file.Open()
	if err != nil {
		return nil, ErrNotWorkbook
	}
	return struct {
		io.Reader
		io.Closer
	}{&allowed{book, opened}, opened}, nil
}

// each walks a part's tokens, raw (each name with the prefix it is written
// with) or with its names' spaces, until visit fails or the part ends; one
// that can't be read past some point is what was read of it. A part the
// workbook doesn't have is ErrNotWorkbook, and reading past what it may take
// ErrTooLarge.
func (book *workbook) each(name string, raw bool, visit func(xml.Token) error) error {
	opened, err := book.part(name)
	if err != nil {
		return err
	}
	defer opened.Close()
	decoder := xml.NewDecoder(opened)
	for {
		var token xml.Token
		if raw {
			token, err = decoder.RawToken()
		} else {
			token, err = decoder.Token()
		}
		if book.over {
			return ErrTooLarge
		}
		if err != nil {
			return nil
		}
		if err := visit(token); err != nil {
			return err
		}
	}
}

// allowed reads a part while reading the workbook may still take more.
type allowed struct {
	book *workbook
	from io.Reader
}

func (read *allowed) Read(into []byte) (int, error) {
	if err := read.book.ctx.Err(); err != nil {
		read.book.over = true
		return 0, fmt.Errorf("%w: %w", ErrTooLarge, err)
	}
	if read.book.left <= 0 {
		read.book.over = true
		return 0, ErrTooLarge
	}
	count, err := read.from.Read(into[:min(int64(len(into)), read.book.left)])
	read.book.left -= int64(count)
	return count, err
}

// name counts a name given against what the names may take in all.
func (book *workbook) name(words string) error {
	if book.named += len(words); book.named > namesMost {
		return ErrTooLarge
	}
	return nil
}

func attr(start xml.StartElement, local string) string {
	for _, one := range start.Attr {
		if one.Name.Local == local && one.Name.Space == "" {
			return one.Value
		}
	}
	return ""
}

// attrIn is an attribute of a namespace whose name has space in it (the
// relationships' id, transitional or strict).
func attrIn(start xml.StartElement, local, space string) string {
	for _, one := range start.Attr {
		if one.Name.Local == local && strings.Contains(one.Name.Space, space) {
			return one.Value
		}
	}
	return ""
}

// Tabs are the workbook's sheets, in its order, each with the columns its
// first row names.
func Tabs(data []byte) ([]Tab, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeMost)
	defer cancel()
	return tabsOf(ctx, data)
}

func tabsOf(ctx context.Context, data []byte) ([]Tab, error) {
	book, err := open(ctx, data)
	if err != nil {
		return nil, err
	}
	// A part several sheets name is read once; one the workbook doesn't
	// have is no tab.
	read := map[string]*scanned{}
	for _, sheet := range book.sheets {
		if _, done := read[sheet.path]; done {
			continue
		}
		found, err := book.scan(sheet.path, false)
		if errors.Is(err, ErrTooLarge) {
			return nil, err
		}
		read[sheet.path] = found
	}
	if err := book.sharedOf(read); err != nil {
		return nil, err
	}
	tabs := []Tab{}
	for _, sheet := range book.sheets {
		if read[sheet.path] == nil {
			continue
		}
		if err := book.name(sheet.name); err != nil {
			return nil, err
		}
		tabs = append(tabs, Tab{Name: sheet.name, Columns: read[sheet.path].columns()})
	}
	return tabs, nil
}

// Append is the workbook with a row under the last of a sheet, each value
// under the column its first row gives that name; a column given nothing is
// left empty there. A value that is a plain number is kept as one.
func Append(data []byte, sheet string, values map[string]string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeMost)
	defer cancel()
	return appendTo(ctx, data, sheet, values)
}

func appendTo(ctx context.Context, data []byte, sheet string, values map[string]string) ([]byte, error) {
	book, err := open(ctx, data)
	if err != nil {
		return nil, err
	}
	at := slices.IndexFunc(book.sheets, func(one sheetPart) bool { return one.name == sheet })
	if at < 0 {
		return nil, ErrNoSheet
	}
	target := book.sheets[at].path
	// It is read to its end, then again as it is written: one that says it
	// is more than that may take isn't begun.
	if file := book.parts[target]; file != nil && file.UncompressedSize64 > uint64(book.left/2) {
		return nil, ErrTooLarge
	}
	found, err := book.scan(target, true)
	if err != nil {
		return nil, err
	}
	if err := book.sharedOf(map[string]*scanned{target: found}); err != nil {
		return nil, err
	}
	columns := found.columns()
	if len(columns) == 0 {
		return nil, ErrNoColumns
	}
	edits, err := found.edits(columns, max(found.last, 1)+1, values)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	writer := zip.NewWriter(&out)
	for _, file := range book.reader.File {
		if file != book.parts[target] {
			if err := writer.Copy(file); err != nil {
				return nil, err
			}
			continue
		}
		header := file.FileHeader
		header.Method = zip.Deflate
		header.CompressedSize64, header.UncompressedSize64, header.CRC32 = 0, 0, 0
		into, err := writer.CreateHeader(&header)
		if err != nil {
			return nil, err
		}
		if err := book.rewrite(target, into, edits); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
