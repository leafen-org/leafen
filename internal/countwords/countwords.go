// Package countwords writes the server's English with a count in it: "1 page
// was made", "3 pages were made". The screens' catalogs have a line for one
// and a line for more; what the server writes itself is one format, whose
// counts may be 1.
package countwords

import (
	"fmt"
	"reflect"
	"regexp"
	"strings"
)

var (
	verb = regexp.MustCompile(`%(?:\[(\d+)\])?[-+# 0]*\d*(?:\.\d+)?([a-zA-Z%])`)
	// What a count counts, right after it: words that go before a noun, the
	// noun in the plural, another after "or" or "and", and how the verb begins.
	counted = regexp.MustCompile(`^( (?:(?:other|more|unread|separate|resolved|linked|full-page|top-level|Notion|Leafen|database|data|view|table|board|row) )*)` +
		`(people|[a-z]+s)\b((?: or | and )(?:people|[a-z]+s)\b)?( (?:were|weren’t|weren't|are|aren’t|aren't|have|haven’t|haven't|need|don’t|don't|name|fill|hold|came|come|stay)\b)?`)
	one = map[string]string{"were": "was", "weren’t": "wasn’t", "weren't": "wasn't", "are": "is", "aren’t": "isn’t", "aren't": "isn't", "have": "has", "haven’t": "hasn’t",
		"haven't": "hasn't", "need": "needs", "don’t": "doesn’t", "don't": "doesn't", "name": "names", "fill": "fills", "hold": "holds", "came": "came", "come": "comes", "stay": "stays"}
	// Words that end as a plural does and are none.
	notNouns = map[string]bool{"is": true, "was": true, "has": true, "needs": true, "goes": true, "stays": true, "comes": true, "as": true, "less": true, "times": false}
)

// Of is the count with its noun: "1 page", "2 pages".
func Of(count int, one, more string) string {
	if count == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", count, more)
}

// Sprintf is fmt.Sprintf, the noun after a count of 1 in the singular, and the
// verb right after the noun with it. Only the format's own words change, none
// of an argument's.
func Sprintf(format string, args ...any) string {
	var said strings.Builder
	from, next := 0, 0
	for _, at := range verb.FindAllStringSubmatchIndex(format, -1) {
		if at[0] < from || format[at[4]:at[5]] == "%" {
			continue
		}
		if at[2] >= 0 {
			next = 0
			for _, digit := range format[at[2]:at[3]] {
				next = next*10 + int(digit-'0')
			}
			next--
		}
		argument := next
		next++
		if format[at[4]:at[5]] != "d" || argument < 0 || argument >= len(args) || !isOne(args[argument]) {
			continue
		}
		words := counted.FindStringSubmatch(format[at[1]:])
		if words == nil || notNouns[words[2]] {
			continue
		}
		said.WriteString(format[from:at[1]] + words[1] + singular(words[2]))
		if words[3] != "" {
			// "1 page or row", of "pages and rows".
			said.WriteString(" or " + singular(words[3][strings.LastIndexByte(words[3], ' ')+1:]))
		}
		if words[4] != "" {
			said.WriteString(" " + one[words[4][1:]])
		}
		from = at[1] + len(words[0])
	}
	return fmt.Sprintf(said.String()+format[from:], args...)
}

func isOne(argument any) bool {
	value := reflect.ValueOf(argument)
	switch {
	case !value.IsValid():
		return false
	case value.CanInt():
		return value.Int() == 1
	case value.CanUint():
		return value.Uint() == 1
	}
	return false
}

func singular(noun string) string {
	switch {
	case noun == "people":
		return "person"
	case strings.HasSuffix(noun, "ies"):
		return strings.TrimSuffix(noun, "ies") + "y"
	case strings.HasSuffix(noun, "ches"), strings.HasSuffix(noun, "shes"), strings.HasSuffix(noun, "sses"), strings.HasSuffix(noun, "xes"):
		return strings.TrimSuffix(noun, "es")
	}
	return strings.TrimSuffix(noun, "s")
}
