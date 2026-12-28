package filetext

import (
	"io"

	"github.com/ledongthuc/pdf"
)

// The PDF reader parses a file's objects; what is built on them — the walk
// over the pages, a page's inherited resources, its content streams — is
// done here, bounded by the file's budget (budget.go): the reader's own walk
// starts from the top for every page and believes the page count the file
// gives, follows a page's parents without end, and reads a page's content
// with no bound on what it unpacks to or keeps.

const (
	// pdfMaxDepth is how deep the page tree and a page's parents are
	// followed; a real tree is a few levels deep.
	pdfMaxDepth = 64
	// pdfNodeCost is what visiting a node of the page tree counts against
	// the budget, about the bytes a node takes in the file.
	pdfNodeCost = 64
	// pdfMaxContentStreams are the most streams a page's content is read
	// from.
	pdfMaxContentStreams = 1 << 12
)

// pdfPages calls page for each page of a PDF in its order. A node that
// names itself among its kids, or a tree deeper than pdfMaxDepth, ends where
// the budget does, the file read in part.
func pdfPages(reader *pdf.Reader, collected *textCollector, page func(pdf.Value)) {
	var walk func(node pdf.Value, depth int)
	walk = func(node pdf.Value, depth int) {
		if collected.done() {
			return
		}
		collected.spend(pdfNodeCost)
		switch node.Key("Type").Name() {
		case "Page":
			page(node)
		case "Pages":
			if depth >= pdfMaxDepth {
				collected.cut = true
				return
			}
			kids := node.Key("Kids")
			for index := 0; index < kids.Len() && !collected.done(); index++ {
				walk(kids.Index(index), depth+1)
			}
		}
	}
	walk(reader.Trailer().Key("Root").Key("Pages"), 0)
}

// pdfInherited is a page's value for key, from the page or the nearest node
// above it that has one, as resources are inherited.
func pdfInherited(page pdf.Value, key string) pdf.Value {
	for node, depth := page, 0; !node.IsNull() && depth < pdfMaxDepth; node, depth = node.Key("Parent"), depth+1 {
		if value := node.Key(key); !value.IsNull() {
			return value
		}
	}
	return pdf.Value{}
}

// pdfStreamReader is a stream's decoded bytes, or false for a stream the
// reader can't decode or would decode with a buffer the file sizes itself
// (a predictor's columns).
func pdfStreamReader(stream pdf.Value) (reader io.Reader, ok bool) {
	if stream.Kind() != pdf.Stream {
		return nil, false
	}
	decodable := func(name string, parameters pdf.Value) bool {
		switch name {
		case "FlateDecode":
			predictor := parameters.Key("Predictor")
			if predictor.Kind() == pdf.Null {
				return true
			}
			columns := parameters.Key("Columns").Int64()
			return predictor.Int64() == 12 && columns >= 0 && columns <= 1<<16
		case "ASCII85Decode":
			return len(parameters.Keys()) == 0
		}
		return false
	}
	filter, parameters := stream.Key("Filter"), stream.Key("DecodeParms")
	switch filter.Kind() {
	case pdf.Null:
	case pdf.Name:
		if !decodable(filter.Name(), parameters) {
			return nil, false
		}
	case pdf.Array:
		if filter.Len() > 8 {
			return nil, false
		}
		for index := 0; index < filter.Len(); index++ {
			if !decodable(filter.Index(index).Name(), parameters.Index(index)) {
				return nil, false
			}
		}
	default:
		return nil, false
	}
	defer func() {
		if recover() != nil {
			reader, ok = nil, false
		}
	}()
	return stream.Reader(), true
}

// pdfContentReader reads a page's content streams as one, a space between
// each, as a viewer reads them; a stream it can't decode is left out, the
// file read in part, and missed says so of the page.
type pdfContentReader struct {
	contents  pdf.Value
	next      int
	current   io.Reader
	between   bool
	missed    bool
	collected *textCollector
}

func (content *pdfContentReader) Read(buffer []byte) (int, error) {
	for len(buffer) > 0 {
		if content.between {
			content.between = false
			buffer[0] = ' '
			return 1, nil
		}
		if content.current != nil {
			read, err := content.current.Read(buffer)
			if read > 0 {
				return read, nil
			}
			if err == nil {
				continue
			}
			if err != io.EOF {
				content.collected.cut, content.missed = true, true
			}
			content.current, content.between = nil, true
			continue
		}
		stream := content.contents
		if content.contents.Kind() == pdf.Array {
			if content.next >= content.contents.Len() {
				return 0, io.EOF
			}
			if content.next >= pdfMaxContentStreams {
				content.collected.cut, content.missed = true, true
				return 0, io.EOF
			}
			stream = content.contents.Index(content.next)
		} else if content.next > 0 {
			return 0, io.EOF
		}
		content.next++
		reader, ok := pdfStreamReader(stream)
		if !ok {
			content.collected.cut, content.missed = true, true
			continue
		}
		content.current = reader
	}
	return 0, nil
}
