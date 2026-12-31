//go:build !leafen_noapps

package app

import (
	"bufio"
	"bytes"
	_ "embed"
	"io"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/text/encoding/htmlindex"
)

// An uploaded HTML file is drawn with a script of Leafen's own before its
// first word (app_platform_html_page.js). Its frame has no origin, so a
// browser gives it no storage, and one that keeps a score or a setting in
// localStorage, as such files do, stopped where it asked for it, saying
// nothing. The script gives it storages of its own, drawn with what was kept
// for this person, block and file, and tells Leafen's page of each change
// (web/src/lib/htmlFrameKept.ts); the frame stays as closed as it was.

//go:embed app_platform_html_page.js
var htmlFrameScript string

var htmlFrameOpening = func() string {
	lines := []string{}
	for line := range strings.Lines(htmlFrameScript) {
		if !strings.HasPrefix(strings.TrimSpace(line), "//") {
			lines = append(lines, line)
		}
	}
	return "<script>(" + strings.TrimSpace(strings.Join(lines, "")) + ")(" + strconv.Itoa(appHTMLFrameKeptCharacters) + ")</script>"
}()

// How much of a file is looked through for its doctype, past the comments
// before it, and for the encoding it says it is in, which browsers look for
// in its first kilobyte.
const (
	htmlFrameHeadWindow    = 64 << 10
	htmlFrameCharsetWindow = 1024
)

var (
	htmlFrameDoctype = regexp.MustCompile(`(?is)^(?:\s|<!--.*?-->|<\?[^>]*>)*<!doctype[^>]*>`)
	htmlFrameCharset = regexp.MustCompile(`(?i)<meta[^>]*charset\s*=\s*["']?\s*([^\s"'/>;]+)`)
)

// htmlFramePage is the file as its frame is given it, and its content type.
// The script goes after the doctype, before which the page would be drawn as
// an old one. A file that doesn't say its encoding reads as UTF-8, not as the
// browser's default for its language (a Korean page came out garbled,
// 2026-11-04); one that says it is said to be so, as the script stands where
// the browser would have looked.
func htmlFramePage(file io.Reader) (io.Reader, string) {
	body := bufio.NewReaderSize(file, htmlFrameHeadWindow)
	head, _ := body.Peek(htmlFrameHeadWindow)
	text, start, wide := htmlFrameHead(head)
	at, opening := start, []byte(htmlFrameOpening)
	if doctype := htmlFrameDoctype.Find(text); doctype != nil {
		at += len(doctype) * len(wide)
	}
	if len(wide) == 2 {
		units := make([]byte, 2*len(opening))
		for i, letter := range opening {
			units[2*i+wide[0]] = letter
		}
		opening = units
	}
	before := bytes.Clone(head[:at])
	_, _ = body.Discard(at)
	return io.MultiReader(bytes.NewReader(append(before, opening...)), body), sandboxedHTMLContentType + "; charset=" + htmlFrameEncoding(text)
}

// htmlFrameHead reads a file's beginning past its byte order mark: its text,
// where that starts, and where in each of its units an ASCII letter's byte
// is — one byte in most files, two in UTF-16's.
func htmlFrameHead(head []byte) (text []byte, start int, wide []int) {
	switch {
	case bytes.HasPrefix(head, []byte{0xef, 0xbb, 0xbf}):
		return head[3:], 3, []int{0}
	case bytes.HasPrefix(head, []byte{0xff, 0xfe}):
		wide = []int{0, 1}
	case bytes.HasPrefix(head, []byte{0xfe, 0xff}):
		wide = []int{1, 0}
	default:
		return head, 0, []int{0}
	}
	text = make([]byte, 0, len(head)/2)
	for units := head[2:]; len(units) >= 2; units = units[2:] {
		letter := byte('x')
		if units[wide[1]] == 0 {
			letter = units[wide[0]]
		}
		text = append(text, letter)
	}
	return text, 2, wide
}

// htmlFrameEncoding is the encoding a file says it is in, by the name
// browsers know it by, UTF-8 where it says none they know. One that says
// UTF-16 where that can be read isn't in it, and is read as UTF-8.
func htmlFrameEncoding(text []byte) string {
	said := htmlFrameCharset.FindSubmatch(text[:min(len(text), htmlFrameCharsetWindow)])
	if said == nil {
		return "utf-8"
	}
	encoding, err := htmlindex.Get(string(said[1]))
	if err != nil {
		return "utf-8"
	}
	name, err := htmlindex.Name(encoding)
	if err != nil || strings.HasPrefix(name, "utf-16") {
		return "utf-8"
	}
	return name
}
