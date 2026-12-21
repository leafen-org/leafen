package filenames

import (
	"bufio"
	"bytes"
	"io"
	"strings"
)

// A form's file part names its file in its header, and a browser writes the
// name there as the form encoding has it: a quote as "%22" and a line break
// as "%0D" or "%0A", any other character as it is — a tab, a bell, a unit
// separator among them. A header line holding such a control byte is refused
// by the multipart reader, whole: the upload of a file whose name held one
// failed, the file never read (ReadableParts).

// PartName is the name a form's file part gives: the quote and the line
// breaks its encoding writes as "%22", "%0D" and "%0A" back again, and only
// what follows its last "/" or "\" (Base) — a part names a file, never the
// folder it was in, whichever system sent it. Kept then keeps it.
func PartName(sent string) string {
	if strings.Contains(sent, "%") {
		sent = partEscapes.Replace(sent)
	}
	return Base(sent)
}

var partEscapes = strings.NewReplacer("%22", `"`, "%0D", "\r", "%0A", "\n", "%0d", "\r", "%0a", "\n")

// ReadableParts is a multipart body, of the given boundary, as the multipart
// reader can read it: in each part's header a control byte the reader
// refuses — any but a tab and the line's own end — is taken out, or made a
// space where it is a vertical tab or a form feed; nothing else of the body
// changes, a part's content never. A header holds no such byte but in a
// name, which keeps none (Kept).
func ReadableParts(body io.Reader, boundary string) io.Reader {
	return &readableParts{source: bufio.NewReaderSize(body, 64<<10), delimiter: []byte("--" + boundary), starts: true}
}

type readableParts struct {
	source    *bufio.Reader
	delimiter []byte
	// header says the lines read are a part's header; starts, that the next
	// byte starts a line.
	header, starts bool
	pending        []byte
	err            error
}

func (parts *readableParts) Read(into []byte) (int, error) {
	for len(parts.pending) == 0 && parts.err == nil {
		line, err := parts.source.ReadSlice('\n')
		if err != nil && err != bufio.ErrBufferFull {
			parts.err = err
		}
		parts.pending = parts.line(line, err == nil)
	}
	read := copy(into, parts.pending)
	parts.pending = parts.pending[read:]
	if len(parts.pending) == 0 {
		return read, parts.err
	}
	return read, nil
}

// line is a line read, or the piece of one the buffer holds, as it goes on:
// whole says it ends the line.
func (parts *readableParts) line(line []byte, whole bool) []byte {
	starts := parts.starts
	parts.starts = whole
	switch {
	case parts.header && starts && (string(line) == "\r\n" || string(line) == "\n"):
		parts.header = false
	case parts.header:
		return headerReadable(line)
	case starts && bytes.HasPrefix(line, parts.delimiter):
		// A boundary line; after the last one ("--" after it) comes no part.
		parts.header = !bytes.HasPrefix(line[len(parts.delimiter):], []byte("--"))
	}
	return line
}

// headerReadable is a header line with the control bytes the multipart
// reader refuses taken out: a vertical tab and a form feed made spaces, and a
// carriage return not before the line's end a space too.
func headerReadable(line []byte) []byte {
	end := len(line)
	if bytes.HasSuffix(line, []byte("\r\n")) {
		end -= 2
	} else if bytes.HasSuffix(line, []byte("\n")) {
		end--
	}
	if !bytes.ContainsFunc(line[:end], refusedInHeader) {
		return line
	}
	kept := make([]byte, 0, len(line))
	for _, current := range line[:end] {
		switch {
		case current == '\v', current == '\f', current == '\r':
			kept = append(kept, ' ')
		case !refusedInHeader(rune(current)):
			kept = append(kept, current)
		}
	}
	return append(kept, line[end:]...)
}

// refusedInHeader is a byte a header line may not hold: a control byte other
// than a tab. A byte past ASCII is part of a letter, never one of them.
func refusedInHeader(current rune) bool {
	return current < 0x20 && current != '\t' || current == 0x7f
}
