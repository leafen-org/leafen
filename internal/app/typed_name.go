package app

import (
	"strings"

	"golang.org/x/text/unicode/norm"
)

// A name typed to confirm a step that can't be undone — deleting an account
// that has only a name, resetting the server, proving it is its owner by the
// server's name — is the name asked for when its letters are, whatever their
// case and however a keyboard types its dashes, quotes and spaces: a name
// holding an en dash, curly quotes or a non-breaking space, which no keyboard
// types as such, is typed with the plain ones; spaces around it or doubled
// don't count, nor invisible joiners. The screens check by the same rule
// (shared-web/src/typedName.ts).

// typedNameForm is the form a typed name is compared in.
func typedNameForm(text string) string {
	text = strings.Map(func(letter rune) rune {
		switch {
		case letter >= 0x200B && letter <= 0x200D, letter == 0x2060, letter == 0xFEFF:
			return -1
		case letter >= 0x2010 && letter <= 0x2015, letter == 0x2212, letter == 0xFE58:
			return '-'
		case letter >= 0x2018 && letter <= 0x201B:
			return '\''
		case letter >= 0x201C && letter <= 0x201F:
			return '"'
		}
		return letter
	}, norm.NFKC.String(text))
	return strings.ToLower(strings.Join(strings.Fields(text), " "))
}

// typedNameMatches is whether typed is name as a person types it; never for
// an empty name.
func typedNameMatches(typed, name string) bool {
	asked := typedNameForm(name)
	return asked != "" && typedNameForm(typed) == asked
}
