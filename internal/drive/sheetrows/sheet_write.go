package sheetrows

import (
	"bytes"
	"cmp"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	dimension   = regexp.MustCompile(`(<(?:[A-Za-z_][\w.-]*:)?dimension\s+ref=")([A-Z]+)(\d+)(?::([A-Z]+)(\d+))?(")`)
	plainNumber = regexp.MustCompile(`^-?(0|[1-9]\d{0,14})(\.\d+)?$`)
)

// edit is what is written in place of some of a sheet: what is there, given
// to with, read from where it begins to where it ends.
type edit struct {
	span
	with func(there []byte) []byte
}

// edits put a row of number row at the end of a sheet's data, in the prefix
// its elements are written with, and widen its dimensions to it.
func (found *scanned) edits(columns []Column, row int, values map[string]string) ([]edit, error) {
	if !found.ends {
		return nil, ErrNotWorkbook
	}
	prefix := found.prefix
	var cells bytes.Buffer
	fmt.Fprintf(&cells, `<%srow r="%d">`, prefix, row)
	lastColumn := ""
	for _, column := range columns {
		value, ok := values[column.Name]
		value = clean(value)
		if !ok || value == "" {
			continue
		}
		ref := column.Ref + strconv.Itoa(row)
		if plainNumber.MatchString(value) {
			fmt.Fprintf(&cells, `<%sc r="%s"><%sv>%s</%sv></%sc>`, prefix, ref, prefix, value, prefix, prefix)
		} else {
			fmt.Fprintf(&cells, `<%sc r="%s" t="inlineStr"><%sis><%st xml:space="preserve">`, prefix, ref, prefix, prefix)
			if err := xml.EscapeText(&cells, []byte(value)); err != nil {
				return nil, err
			}
			fmt.Fprintf(&cells, `</%st></%sis></%sc>`, prefix, prefix, prefix)
		}
		lastColumn = column.Ref
	}
	fmt.Fprintf(&cells, `</%srow>`, prefix)
	added := cells.Bytes()
	edits := []edit{}
	// The sheet's dimension, where it gives one, reaches the new row.
	for _, at := range found.dimensions {
		edits = append(edits, edit{at, func(there []byte) []byte {
			return dimension.ReplaceAllFunc(there, func(said []byte) []byte {
				parts := dimension.FindSubmatch(said)
				toColumn := string(parts[2])
				if len(parts[4]) > 0 {
					toColumn = string(parts[4])
				}
				if lastColumn != "" && indexOf(lastColumn) > indexOf(toColumn) {
					toColumn = lastColumn
				}
				return fmt.Appendf(nil, `%s%s%s:%s%d%s`, parts[1], parts[2], parts[3], toColumn, row, parts[6])
			})
		}})
	}
	if found.closed {
		edits = append(edits, edit{found.end, func([]byte) []byte {
			return fmt.Appendf(nil, `<%ssheetData>%s</%ssheetData>`, prefix, added, prefix)
		}})
	} else {
		edits = append(edits, edit{found.end, func([]byte) []byte { return added }})
	}
	slices.SortStableFunc(edits, func(one, other edit) int { return cmp.Compare(one.from, other.from) })
	return edits, nil
}

// rewrite writes a sheet as it is, with its edits, read again as it is
// written; edits come in their order in it.
func (book *workbook) rewrite(name string, into io.Writer, edits []edit) error {
	opened, err := book.part(name)
	if err != nil {
		return err
	}
	defer opened.Close()
	at := int64(0)
	for _, one := range edits {
		if one.from < at || one.to < one.from {
			return ErrNotWorkbook
		}
		if _, err := io.CopyN(into, opened, one.from-at); err != nil {
			return book.failed(err)
		}
		there := make([]byte, one.to-one.from)
		if _, err := io.ReadFull(opened, there); err != nil {
			return book.failed(err)
		}
		if _, err := into.Write(one.with(there)); err != nil {
			return err
		}
		at = one.to
	}
	if _, err := io.Copy(into, opened); err != nil {
		return book.failed(err)
	}
	return nil
}

// failed is what a part that couldn't be read again as it was read fails
// with: the bound it reached, or a workbook that isn't one.
func (book *workbook) failed(err error) error {
	if book.over {
		return ErrTooLarge
	}
	return fmt.Errorf("%w: %w", ErrNotWorkbook, err)
}

// clean is a value as a cell may hold it: no characters XML can't carry.
func clean(value string) string {
	return strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' || r >= 0x20 && r != 0xFFFE && r != 0xFFFF && !(r >= 0xD800 && r <= 0xDFFF) {
			return r
		}
		return -1
	}, strings.TrimSpace(value))
}
