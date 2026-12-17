// Package devicecode is what a one-time device code looks like: how a typed
// one is read, how it is shown and the page it opens on its server. The
// server makes and checks the codes (internal/app); the apps read them by
// the same rule, so the two can't differ on what a code looks like — the
// app's own pattern once stayed at eight letters and digits when codes
// became twelve digits, and it opened no code's page. It depends on nothing
// of the server, so an app that runs none (a phone's) reads codes too.
package devicecode

import (
	"net/url"
	"strings"
)

const (
	// Digits only, so that a phone opens its number pad for them: a page
	// can't choose the language of a letters keyboard, and an iPhone whose
	// keyboard was Korean typed letters as Hangul.
	// Twelve digits are more than the eight of thirty letters and digits
	// before (10^12 > 30^8); a typed O, I or L still reads as 0 or 1.
	Length   = 12
	Alphabet = "0123456789"
	// PagePath is where a server shows the page of one of its codes.
	PagePath = "/device/"
)

// ReadTyped reads a code of the device code's letters as typed: any case,
// with spaces, dashes or dots (a server's code stands before a code after a
// middle dot), with a Korean keyboard on (TypedKeys), the letters that look
// like digits as those digits.
func ReadTyped(typed string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case ' ', '-', '\t', '·', '•', '・', '.':
			return -1
		case 'O', 'o':
			return '0'
		case 'I', 'i', 'L', 'l':
			return '1'
		}
		if r >= 'a' && r <= 'z' {
			return r - 'a' + 'A'
		}
		return r
	}, strings.TrimSpace(TypedKeys(typed)))
}

// Normalize reads a device code as typed (ReadTyped): false where it is no
// code's shape.
func Normalize(typed string) (string, bool) {
	code := ReadTyped(typed)
	if len(code) != Length {
		return "", false
	}
	for _, r := range code {
		if !strings.ContainsRune(Alphabet, r) {
			return "", false
		}
	}
	return code, true
}

// Shown is a code as a person reads it, in fours.
func Shown(code string) string {
	return InFours(code)
}

// InFours puts a hyphen between each four characters of a code.
func InFours(code string) string {
	var shown strings.Builder
	for start := 0; start < len(code); start += 4 {
		if start > 0 {
			shown.WriteByte('-')
		}
		shown.WriteString(code[start:min(start+4, len(code))])
	}
	return shown.String()
}

// Page is the page, on a server, of a device code it gave: the page an app's
// window opens in the device's browser, which signs that browser in as a
// device of the code's account, going on at next there. The code is read as
// the server reads one (Normalize) and written as the server shows it.
// Anything else is no code's page (false).
//
// next is the page the window shows, a path on the same server, carried as
// a sign-in carried to another address of the server is: a browser already
// logged in to the code's account goes straight there and the code ends
// unused. A next that isn't such a path is left out, and the browser opens
// at the start page.
func Page(code, next string) (string, bool) {
	normalized, ok := Normalize(code)
	if !ok {
		return "", false
	}
	page := PagePath + Shown(normalized)
	if strings.HasPrefix(next, "/") && !strings.HasPrefix(next, "//") && !strings.HasPrefix(next, `/\`) {
		page += "?next=" + url.QueryEscape(next)
	}
	return page, true
}
