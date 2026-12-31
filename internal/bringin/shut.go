package bringin

import (
	"encoding/json"
	"encoding/json/jsontext"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// What comes in may reach outside only once someone here lets it. Which
// fields reach by themselves is not listed: which wait to be pressed is, and
// every other is taken for one that reaches. So a field a later version adds,
// or a file makes up, is shut before anyone has thought of it.

// Pressed are the fields whose addresses nothing reaches until a person
// presses them, words among them: a page made of a link is often named by it.
// An address in any other field, one no one has heard of too, is one a screen
// or the server reaches by itself.
var Pressed = map[string]bool{"text": true, "link": true, "href": true,
	"title": true, "name": true, "description": true, "caption": true, "label": true}

// addresses are the fields known to hold an address and nothing else. What
// stands there leads out whatever it looks like, unless it is this server's:
// the screens and the server put https:// before a host written alone.
var addresses = map[string]bool{"url": true, "imageUrl": true, "iconUrl": true, "metadataUrl": true, "mapUrl": true, "src": true}

// leadsOut are the ways an address that leaves this server begins.
var leadsOut = []string{"http:", "https:", "//", `\\`, `/\`, `\/`, "ws:", "wss:", "ftp:", "file:", "blob:"}

// reaches are the server's own places that reach an address they are given.
var reaches = []string{"/outside-image", "/url-metadata", "/provider-frame"}

// iconOfOurs is one of the icons every Leafen has, in its colour.
var iconOfOurs = regexp.MustCompile(`^[a-z0-9_-]+:(?:gray|lightgray|brown|yellow|orange|green|blue|purple|pink|red)$`)

// drawsOut are what a style reaches an address by. A field that is a colour
// or a picture's style may hold one.
var drawsOut = []string{"url(", "image(", "image-set(", "src("}

// Outside says whether a value is an address that leads out of this server.
func Outside(value string) bool {
	// Decoded as often as an address might be on its way to a browser.
	for range 4 {
		plain := plainAddress(value)
		if beginsOutside(plain) || drawsOutside(value) || asksOutside(plain) {
			return true
		}
		decoded := PercentDecoded(value)
		if decoded == value {
			return false
		}
		value = decoded
	}
	return false
}

// beginsOutside says whether it begins as an address that leaves this server,
// or is a page or a script of its own. Words may begin so too ("// from here",
// "file: the plan"): no host begins with a space, and what is written out after
// data: has a comma before it.
func beginsOutside(plain string) bool {
	if strings.HasPrefix(plain, "javascript:") || strings.HasPrefix(plain, "vbscript:") || strings.HasPrefix(plain, "data:") && strings.Contains(plain, ",") {
		return true
	}
	return slices.ContainsFunc(leadsOut, func(begins string) bool {
		after, found := strings.CutPrefix(plain, begins)
		first, _ := utf8.DecodeRuneInString(strings.TrimLeft(after, `/\`))
		return found && first != utf8.RuneError && !unicode.IsSpace(first)
	})
}

// ours says whether what stands in a field for addresses is this server's own,
// or a name rather than an address.
func ours(value string) bool {
	plain := plainAddress(value)
	return plain == "" || strings.HasPrefix(plain, "/") || strings.HasPrefix(plain, "#") || strings.HasPrefix(plain, "leafen-archive://") || iconOfOurs.MatchString(plain)
}

// asksOutside says whether an address of this server's own gives it one
// outside to reach: the server fetches pictures and previews so.
func asksOutside(plain string) bool {
	if !strings.HasPrefix(plain, "/") && !strings.HasPrefix(plain, ".") && !strings.HasPrefix(plain, "?") {
		return false
	}
	if slices.ContainsFunc(reaches, func(place string) bool { return strings.Contains(plain, place) }) {
		return true
	}
	return slices.ContainsFunc(strings.FieldsFunc(plain, func(letter rune) bool { return strings.ContainsRune("?&#;=", letter) }), beginsOutside)
}

// plainAddress is an address as a browser takes it to begin: its letters
// small, and those it drops or no one sees gone.
func plainAddress(value string) string {
	return strings.ToLower(strings.TrimLeftFunc(strings.Map(func(letter rune) rune {
		if Unseen(letter) {
			return -1
		}
		return letter
	}, value), unicode.IsSpace))
}

// Unseen says whether a letter shows nothing, spaces aside.
func Unseen(letter rune) bool {
	switch letter {
	case 0x034f, 0x115f, 0x1160, 0x17b4, 0x17b5, 0x3164, 0xffa0, 0x2800, unicode.ReplacementChar:
		return true
	}
	return unicode.In(letter, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp, unicode.Variation_Selector)
}

// PercentDecoded decodes what is written as %68, leaving a % that begins none.
func PercentDecoded(value string) string {
	if !strings.Contains(value, "%") {
		return value
	}
	if decoded, err := url.PathUnescape(value); err == nil {
		return decoded
	}
	var decoded strings.Builder
	for at := 0; at < len(value); at++ {
		if value[at] == '%' && at+2 < len(value) {
			if letter, err := strconv.ParseUint(value[at+1:at+3], 16, 8); err == nil {
				decoded.WriteByte(byte(letter))
				at += 2
				continue
			}
		}
		decoded.WriteByte(value[at])
	}
	return decoded.String()
}

// drawsOutside says whether a style reaches an address outside: the first
// thing by a name that draws, or anything after it that begins as one, as one
// name draws the best of several.
func drawsOutside(value string) bool {
	plain := plainAddress(styleAsRead(value))
	for _, by := range drawsOut {
		_, after, found := strings.Cut(plain, by)
		if !found {
			continue
		}
		if beginsOutside(strings.TrimLeft(after, "\"' (")) || slices.ContainsFunc(strings.FieldsFunc(after, func(letter rune) bool {
			return strings.ContainsRune("\"'(),", letter) || unicode.IsSpace(letter)
		}), beginsOutside) {
			return true
		}
	}
	return false
}

// styleAsRead is a style with what it writes by a \ as a browser reads it: up
// to six digits of a letter's number and one space after them, or the letter
// itself. So \75rl( is url( and "\68ttps:" is "https:".
func styleAsRead(style string) string {
	if !strings.Contains(style, `\`) {
		return style
	}
	letters := []rune(strings.ReplaceAll(style, "\r\n", "\n"))
	var read strings.Builder
	for at := 0; at < len(letters); at++ {
		if letters[at] != '\\' || at+1 == len(letters) {
			read.WriteRune(letters[at])
			continue
		}
		at++
		end := at
		for end < len(letters) && end < at+6 && letters[end] < utf8.RuneSelf && strings.ContainsRune("0123456789abcdefABCDEF", letters[end]) {
			end++
		}
		if end == at {
			if !strings.ContainsRune("\n\r\f", letters[at]) {
				read.WriteRune(letters[at])
			}
			continue
		}
		number, _ := strconv.ParseUint(string(letters[at:end]), 16, 32)
		read.WriteRune(rune(number))
		if end < len(letters) && strings.ContainsRune(" \t\n\r\f", letters[end]) {
			end++
		}
		at = end - 1
	}
	return read.String()
}

// Shut walks a value and hands take each address in a field that isn't
// pressed, with where it stands; what take gives takes its place.
//
// value is as JSON decodes to any. The path is the names of the fields that
// lead there, and the place in a list as a number; a value in a list is in
// the field the list is. A text that is JSON of its own is walked too. The
// value itself isn't changed: what has a new part is a new one. Fields are
// met in the order of their names, so that the same value is met the same way
// each time.
func Shut(value any, pressed func(path []string) bool, take func(path []string, address string) any) any {
	shut, _ := (&shutting{pressed: pressed, take: take}).walk(value, "", nil)
	return shut
}

type shutting struct {
	pressed func(path []string) bool
	take    func(path []string, address string) any
}

// walk answers the value after, and whether any of it was taken. field is the
// name of the field it is in, itself or in its lists.
func (doing *shutting) walk(value any, field string, path []string) (any, bool) {
	switch held := value.(type) {
	case map[string]any:
		after, changed := held, false
		for _, name := range slices.Sorted(maps.Keys(held)) {
			if one, taken := doing.walk(held[name], name, append(path, name)); taken {
				if !changed {
					after, changed = maps.Clone(held), true
				}
				after[name] = one
			}
		}
		return after, changed
	case []any:
		after, changed := held, false
		for index := range held {
			if one, taken := doing.walk(held[index], field, append(path, strconv.Itoa(index))); taken {
				if !changed {
					after, changed = slices.Clone(held), true
				}
				after[index] = one
			}
		}
		return after, changed
	case string:
		return doing.text(held, field, path)
	case nil, bool, float64, json.Number, int, int64:
		return value, false
	}
	// Written by hand in Go, or JSON not decoded yet: walked as JSON decodes it.
	written, err := json.Marshal(value)
	if err != nil {
		return nil, true
	}
	if inside, is := decodedJSON(string(written), true); is {
		_, raw := value.(json.RawMessage)
		if after, taken := doing.walk(inside, field, path); taken || raw && !readsOneWay(string(written)) {
			if written, err = json.Marshal(after); err != nil {
				return nil, true
			}
			if raw {
				return json.RawMessage(written), true
			}
			return after, true
		}
	}
	return value, false
}

func (doing *shutting) text(held, field string, path []string) (any, bool) {
	at := slices.Clone(path)
	if Pressed[field] || doing.pressed != nil && doing.pressed(at) {
		return held, false
	}
	if Outside(held) || addresses[field] && !ours(held) {
		return doing.take(at, held), true
	}
	if inside, is := decodedJSON(held, false); is {
		if after, taken := doing.walk(inside, field, path); taken || !readsOneWay(held) {
			if written, err := json.Marshal(after); err == nil {
				return string(written), true
			}
			return "", true
		}
	}
	return held, false
}

// readsOneWay says whether whatever reads a text that is JSON next reads what
// was walked here (read.go). One that doesn't is kept as it was read here.
func readsOneWay(text string) bool {
	return jsontext.Value(text).IsValid(readOnce)
}

// decodedJSON reads a text that is an object or a list in JSON, or with alone
// any value, its numbers as they are written.
func decodedJSON(text string, alone bool) (any, bool) {
	trimmed := strings.TrimSpace(text)
	if !alone && !strings.HasPrefix(trimmed, "{") && !strings.HasPrefix(trimmed, "[") {
		return nil, false
	}
	decoder := json.NewDecoder(strings.NewReader(trimmed))
	decoder.UseNumber()
	var inside any
	if decoder.Decode(&inside) != nil || decoder.More() {
		return nil, false
	}
	return inside, true
}
