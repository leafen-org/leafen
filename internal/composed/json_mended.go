package composed

import (
	"encoding/json"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// MendedJSON is JSON put together as bytes before it was read string by
// string (JSON), taken apart again where that broke it, and whether it now
// reads. JSON writes a line break as "\n", a tab as "\t" and some other
// characters as "\u" and four hex digits; a mark that followed one was put
// together with the n, the t or the last digit (n and a tilde became ñ), so
// the escape no longer read. Such a letter after a backslash, or in the
// last place of a "\u" escape, is written again as its letter and its marks:
// the JSON says what was sent, and its strings are as they are kept once
// JSON reads them. JSON that reads already comes back itself, and JSON
// broken some other way still doesn't read.
func MendedJSON(encoded []byte) ([]byte, bool) {
	if json.Valid(encoded) {
		return encoded, true
	}
	mended := make([]byte, 0, len(encoded)+8)
	inString := false
	for at := 0; at < len(encoded); {
		letter, size := utf8.DecodeRune(encoded[at:])
		switch {
		case !inString || letter != '\\':
			if letter == '"' {
				inString = !inString
			}
			mended = append(mended, encoded[at:at+size]...)
			at += size
			continue
		}
		// A backslash in a string, and the letter of its escape.
		mended = append(mended, '\\')
		at++
		if at >= len(encoded) {
			break
		}
		letter, size = utf8.DecodeRune(encoded[at:])
		if parts, put := takenApart(letter, `"\/bfnrt`); put {
			mended = append(mended, parts...)
			at += size
			continue
		}
		mended = append(mended, encoded[at:at+size]...)
		at += size
		if letter != 'u' {
			continue
		}
		for digit := 0; digit < 4 && at < len(encoded); digit++ {
			letter, size = utf8.DecodeRune(encoded[at:])
			if parts, put := takenApart(letter, "0123456789abcdefABCDEF"); put && digit == 3 {
				mended = append(mended, parts...)
			} else {
				mended = append(mended, encoded[at:at+size]...)
			}
			at += size
		}
	}
	if !json.Valid(mended) {
		return encoded, false
	}
	return mended, true
}

// takenApart is a letter that was put together with the marks after it
// (Unicode's decomposed form) when it starts with one of letters, and
// whether it was.
func takenApart(letter rune, letters string) (string, bool) {
	if letter < utf8.RuneSelf {
		return "", false
	}
	parts := norm.NFD.String(string(letter))
	first, _ := utf8.DecodeRuneInString(parts)
	if parts == string(letter) || first >= utf8.RuneSelf || !strings.ContainsRune(letters, first) {
		return "", false
	}
	return parts, true
}
