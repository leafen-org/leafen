package filetext

import (
	"bytes"
	"io"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/unicode"
)

// A text file says nowhere how its letters are written, so its bytes tell,
// by the rule every screen of the server reads one with
// (shared-web/src/readText.ts): UTF-8, UTF-16 with its byte order mark, or
// CP949, which older Korean programs write. A text none of them reads is
// left untold rather than guessed.

// ReadText is a text file's characters as its writer saved them and the name
// of how they are written — "utf-8", "utf-16le", "utf-16be" or "euc-kr" (CP949,
// as browsers name it) —, or told false where its bytes don't tell. A byte
// order mark is not among the characters.
func ReadText(content []byte) (text, letters string, told bool) {
	switch {
	case bytes.HasPrefix(content, []byte{0xff, 0xfe}):
		return decodeText(unicode.UTF16(unicode.LittleEndian, unicode.ExpectBOM), content), "utf-16le", true
	case bytes.HasPrefix(content, []byte{0xfe, 0xff}):
		return decodeText(unicode.UTF16(unicode.BigEndian, unicode.ExpectBOM), content), "utf-16be", true
	case utf8.Valid(content):
		return string(bytes.TrimPrefix(content, []byte("\xef\xbb\xbf"))), "utf-8", true
	}
	// CP949 maps nothing to U+FFFD, so one in what it reads is a byte that
	// doesn't read.
	if korean := decodeText(korean.EUCKR, content); !strings.ContainsRune(korean, utf8.RuneError) && mostlyHangul(korean) {
		return korean, "euc-kr", true
	}
	return "", "", false
}

// Read is a text file's characters as source gives them, written in letters
// (ReadText's names), for one too large to hold whole: "" and "utf-8" are
// read as they are.
func Read(source io.Reader, letters string) io.Reader {
	var written encoding.Encoding
	switch letters {
	case "utf-16le":
		written = unicode.UTF16(unicode.LittleEndian, unicode.UseBOM)
	case "utf-16be":
		written = unicode.UTF16(unicode.BigEndian, unicode.UseBOM)
	case "euc-kr":
		written = korean.EUCKR
	default:
		return source
	}
	return written.NewDecoder().Reader(source)
}

// decodeText is content read as written in letters, a byte that doesn't read
// as U+FFFD.
func decodeText(letters encoding.Encoding, content []byte) string {
	read, _ := letters.NewDecoder().Bytes(content)
	return string(read)
}

// mostlyHangul is whether text read as CP949 is Korean: most of what isn't
// ASCII is Hangul. Accented Latin letters side by side can read as CP949
// too, as Hanja, and aren't.
func mostlyHangul(text string) bool {
	wide, hangul := 0, 0
	for _, character := range text {
		if character < utf8.RuneSelf {
			continue
		}
		wide++
		if character >= 0xac00 && character <= 0xd7a3 || character >= 0x3131 && character <= 0x318e {
			hangul++
		}
	}
	return hangul*2 >= wide
}
