package servedfiles

import (
	"io"
	"mime"
	"strings"
	"unicode/utf8"
)

// A text goes out of an address that opens by itself saying how its letters
// are written. A browser told nothing reads them by the older writing of its
// person's language — a Korean one as CP949 —, which is right for a file
// written so and turns a UTF-8 one's words into others. So a text whose sender
// named no charset says utf-8 where its start reads as UTF-8 — most of its
// letters, so a few broken bytes (a file saved cut short, logs joined) show
// as "�" alone, as the screens show such a text —, and nothing where it
// doesn't, left for the browser to tell: CP949, Windows-1252 and the like,
// UTF-16 with its mark, and a start in plain ASCII, which tells nothing of
// the letters after it.

// textStart is how much of a text is read to tell that, however long it is.
const textStart = 64 << 10

// IsText is whether a file going out as this type says how its letters are
// written: a text on the allow list, so none that a browser runs.
func IsText(served string) bool {
	return strings.HasPrefix(served, "text/") && served != htmlType && servedTypes[served]
}

// WithCharset is served — the type Decide gave, or the one its text is shown
// as — with its charset where IsText: the one its sender named, or else what
// its start says, read from content. Another type comes back as it is, with
// nothing read.
func (serving Serving) WithCharset(served string, content io.Reader) (string, error) {
	if !IsText(served) {
		return served, nil
	}
	charset := serving.Charset
	if charset == "" {
		start, err := io.ReadAll(io.LimitReader(content, textStart))
		if err != nil {
			return "", err
		}
		if !startsInUTF8(start) {
			return served, nil
		}
		charset = "utf-8"
	}
	return mime.FormatMediaType(served, map[string]string{"charset": charset}), nil
}

// startsInUTF8 is whether the start of a text holds letters beyond ASCII, most
// of them in UTF-8: fewer bytes that don't read than letters that do. Another
// writing's letters read as UTF-8 seldom — a CP949 or Windows-1252 text breaks
// at most of its own. One read to its limit may end within a letter.
func startsInUTF8(start []byte) bool {
	if len(start) == textStart {
		start = start[:wholeLetters(start)]
	}
	read, broken := 0, 0
	for len(start) > 0 {
		letter, size := utf8.DecodeRune(start)
		start = start[size:]
		switch {
		case letter == utf8.RuneError && size == 1:
			broken++
		case letter >= utf8.RuneSelf:
			read++
		}
	}
	return broken < read
}

// wholeLetters is how long start is without a UTF-8 letter cut at its end.
func wholeLetters(start []byte) int {
	for at := len(start) - 1; at >= 0 && at > len(start)-utf8.UTFMax; at-- {
		if utf8.RuneStart(start[at]) {
			if !utf8.FullRune(start[at:]) {
				return at
			}
			break
		}
	}
	return len(start)
}
