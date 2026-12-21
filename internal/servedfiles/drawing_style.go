package servedfiles

import "strings"

// drawingStyle takes out of styles what reaches outside the file: an
// @import, a url() not naming a part of it or a picture held in it, and a
// function that may take an address as a plain string — image-set(),
// image(), src() —, which goes by another name CSS doesn't know, so its
// value is none. Each is found as CSS reads its name: its letters in either
// case, any of them written as an escape (u\72l( is url(, @\69mport is
// @import), once from where the last ended, so a style is read through once
// whatever it holds. What is taken out leaves nothing, "none" or a space,
// which joins with nothing beside it into another.
func drawingStyle(text string) string {
	at, kind, named := nextStyleReach(text, 0)
	if at < 0 {
		return text
	}
	var out strings.Builder
	out.Grow(len(text))
	index := 0
	for ; at >= 0; at, kind, named = nextStyleReach(text, index) {
		out.WriteString(text[index:at])
		switch kind {
		case styleImport:
			end := strings.IndexByte(text[named:], ';')
			if end < 0 {
				return out.String()
			}
			index = named + end + 1
			if out.Len() > 0 && index < len(text) && cssJoins(out.String()[out.Len()-1], text[index]) {
				// What stood on either side would join into a name: @im@import a;port.
				out.WriteByte(' ')
			}
		case styleAddress:
			end := strings.IndexByte(text[named:], ')')
			if end < 0 {
				return out.String()
			}
			if heldAddress(text[named : named+end]) {
				out.WriteString(text[at : named+end+1])
			} else {
				out.WriteString("none")
			}
			index = named + end + 1
		case styleNamesAddress:
			// Its arguments stay, read on for a url() among them.
			out.WriteString("none")
			index = named - 1
		}
	}
	out.WriteString(text[index:])
	return out.String()
}

// styleReach is a way a style may name something outside the file.
type styleReach int

const (
	styleImport       styleReach = iota // @import
	styleAddress                        // url(
	styleNamesAddress                   // a function that takes an address as a string
)

// styleStringAddresses are the functions that may take an address as a
// plain string, by their names as nextStyleReach finds them.
var styleStringAddresses = []string{"image-set(", "-webkit-image-set(", "image(", "src("}

// styleReachFirsts are the bytes a way to reach outside may begin with: the
// first letters of the names, in either case, an escape's backslash and an
// at-rule's "@".
var styleReachFirsts = func() (firsts [256]bool) {
	for _, c := range []byte("@\\uUiIsS-") {
		firsts[c] = true
	}
	return firsts
}()

// nextStyleReach is where the next way a style may reach outside the file
// begins from a place on, which way it is, and where its name ends — the
// function's arguments begin, or the import's address; -1 for none.
func nextStyleReach(text string, from int) (int, styleReach, int) {
	for at := from; at < len(text); at++ {
		if !styleReachFirsts[text[at]] {
			continue
		}
		if text[at] == '@' {
			// An at-rule's "@" is never an escape; its name may hold some.
			if end, ok := cssNameAt(text, at+1, "import"); ok {
				return at, styleImport, end
			}
			continue
		}
		if at > 0 && cssNameByte(text[at-1]) {
			// Within a longer name: xurl( is a function of its own.
			continue
		}
		if end, ok := cssNameAt(text, at, "url("); ok {
			return at, styleAddress, end
		}
		for _, name := range styleStringAddresses {
			if end, ok := cssNameAt(text, at, name); ok {
				return at, styleNamesAddress, end
			}
		}
	}
	return -1, 0, 0
}

// cssNameAt says where a name of lowercase ASCII ends if the style spells it
// from a place on as CSS reads names: each of its letters, digits and dashes
// in either case or as an escape — a backslash and up to six hex digits of
// its code point, with one white space after them, or a backslash and the
// character itself —, any other sign (the function's parenthesis) as it is.
func cssNameAt(text string, at int, name string) (int, bool) {
	for index := 0; index < len(name); index++ {
		if at >= len(text) {
			return 0, false
		}
		c, next := text[at], at+1
		if c == '\\' && cssNameSign(name[index]) {
			c, next = cssEscaped(text, at)
		}
		if 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != name[index] {
			return 0, false
		}
		at = next
	}
	return at, true
}

// cssNameSign is a character a name holds, which an escape may write.
func cssNameSign(c byte) bool {
	return 'a' <= c && c <= 'z' || '0' <= c && c <= '9' || c == '-' || c == '_'
}

// cssJoins is whether a byte and the one after it would read as one name or
// at-rule, with nothing between them.
func cssJoins(before, after byte) bool {
	return (cssNameByte(before) || before == '@') && cssNameByte(after)
}

// cssNameByte is a byte of a name as a style holds it: a character a name
// holds in either case, an escape's backslash, or a byte of a character past
// ASCII.
func cssNameByte(c byte) bool {
	return cssNameSign(c) || 'A' <= c && c <= 'Z' || c == '\\' || c >= 0x80
}

// cssEscaped is the ASCII character the escape at a backslash writes, 0 for
// another or none, and where the escape ends.
func cssEscaped(text string, at int) (byte, int) {
	at++
	if at >= len(text) {
		return 0, at
	}
	if !isHex(text[at]) {
		switch c := text[at]; {
		case c == '\n' || c == '\r' || c == '\f':
			// A backslash before a line's end escapes nothing in a name.
			return 0, at
		case c < 0x80:
			return c, at + 1
		}
		return 0, at + 1
	}
	value, end := 0, at
	for end < len(text) && end < at+6 && isHex(text[end]) {
		value = value*16 + hexValue(text[end])
		end++
	}
	switch {
	case strings.HasPrefix(text[end:], "\r\n"):
		end += 2
	case end < len(text) && strings.IndexByte(" \t\n\r\f", text[end]) >= 0:
		end++
	}
	if value == 0 || value >= 0x80 {
		return 0, end
	}
	return byte(value), end
}

func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

func hexValue(c byte) int {
	switch {
	case c <= '9':
		return int(c - '0')
	case c >= 'a':
		return int(c-'a') + 10
	}
	return int(c-'A') + 10
}

// heldAddress is whether what a url() or a string names is a part of the
// file or a picture held in it.
func heldAddress(named string) bool {
	inner := strings.Trim(strings.TrimSpace(named), `"'`)
	return strings.HasPrefix(inner, "#") || heldPicture(strings.ToLower(strings.Join(strings.Fields(inner), "")))
}
