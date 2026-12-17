package filetext

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"strconv"
)

// The PDF reader sizes its table of objects by what the file's cross-
// reference sections say — the number of objects, where each run of them
// starts — and follows their chain of earlier sections without end. A file
// that names billions of objects makes it ask for more memory than there is
// in one step, past any watch; one whose chain names itself, read it for
// ever. Before the reader opens a file, the sections are walked here and a
// file whose sections ask for more than any real one does is not read. A
// section this walk can't make out is left to the reader to judge.
//
// A chain is as long as the file was saved: most programs save, sign and
// fill in a PDF by adding to its end, a section each time, so a contract or
// a commented draft may have hundreds. Their number is no reason to leave a
// file unread; what following them costs is, and it is counted against the
// file's budget (budget.go) — the bytes of each section, and the rows a
// stream's section has the reader unpack.

const (
	// pdfMaxObjects is the most objects a file's sections may name: some
	// two million, more than any real document holds.
	pdfMaxObjects = 1 << 21
	// pdfMaxFieldBytes is the widest field of a cross-reference stream.
	pdfMaxFieldBytes = 8
)

var (
	errPDFObjectsPastBound  = errors.New("the PDF names more objects than it can hold")
	errPDFSectionsPastBound = errors.New("the PDF's cross-reference sections take more reading than a file may")
)

// pdfCheckCrossReferences walks a PDF's cross-reference sections from the
// last, failing a file whose sections name too many objects, loop, take
// more than the file's budget to follow, or give a stream's fields or rows
// more room than a real one needs.
func pdfCheckCrossReferences(source io.ReaderAt, size int64, collected *textCollector) error {
	tail := make([]byte, min(size, 1024))
	if _, err := source.ReadAt(tail, size-int64(len(tail))); err != nil && !errors.Is(err, io.EOF) {
		return nil
	}
	at := bytes.LastIndex(tail, []byte("startxref"))
	if at < 0 {
		return nil
	}
	fields := bytes.Fields(tail[at+len("startxref"):])
	if len(fields) == 0 {
		return nil
	}
	offset, err := strconv.ParseInt(string(fields[0]), 10, 64)
	seen := map[int64]bool{}
	for err == nil && offset >= 0 && offset < size {
		if seen[offset] {
			return errors.New("the PDF's cross-reference sections loop")
		}
		seen[offset] = true
		var next int64
		var more bool
		next, more, err = pdfCheckSection(source, offset, size, collected)
		// The reader follows every section before it reads a word, so a
		// chain the budget ends on gives none.
		if err == nil && collected.done() {
			return errPDFSectionsPastBound
		}
		if !more {
			return err
		}
		offset = next
	}
	return err
}

// pdfSectionReader reads the file from a section on, counting what it takes
// in and ending with the file's budget.
type pdfSectionReader struct {
	section   io.Reader
	collected *textCollector
}

func (reader pdfSectionReader) Read(buffer []byte) (int, error) {
	if reader.collected.done() {
		return 0, io.EOF
	}
	read, err := reader.section.Read(buffer)
	reader.collected.spend(read)
	return read, err
}

// pdfStreamRows is what a stream's section has the reader unpack: its rows,
// as many as its Index names or else its Size, each its W's fields wide.
func pdfStreamRows(values map[string]pdfOperand) int {
	rows, width := values["Size"].number, 0.0
	if index, ok := values["Index"]; ok && index.kind == pdfArray {
		rows = 0
		for at := 1; at < len(index.items); at += 2 {
			rows += index.items[at].number
		}
	}
	for _, field := range values["W"].items {
		width += field.number
	}
	return int(rows * max(width, 1))
}

// pdfCheckSection checks one section — a table and its trailer, or a stream
// — and gives the offset of the one before it, if any.
func pdfCheckSection(source io.ReaderAt, offset, size int64, collected *textCollector) (int64, bool, error) {
	section := pdfSectionReader{section: io.NewSectionReader(source, offset, size-offset), collected: collected}
	lexer := &pdfLexer{in: bufio.NewReader(section), collected: collected}
	kind, first, word := lexer.token()
	values := map[string]pdfOperand{}
	switch {
	case kind == pdfOperator && word == "xref":
		for {
			kind, start, word := lexer.token()
			if kind == pdfOperator && word == "trailer" {
				break
			}
			_, count, _ := lexer.token()
			if kind != pdfValue || start.kind != pdfNumber || count.kind != pdfNumber {
				return 0, false, nil
			}
			if start.number < 0 || count.number < 0 || start.number+count.number > pdfMaxObjects {
				return 0, false, errPDFObjectsPastBound
			}
			for entry := 0; entry < int(count.number)*3; entry++ {
				if kind, _, _ := lexer.token(); kind == pdfEnd {
					return 0, false, nil
				}
			}
		}
		if kind, _, _ := lexer.token(); kind != pdfDictionaryOpen {
			return 0, false, nil
		}
		values = lexer.dictionaryNumbers()
	case kind == pdfValue && first.kind == pdfNumber:
		if _, generation, _ := lexer.token(); generation.kind != pdfNumber {
			return 0, false, nil
		}
		if kind, _, word := lexer.token(); kind != pdfOperator || word != "obj" {
			return 0, false, nil
		}
		if kind, _, _ := lexer.token(); kind != pdfDictionaryOpen {
			return 0, false, nil
		}
		values = lexer.dictionaryNumbers()
		if value, ok := values["Size"]; ok && (value.kind != pdfNumber || value.number < 0 || value.number > pdfMaxObjects) {
			return 0, false, errPDFObjectsPastBound
		}
		if index, ok := values["Index"]; ok && index.kind == pdfArray {
			for at := 0; at+1 < len(index.items); at += 2 {
				if index.items[at].number < 0 || index.items[at+1].number < 0 ||
					index.items[at].number+index.items[at+1].number > pdfMaxObjects {
					return 0, false, errPDFObjectsPastBound
				}
			}
		}
		if widths, ok := values["W"]; ok && widths.kind == pdfArray {
			for _, width := range widths.items {
				if width.number < 0 || width.number > pdfMaxFieldBytes {
					return 0, false, errors.New("the PDF's cross-reference stream is malformed")
				}
			}
		}
		if columns, ok := values["Columns"]; ok && (columns.number < 0 || columns.number > 1<<16) {
			return 0, false, errors.New("the PDF's cross-reference stream is malformed")
		}
		collected.spend(pdfStreamRows(values))
	default:
		return 0, false, nil
	}
	previous, ok := values["Prev"]
	if !ok || previous.kind != pdfNumber {
		return 0, false, nil
	}
	return int64(previous.number), true, nil
}

// dictionaryNumbers reads a dictionary's numbers and arrays of numbers by
// key, those of the dictionaries inside it too, up to its closing brackets.
func (lexer *pdfLexer) dictionaryNumbers() map[string]pdfOperand {
	values := map[string]pdfOperand{}
	key, depth := "", 1
	for depth > 0 && !lexer.collected.done() {
		kind, value, _ := lexer.token()
		switch kind {
		case pdfEnd:
			return values
		case pdfDictionaryOpen:
			depth++
		case pdfDictionaryClose:
			depth--
		case pdfArrayOpen:
			if key != "" {
				values[key] = lexer.array(0)
				key = ""
			} else {
				lexer.array(0)
			}
		case pdfValue:
			switch {
			case value.kind == pdfName && key == "":
				key = value.text
			case value.kind == pdfNumber && key != "":
				if _, taken := values[key]; !taken {
					values[key] = value
				}
				key = ""
			default:
				key = ""
			}
		default:
			key = ""
		}
	}
	return values
}
