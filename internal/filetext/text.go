package filetext

import (
	"bytes"
	"io"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"
)

// A text file says nowhere how its letters are written, so its bytes tell,
// by the rule every screen of the server reads one with
// (shared-web/src/readText.ts; what is changed in one is changed in both):
// UTF-8, UTF-16 with its byte order mark or without, or what the spreadsheets
// and editors of Windows write in Korean (CP949), Japanese (Shift_JIS) and
// Chinese (GBK). A text none of them reads is left untold rather than guessed.

// ReadText is a text file's characters as its writer saved them and the name
// of how they are written — "utf-8", "utf-16le", "utf-16be", "euc-kr" (CP949),
// "shift_jis" or "gb18030" (which holds GBK), as browsers name them —, or told
// false where its bytes don't tell. A byte order mark is not among the
// characters.
func ReadText(content []byte) (text, letters string, told bool) {
	switch {
	case bytes.HasPrefix(content, []byte{0xff, 0xfe}):
		return decodeText(unicode.UTF16(unicode.LittleEndian, unicode.ExpectBOM), content), "utf-16le", true
	case bytes.HasPrefix(content, []byte{0xfe, 0xff}):
		return decodeText(unicode.UTF16(unicode.BigEndian, unicode.ExpectBOM), content), "utf-16be", true
	}
	inUTF8 := utf8.Valid(content)
	if order, name, apart := unmarkedUTF16(content); name != "" && (!inUTF8 || apart) {
		return decodeText(unicode.UTF16(order, unicode.IgnoreBOM), content), name, true
	}
	if inUTF8 {
		return string(bytes.TrimPrefix(content, []byte("\xef\xbb\xbf"))), "utf-8", true
	}
	inKorean, reads := tried(korean.EUCKR, content)
	reads = reads && mostlyHangul(inKorean)
	var seen pairs
	if reads {
		if seen = pairsOf(content, koreanPair, 0, 0); surelyKorean(inKorean, seen) {
			return inKorean, "euc-kr", true
		}
	}
	if pairsOf(content, japanesePair, 0xa1, 0xdf).likely(8) {
		if text, reads := tried(japanese.ShiftJIS, content); reads {
			return text, "shift_jis", true
		}
	}
	if pairsOf(content, chinesePair, 0, 0).likely(9) {
		if text, reads := tried(simplifiedchinese.GB18030, content); reads {
			return text, "gb18030", true
		}
	}
	// Words of Latin letters alone, an apostrophe or an accent in each, read as
	// CP949 too.
	if reads && seen.inWords < seen.all {
		return inKorean, "euc-kr", true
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
	case "shift_jis":
		written = japanese.ShiftJIS
	case "gb18030":
		written = simplifiedchinese.GB18030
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

// tried is content read as written in letters, and whether every byte of it
// read: none of them maps anything a text holds to U+FFFD, so one in what it
// reads is a byte that didn't.
func tried(letters encoding.Encoding, content []byte) (string, bool) {
	text := decodeText(letters, content)
	return text, !strings.ContainsRune(text, utf8.RuneError)
}

// unmarkedUTF16 is the order of UTF-16 with no mark and its name, "" for
// another text. Its line ends, separators and digits tell: each is an ASCII
// character beside a NUL, on the one side all through, and a text holds no NUL
// nor another control character in any other writing. apart is where most of
// its bytes, two and two, aren't both a letter's of ASCII: one that reads as
// UTF-8 too is a text of those with a NUL left in it, otherwise.
func unmarkedUTF16(content []byte) (order unicode.Endianness, name string, apart bool) {
	nul := bytes.IndexByte(content, 0)
	if nul < 0 || nul >= len(bytes.TrimRight(content, "\x00")) || len(content)%2 != 0 {
		return unicode.LittleEndian, "", false
	}
	units := len(content) / 2
	printed := func(one byte) bool { return one >= 0x20 && one < 0x7f }
	both := 0
	// How many of its characters are ASCII's in that order, what parts words
	// and lines before all else (a Hanja or a wide space turned over is a
	// letter or a digit), or -1 where one is no text's.
	plain := func(high int) int {
		ascii, marks, open := 0, 0, false
		both = 0
		for at := 0; at < len(content); at += 2 {
			unit := uint16(content[at+high])<<8 | uint16(content[at+1-high])
			if low := unit >= 0xdc00 && unit < 0xe000; low != open || unit >= 0xfffe || unit < 0x20 && (unit < 9 || unit > 13) {
				return -1
			}
			open = unit >= 0xd800 && unit < 0xdc00
			if unit < 0x7f {
				ascii++
			}
			if unit <= 0x20 || unit == ',' || unit == ';' {
				marks++
			}
			if printed(content[at]) && printed(content[at+1]) {
				both++
			}
		}
		if open {
			return -1
		}
		return marks*units + ascii
	}
	big, little := plain(0), plain(1)
	switch {
	case max(big, little) <= 0:
		return unicode.LittleEndian, "", false
	case little >= big:
		return unicode.LittleEndian, "utf-16le", both*2 < units
	}
	return unicode.BigEndian, "utf-16be", both*2 < units
}

// pairs is what a text's characters of two bytes are, read in one writing: how
// many, those usual in it, those with none beside them, and those within a
// word of Latin letters.
type pairs struct{ all, usual, alone, inWords int }

func latin(one byte) bool { return one >= 'A' && one <= 'Z' || one >= 'a' && one <= 'z' }

// pairsOf counts them; narrow to narrowTo are the bytes beyond ASCII that are
// a character each, none where both are 0.
func pairsOf(content []byte, usual func(lead, trail byte) bool, narrow, narrowTo byte) pairs {
	var found pairs
	// Where the character of two bytes before this one ended, and whether it
	// stood beside another.
	ended, beside := -1, true
	for at := 0; at+1 < len(content); at++ {
		lead := content[at]
		if lead < 0x80 || narrow > 0 && lead >= narrow && lead <= narrowTo {
			continue
		}
		trail, follows := content[at+1], ended == at
		if !follows && !beside {
			found.alone++
		}
		beside = follows
		found.all++
		if usual(lead, trail) {
			found.usual++
		}
		if at > 0 && latin(content[at-1]) && !follows && (latin(trail) || at+2 < len(content) && latin(content[at+2])) {
			found.inWords++
		}
		at++
		ended = at + 1
	}
	if !beside {
		found.alone++
	}
	return found
}

// koreanPair is a syllable of the 2,350 Korean is written with; the rest of
// CP949's stand where Shift_JIS has its letters.
func koreanPair(lead, trail byte) bool { return lead >= 0xb0 && lead <= 0xc8 && trail >= 0xa1 }

// japanesePair is kana, the kanji most used, and full-width marks and letters.
func japanesePair(lead, trail byte) bool {
	return lead >= 0x81 && lead <= 0x83 || lead >= 0x88 && lead <= 0x97 || lead == 0x98 && trail <= 0x72
}

// chinesePair is the characters most used in simplified Chinese, and its marks.
func chinesePair(lead, trail byte) bool {
	return trail >= 0xa1 && (lead >= 0xa1 && lead <= 0xa3 || lead >= 0xb0 && lead <= 0xd7)
}

// likely is whether a text is written so: so many in ten of its characters are
// ones used there, and most stand beside another, as an accent or an
// apostrophe among Latin letters doesn't.
func (found pairs) likely(inTen int) bool {
	return found.all > 1 && found.usual*10 >= found.all*inTen && found.alone*2 <= found.all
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
		if isHangul(character) {
			hangul++
		}
	}
	return hangul*2 >= wide
}

func isHangul(character rune) bool {
	return character >= 0xac00 && character <= 0xd7a3 || character >= 0x3131 && character <= 0x318e
}

// mostUsed is the syllables most Korean is made of. Chinese read as CP949 is
// Hangul and Hanja mixed, few of them these.
const mostUsed = "이다니지에기로서스는을하가를사그인시요리수보의있정일은없자만소으고용전제면한어주도아대원업관바세해여공성구부장명번호금액과상"

// surelyKorean is whether text that reads as Hangul in CP949 needs no look at
// how else it reads: most of its Hangul is what Korean is written with, and
// any Hanja stands among words of Korean.
func surelyKorean(text string, seen pairs) bool {
	if seen.inWords == seen.all {
		return false
	}
	hangul, used, hanja := 0, 0, 0
	for _, character := range text {
		switch {
		case isHangul(character):
			hangul++
			if strings.ContainsRune(mostUsed, character) {
				used++
			}
		case character >= 0x4e00 && character <= 0x9fff || character >= 0xf900 && character <= 0xfaff:
			hanja++
		}
	}
	return seen.usual*2 >= hangul && (hanja == 0 || used*3 >= hangul)
}
