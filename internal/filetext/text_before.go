package filetext

import (
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/korean"
)

// Until UTF-16 without its mark, Shift_JIS and GBK were told (text.go), a text
// file was read as UTF-8, as UTF-16 with its mark or as CP949, and one that
// read as none of them was kept with U+FFFD where it didn't. A service that
// keeps the words of files (the drive, for its search) has those of the files
// that came before as they were read then.

// MisreadBefore is whether words kept of a text file then may read otherwise
// now, told by the words alone, so that the file itself is opened only where
// they do: they hold U+FFFD, which is where a text in none of the three was
// left; or a NUL, as UTF-16 with no mark read as UTF-8 has; or they are the
// Hangul a text in Shift_JIS or GBK reads as in CP949, which its bytes, written
// again from it, tell.
func MisreadBefore(kept string) bool {
	if strings.ContainsRune(kept, utf8.RuneError) || strings.IndexByte(kept, 0) >= 0 {
		return true
	}
	if !strings.ContainsFunc(kept, isHangul) || !mostlyHangul(kept) {
		return false
	}
	// Words CP949 can't write weren't read from it.
	content, err := korean.EUCKR.NewEncoder().Bytes([]byte(kept))
	if err != nil {
		return false
	}
	text, _, told := ReadText(content)
	return !told || text != kept
}
