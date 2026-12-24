// Package csvcell is how Leafen writes text into a cell of a CSV file someone
// takes away and may open in a spreadsheet, the same wherever they take it
// from: the pages' exports and what is taken out of an installed app.
//
// It keeps to the standard library, so a service built on it carries nothing
// of the documents' code.
package csvcell

import (
	"regexp"
	"strings"
)

// number is a whole cell a spreadsheet reads as a number: "-1.5", "+3",
// "-0.25e3"; shownNumber a number as a number column shows it, its thousands
// separators, a percent or a currency's sign or code before it ("-1,234.5",
// "-12.5%", "-US$12.50", "-SGD 1,234.50").
var (
	number      = regexp.MustCompile(`^[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?$`)
	shownNumber = regexp.MustCompile(`^[+-]?(?:[A-Z]{0,3}\p{Sc}|[A-Z]{3}\x{00a0})?[+-]?(?:\d{1,3}(?:,\d{3})*|\d+)(?:\.\d+)?%?$`)
)

// Mark is the byte order mark such a file begins with, so that a spreadsheet
// reads its letters as UTF-8.
const Mark = "\xef\xbb\xbf"

// Text is a text as a cell keeps it: one a spreadsheet would run as a formula
// — starting with "=", "+", "-", "@", a tab or a carriage return, and no
// number — is kept a text by a "'" before it; a number, negative or signed, is
// written as it is ("-1.5").
func Text(text string) string {
	if text != "" && strings.ContainsRune("=+-@\t\r", rune(text[0])) && !number.MatchString(text) && !shownNumber.MatchString(text) {
		return "'" + text
	}
	return text
}
