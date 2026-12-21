package messenger

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"strings"
	"unicode"
	"unicode/utf8"

	"leafen.org/leafen/internal/filetext"
)

// The words of a file, for the rules on what must not leak: an office or a
// PDF file's as the server's search reads them (internal/filetext), any
// other's as it is where it is text. However large, a text is read a
// stretch at a time and never held whole.

const (
	// leakMost is the largest file looked through, as Slack's.
	leakMost = 100 << 20
	// wholeText is the largest text read in one piece, stretch how much of a
	// larger one is looked at at once, and overlap how much of each stretch
	// is looked at with the next again, so what runs over its end is found.
	wholeText = 4 << 20
	stretch   = 1 << 20
	overlap   = 8 << 10
)

// sayingFile is a file whose words are looked over: where its bytes are and
// what its name and type say it is.
type sayingFile struct {
	key, name, mimetype string
	size                int64
}

// mayHoldWords is false for a picture, a video and a sound.
func (file sayingFile) mayHoldWords() bool {
	kind, _, _ := strings.Cut(file.mimetype, "/")
	return kind != "image" && kind != "video" && kind != "audio"
}

// saysText says whether a file's type is one of text.
func (file sayingFile) saysText() bool {
	kind, _, _ := mime.ParseMediaType(file.mimetype)
	return strings.HasPrefix(kind, "text/") || kind == "application/json" || kind == "application/xml" || strings.HasSuffix(kind, "+json") || strings.HasSuffix(kind, "+xml")
}

// seekable reads a file's bytes from anywhere in them, one read at a time.
type seekable struct{ io.ReadSeeker }

func (source seekable) ReadAt(into []byte, from int64) (int, error) {
	if _, err := source.Seek(from, io.SeekStart); err != nil {
		return 0, err
	}
	read, err := io.ReadFull(source, into)
	if errors.Is(err, io.ErrUnexpectedEOF) {
		err = io.EOF
	}
	return read, err
}

// words gives a file's words to look, until it wants no more. A file its
// reader can't read — damaged, kept with a password — and one that is no
// text say nothing.
func (file sayingFile) words(ctx context.Context, source io.ReadSeeker, look func(words string) bool) error {
	if kind := filetext.KindOf(file.mimetype, file.name); kind != "" {
		text, _, err := filetext.ExtractContext(ctx, kind, seekable{source}, file.size)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err == nil {
			look(text)
		}
		return nil
	}
	head := make([]byte, min(file.size, wholeText))
	read, err := io.ReadFull(source, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return err
	}
	head = head[:read]
	text, letters, told := filetext.ReadText(head)
	if !told && int64(read) < file.size {
		// The last character may be cut.
		for cut := 1; cut < utf8.UTFMax && !told; cut++ {
			_, letters, told = filetext.ReadText(head[:read-cut])
		}
	}
	wide := strings.HasPrefix(letters, "utf-16")
	if !wide && !file.saysText() && bytes.IndexByte(head, 0) >= 0 {
		return nil
	}
	if int64(read) >= file.size {
		if !told {
			text = strings.ToValidUTF8(string(head), "�")
		}
		look(text)
		return nil
	}
	return stretches(ctx, filetext.Read(io.MultiReader(bytes.NewReader(head), source), letters), look)
}

// stretches gives a long text to look a stretch at a time, each ending
// between two words where it can, and beginning a little before the last
// one's end.
func stretches(ctx context.Context, source io.Reader, look func(words string) bool) error {
	held, next := "", make([]byte, stretch)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		read, err := io.ReadFull(source, next)
		held += string(next[:read])
		switch {
		case errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF):
			look(strings.ToValidUTF8(held, "�"))
			return nil
		case err != nil:
			return err
		}
		cut := betweenWords(held, len(held))
		if !look(strings.ToValidUTF8(held[:cut], "�")) {
			return nil
		}
		held = held[betweenWords(held, max(0, cut-overlap)):]
	}
}

// betweenWords is the place nearest before at where a word ends, as far
// back as an overlap; with none there, where a character begins.
func betweenWords(text string, at int) int {
	from := max(0, at-overlap)
	if space := strings.LastIndexFunc(text[from:at], unicode.IsSpace); space >= 0 {
		return from + space + 1
	}
	for cut := at; cut > from && at-cut < utf8.UTFMax; cut-- {
		if cut < len(text) && utf8.RuneStart(text[cut]) {
			return cut
		}
	}
	return at
}

// changedPart is what a text says now that differs from before, in whole
// lines.
func changedPart(before, now string) string {
	from := 0
	for from < len(before) && from < len(now) && before[from] == now[from] {
		from++
	}
	end, was := len(now), len(before)
	for end > from && was > from && now[end-1] == before[was-1] {
		end, was = end-1, was-1
	}
	from = strings.LastIndexByte(now[:from], '\n') + 1
	if line := strings.IndexByte(now[end:], '\n'); line >= 0 {
		return now[from : end+line]
	}
	return now[from:]
}
