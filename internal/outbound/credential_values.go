package outbound

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// CredentialValueMax is the most bytes a credential's field holds.
const CredentialValueMax = 1024

// Why a value isn't one a credential's field holds, in a word: a screen says
// each in its person's language, beside the field.
const (
	CredentialEmpty = "empty"
	CredentialLong  = "long"
	CredentialLines = "lines"
	CredentialShort = "short"
)

// WhyNotCredential is why what a person typed isn't one a credential's field
// holds, in a word and as a sentence that goes on from the field's name —
// never what was typed; "" for one it holds.
func WhyNotCredential(value string, secret bool) (why, says string) {
	switch {
	case value == "":
		return CredentialEmpty, "is empty"
	case len(value) > CredentialValueMax:
		return CredentialLong, fmt.Sprintf("is at most %d bytes", CredentialValueMax)
	case !utf8.ValidString(value) || strings.ContainsAny(value, "\r\n\x00"):
		return CredentialLines, "is one line of text"
	case secret && len(value) < SecretMin:
		return CredentialShort, fmt.Sprintf("is at least %d characters", SecretMin)
	}
	return "", ""
}
