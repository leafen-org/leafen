package app

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// drawnAlike are letters of other alphabets, and digits, that are drawn as a
// Latin letter is: "Lеafen" with a Cyrillic "е" reads as Leafen's own name. The
// capitals come before the small letters, since a script's capital may look
// like a Latin letter its small one doesn't (Cyrillic В and в).
var drawnAlike = strings.NewReplacer(
	"А", "a", "В", "b", "Е", "e", "Ѕ", "s", "І", "l", "Ј", "j", "К", "k", "М", "m", "Н", "h", "О", "o", "Р", "p", "С", "c", "Т", "t", "У", "y", "Х", "x", "Ԁ", "d", "Ԛ", "q", "Ԝ", "w",
	"а", "a", "е", "e", "ѕ", "s", "і", "l", "ј", "j", "о", "o", "р", "p", "с", "c", "у", "y", "х", "x", "ԁ", "d", "ԛ", "q", "ԝ", "w", "һ", "h", "ӏ", "l", "Ӏ", "l",
	"Α", "a", "Β", "b", "Ε", "e", "Ζ", "z", "Η", "h", "Ι", "l", "Κ", "k", "Μ", "m", "Ν", "n", "Ο", "o", "Ρ", "p", "Τ", "t", "Υ", "y", "Χ", "x",
	"α", "a", "ι", "l", "κ", "k", "ν", "v", "ο", "o", "ρ", "p", "υ", "u", "χ", "x",
	"օ", "o", "ո", "n", "ս", "u", "ց", "g", "ɑ", "a", "ɡ", "g", "ı", "l",
	"I", "l", "i", "l", "1", "l", "|", "l", "0", "o",
)

// nameShape is a name as the eye takes it, for telling whether one passes for
// another: its letters small and in their plain forms, those of other
// alphabets that look the same as the Latin ones, and what doesn't show or is
// easily missed — spaces, marks over letters, joiners — left out.
func nameShape(name string) string {
	plain := strings.Map(func(letter rune) rune {
		if unicode.IsSpace(letter) || unicode.In(letter, unicode.Mn, unicode.Cf) {
			return -1
		}
		return letter
	}, norm.NFKD.String(name))
	return strings.ToLower(drawnAlike.Replace(plain))
}

// Leafen's own names as nameShape makes them.
var leafenShape, leafenKoreanShape = nameShape("Leafen"), nameShape("리펜")

// readsAsLeafen says whether a name passes for Leafen's own, in English or in
// Korean: one rule for what an app is called and who it says made it, a page
// plugin's and one's on the app platform (account.Checks.ReadsAsLeafen).
func readsAsLeafen(name string) bool {
	shape := nameShape(name)
	return strings.Contains(shape, leafenShape) || strings.Contains(shape, leafenKoreanShape)
}
