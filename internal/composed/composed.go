// Package composed is the one rule for the form text is kept in, whichever
// service keeps it and whichever way it comes: letters spelled in parts are
// put together, and every character that is whole already stays the one it
// came as.
//
// macOS spells a file's name in parts — a Hangul syllable as its jamo, an
// accented letter as the letter and its mark — and such text reads the same
// as the text typed, yet is other characters to anything that compares them.
// Unicode's composed form (NFC) puts the parts together. It also puts another
// character in place of some thousand that aren't in parts at all: 李 as
// Korean documents spell it when it reads "이" (U+F9E1) becomes the 李 that
// reads "리" (U+674E), an en quad (U+2000) an en space, the ohm sign Ω, a
// Devanagari letter written as one its two parts. Nothing is put together by
// that; the text only stops being what its writer sent, and a name read back
// isn't the name given. So those are kept as they come (Text), and texts that
// differ only by them are told alike where they are compared (Compared).
package composed

import (
	"unicode/utf8"

	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// Text is value as it is kept.
func Text(value string) string {
	if norm.NFC.IsNormalString(value) {
		return value
	}
	kept, _, err := transform.String(keeping{}, value)
	if err != nil {
		return value
	}
	return kept
}

// keptBytes is text as it is kept, itself when it is so already. Text in
// JSON is kept by its strings (JSON).
func keptBytes(text []byte) []byte {
	if norm.NFC.IsNormal(text) {
		return text
	}
	kept, _, err := transform.Bytes(keeping{}, text)
	if err != nil {
		return text
	}
	return kept
}

// Compared is value as it is compared with another: the same for two texts
// that are one text to Unicode, however each spells it. It is for comparing
// alone; what is kept or shown is the text itself.
func Compared(value string) string {
	return norm.NFC.String(value)
}

// ComparedBytes is Compared of text in bytes.
func ComparedBytes(text []byte) []byte {
	return norm.NFC.Bytes(text)
}

// keeping composes the text between the characters that are whole already
// but that Unicode's composed form would replace, and leaves those as they
// are. A mark that follows one stays a mark.
type keeping struct{ transform.NopResetter }

func (keeping) Transform(dst, src []byte, atEOF bool) (nDst, nSrc int, err error) {
	for nSrc < len(src) {
		parts, whole := nextWhole(src[nSrc:])
		if parts > 0 {
			wrote, read, err := norm.NFC.Transform(dst[nDst:], src[nSrc:nSrc+parts], whole > 0 || atEOF)
			nDst, nSrc = nDst+wrote, nSrc+read
			if err != nil {
				return nDst, nSrc, err
			}
		}
		if len(dst)-nDst < whole {
			return nDst, nSrc, transform.ErrShortDst
		}
		copy(dst[nDst:], src[nSrc:nSrc+whole])
		nDst, nSrc = nDst+whole, nSrc+whole
	}
	return nDst, nSrc, nil
}

// nextWhole finds the first character of text that the composed form
// replaces even with nothing beside it: where it starts and how many bytes
// it is, or the text's end and 0 for none.
func nextWhole(text []byte) (at, size int) {
	for at < len(text) {
		if text[at] < utf8.RuneSelf {
			at++
			continue
		}
		properties := norm.NFC.Properties(text[at:])
		size := max(properties.Size(), 1)
		if properties.Decomposition() != nil && !norm.NFC.IsNormal(text[at:at+size]) {
			return at, size
		}
		at += size
	}
	return len(text), 0
}
