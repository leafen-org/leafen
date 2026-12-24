// Package typedvalues says where one value ends and the next begins in a text
// a person typed several in — keywords to be told of, hosts reached directly.
// The words over such a field ask for a comma, so the comma of whichever
// keyboard was typed on ends a value: "," and the full-width "，" and "、" of
// Chinese and Japanese keyboards, "،" of Arabic, Persian and Urdu ones, "፣" of
// Amharic, "၊" of Burmese; and so does a line's end. The screens read the same
// text by the same rule (shared-web/src/typedValues.ts).
//
// Not for a list a program sends or keeps, whose one mark is ",", nor for a
// value that may hold a comma of its own.
package typedvalues

import "strings"

const commas = ",，、､،፣၊"

func ends(letter rune) bool {
	return letter == '\n' || letter == '\r' || strings.ContainsRune(commas, letter)
}

// Split reads the values a text names, each trimmed, none of them empty.
func Split(text string) []string {
	values := []string{}
	for _, value := range strings.FieldsFunc(text, ends) {
		if value = strings.TrimSpace(value); value != "" {
			values = append(values, value)
		}
	}
	return values
}

// PlainCommas is a text with each keyboard's comma as ",", for a reader
// outside Leafen that knows that one alone.
func PlainCommas(text string) string {
	return strings.Map(func(letter rune) rune {
		if strings.ContainsRune(commas, letter) {
			return ','
		}
		return letter
	}, text)
}
