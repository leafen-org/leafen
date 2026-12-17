package wopi

import (
	"encoding/base64"
	"strings"
	"unicode/utf16"
)

// DecodeUTF7 reads a name WOPI sends in UTF-7 (RFC 2152), as it sends the
// names in X-WOPI-SuggestedTarget, X-WOPI-RelativeTarget and
// X-WOPI-RequestedName; text it can't read stays as it came.
func DecodeUTF7(text string) string {
	var out strings.Builder
	for i := 0; i < len(text); i++ {
		if text[i] != '+' {
			out.WriteByte(text[i])
			continue
		}
		end := i + 1
		for end < len(text) && strings.IndexByte("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/", text[end]) >= 0 {
			end++
		}
		run := text[i+1 : end]
		if run == "" {
			out.WriteByte('+') // "+-" is a plus sign
		} else if bytes, err := base64.RawStdEncoding.DecodeString(run); err == nil {
			units := make([]uint16, 0, len(bytes)/2)
			for j := 0; j+1 < len(bytes); j += 2 {
				units = append(units, uint16(bytes[j])<<8|uint16(bytes[j+1]))
			}
			out.WriteString(string(utf16.Decode(units)))
		} else {
			return text
		}
		if end < len(text) && text[end] == '-' {
			end++
		}
		i = end - 1
	}
	return out.String()
}

// EncodeUTF7 writes a name as WOPI sends names, in UTF-7 (RFC 2152), as the
// host answers one in X-WOPI-ValidRelativeTarget: printable ASCII as it is
// (a plus sign as "+-"), any other run of characters in a "+…-" of the
// base64 of their UTF-16 — as Leafen's editors write the names they send.
func EncodeUTF7(text string) string {
	var out strings.Builder
	var run []uint16
	flush := func() {
		if len(run) == 0 {
			return
		}
		bytes := make([]byte, 0, 2*len(run))
		for _, unit := range run {
			bytes = append(bytes, byte(unit>>8), byte(unit))
		}
		out.WriteString("+" + base64.RawStdEncoding.EncodeToString(bytes) + "-")
		run = run[:0]
	}
	for _, r := range text {
		switch {
		case r == '+':
			flush()
			out.WriteString("+-")
		case r >= 0x20 && r < 0x7f:
			flush()
			out.WriteRune(r)
		default:
			run = append(run, utf16.Encode([]rune{r})...)
		}
	}
	flush()
	return out.String()
}
