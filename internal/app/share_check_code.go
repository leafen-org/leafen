//go:build !leafen_noapps

package app

import (
	stdhtml "html"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"leafen.org/leafen/internal/bringin"
)

// What a browser runs is taken out whole, as text, to be read; what of it
// reaches outside, or could by what it calls, keeps it off. Its marks are read as
// a browser reads them, and its scripts and styles by what is written there, with
// the letters they spell out put back. Code that makes an address of pieces is
// for whoever reads it to find.

var (
	// An address with a scheme, however many slashes follow it and whichever way they lean; and one without, where a value begins.
	shareReachPattern = regexp.MustCompile("(?i)\\b(?:https?|wss?|ftp):[/\\\\]*[a-z0-9\\[][^\\s\"'`<>)]*" + "|[\"'`(=,]\\s*([/\\\\]{2,}(?:[a-z0-9]|\\[[0-9a-f:.]+\\])[^\\s\"'`<>)]*)")
	// A drawing's and a page's own names for what they are written in.
	shareNamespaces  = regexp.MustCompile(`(?i)https?://www\.w3\.org/[^\s"'<>)]*`)
	shareCallPattern = regexp.MustCompile(strings.Join([]string{
		`\b(?:fetch|importScripts|import)\s*\(`, `[=(,:?]\s*fetch\b`, `\.\s*(?:fetch|importScripts)\b`,
		"\\[\\s*[\"'`](?:fetch|importScripts|location|open)[\"'`]\\s*\\]",
		`\b(?:XMLHttpRequest|WebSocket|EventSource|WebTransport|RTCPeerConnection|sendBeacon|serviceWorker)\b`,
		`\blocation\s*(?:=|\.\s*(?:href|assign|replace))`, `\bwindow\s*\.\s*open\b`,
	}, "|"))
	// A letter spelled out in a script or a style.
	scriptLetters = regexp.MustCompile(`\\(?:x([0-9a-fA-F]{2})|u([0-9a-fA-F]{4})|u\{([0-9a-fA-F]{1,6})\}|([/"'` + "`" + `]))`)
	styleLetters  = regexp.MustCompile(`\\([0-9a-fA-F]{1,6})[ \t\r\n\f]?`)
	styleReaches  = regexp.MustCompile(`(?i)(?:\burl\(|@import)\s*["']?\s*([^"')\s;]+)`)
	entityMade    = regexp.MustCompile(`(?i)<!ENTITY\b`)
)

// codeInsideMost is how deep a page's marks written in its scripts are read.
const codeInsideMost = 3

func (looks *shareLook) code(name, code string) error {
	path, err := looks.takeOut(name, ".txt", []byte(code))
	if err != nil {
		return err
	}
	looks.list(shareListed{What: shareListedCode, Where: name, Path: path, Count: len([]rune(code))})
	looks.reads(name, code)
	looks.letters(name, code)
	code = oneByteLetters([]byte(code))
	if entityMade.MatchString(code) {
		looks.found(shareFoundOutside, name, "it makes words of its own, which stand for others all through it")
	}
	reading := codeReading{looks: looks, name: name, told: map[string]bool{}}
	if strings.HasSuffix(strings.ToLower(name), ".css") {
		reading.written(code)
	} else {
		reading.marks(code, 0)
		looks.words(name, reading.shown.String())
		// A script may take an address from the page's words and notes. With none, nothing does.
		if reading.runs {
			for _, words := range reading.quiet {
				reading.written(words)
			}
		}
	}
	return nil
}

type codeReading struct {
	looks *shareLook
	name  string
	told  map[string]bool
	// shown are the words a page shows, quiet those and its notes as they are
	// written, and runs whether it has a script.
	shown strings.Builder
	quiet []string
	runs  bool
}

// outside tells what reaches out, once however many ways it was read.
func (reading *codeReading) outside(what string) {
	if !reading.told[what] {
		reading.told[what] = true
		reading.looks.found(shareFoundOutside, reading.name, what)
	}
}

// marks reads a page's marks: what each asks for, what is written in its scripts
// and styles, and what is only pressed.
func (reading *codeReading) marks(code string, deep int) {
	pressed, shown := "", strings.Builder{}
	press := func() {
		if pressed != "" && deep == 0 {
			reading.looks.link(reading.name, pressed, strings.TrimSpace(shown.String()))
		}
		pressed = ""
		shown.Reset()
	}
	unread := ""
	for tokens := html.NewTokenizer(strings.NewReader(code)); ; {
		kind := tokens.Next()
		if kind == html.ErrorToken {
			break
		}
		raw := string(tokens.Raw())
		switch token := tokens.Token(); kind {
		case html.TextToken:
			if unread != "" {
				// What this reads as words another reader may take for marks.
				if reading.written(raw); deep < codeInsideMost && strings.Contains(raw, "<") {
					reading.marks(raw, deep+1)
				}
			} else {
				shown.WriteString(token.Data)
				if reading.quiet = append(reading.quiet, raw); deep == 0 && strings.TrimSpace(token.Data) != "" {
					reading.shown.WriteString(strings.TrimSpace(token.Data) + "\n")
				}
			}
		case html.CommentToken, html.DoctypeToken:
			reading.quiet = append(reading.quiet, raw)
		case html.EndTagToken:
			if unread = ""; token.Data == "a" {
				press()
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			if unread = ""; kind == html.StartTagToken && slices.Contains([]string{"script", "style", "title", "textarea", "xmp", "iframe", "noembed", "noframes", "noscript", "plaintext"}, token.Data) {
				unread = token.Data
			}
			reading.runs = reading.runs || token.Data == "script"
			if token.Data == "a" || token.Data == "area" {
				press()
			}
			for _, mark := range token.Attr {
				key := strings.ToLower(mark.Key)
				if key == "xmlns" || strings.HasPrefix(key, "xmlns:") {
					continue
				}
				if (token.Data == "a" || token.Data == "area") && (key == "href" || key == "xlink:href") {
					pressed = strings.TrimSpace(mark.Val)
					continue
				}
				reading.runs = reading.runs || strings.HasPrefix(key, "on") || strings.Contains(strings.ToLower(mark.Val), "script:")
				if bringin.Outside(shareNamespaces.ReplaceAllString(mark.Val, "")) {
					reading.outside(mark.Val)
				}
				if token.Data == "meta" && key == "http-equiv" && strings.EqualFold(strings.TrimSpace(mark.Val), "refresh") || key == "action" || key == "formaction" {
					reading.outside("<" + token.Data + " " + key)
				}
				reading.written(mark.Val)
			}
			if token.Data == "base" || token.Data == "form" {
				reading.outside("<" + token.Data)
			}
			if token.Data == "area" {
				press()
			}
		}
	}
	press()
}

// written reads what a script, a style or a value has written in it.
func (reading *codeReading) written(text string) {
	seen := map[string]bool{}
	for _, read := range []string{text, stdhtml.UnescapeString(text), spelledOut(scriptLetters, text), spelledOut(styleLetters, text)} {
		read = shareNamespaces.ReplaceAllString(read, "")
		if seen[read] {
			continue
		}
		seen[read] = true
		for _, reaches := range shareReachPattern.FindAllStringSubmatch(read, -1) {
			address := reaches[1]
			if address == "" {
				address = reaches[0]
			}
			if bringin.Outside(address) {
				reading.outside(address)
			}
		}
		for _, reaches := range styleReaches.FindAllStringSubmatch(read, -1) {
			if bringin.Outside(reaches[1]) {
				reading.outside(reaches[1])
			}
		}
		for _, calls := range shareCallPattern.FindAllString(read, -1) {
			reading.outside(calls)
		}
	}
}

// spelledOut puts back the letters a text spells out by their numbers.
func spelledOut(letters *regexp.Regexp, text string) string {
	if !strings.Contains(text, `\`) {
		return text
	}
	return letters.ReplaceAllStringFunc(text, func(spelled string) string {
		groups := letters.FindStringSubmatch(spelled)
		for _, number := range groups[1:min(len(groups), 4)] {
			if letter, err := strconv.ParseInt(number, 16, 32); err == nil {
				return string(rune(letter))
			}
		}
		return groups[len(groups)-1]
	})
}
