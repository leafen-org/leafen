package v1

import (
	"errors"
	"strings"
)

// A clause is one condition of a search (the API's query parameter): a field,
// how its value must match, and the value. One with no field is a word looked
// for in names and addresses.
type clause struct {
	field, value string
	// whole is for "=", the value whole; prefix for ":value*".
	whole, prefix bool
}

// errQuery and errQueryUnit are a search that can't be read, and one of an
// org unit that isn't there.
var (
	errQuery     = errors.New("Invalid Input: query")
	errQueryUnit = errors.New("Invalid Input: Org unit not found")
)

// clausesOf reads a search: clauses apart by spaces, every one to be met —
// "name:Kim orgUnitPath='/Sales/East'" — a value with a space in it in
// quotes, a quote in it after a backslash.
func clausesOf(query string) ([]clause, error) {
	clauses := []clause{}
	at := 0
	for at < len(query) {
		if query[at] == ' ' {
			at++
			continue
		}
		read := clause{}
		if end := strings.IndexAny(query[at:], " :='\""); end > 0 && (query[at+end] == ':' || query[at+end] == '=') {
			read.field, read.whole = strings.ToLower(query[at:at+end]), query[at+end] == '='
			at += end + 1
		}
		quote := byte(0)
		if at < len(query) && (query[at] == '\'' || query[at] == '"') {
			quote = query[at]
			at++
		}
		value := strings.Builder{}
		closed := quote == 0
		for at < len(query) {
			if quote != 0 && query[at] == '\\' && at+1 < len(query) {
				at++
			} else if quote != 0 && query[at] == quote {
				closed = true
				at++
				break
			} else if quote == 0 && query[at] == ' ' {
				break
			}
			value.WriteByte(query[at])
			at++
		}
		if !closed {
			return nil, errQuery
		}
		read.value = value.String()
		if cut, starred := strings.CutSuffix(read.value, "*"); starred && read.field != "" && !read.whole && quote == 0 {
			read.value, read.prefix = cut, true
		}
		clauses = append(clauses, read)
	}
	return clauses, nil
}

// meets says whether a text meets the clause, whatever its case.
func (clause clause) meets(text string) bool {
	text, value := strings.ToLower(text), strings.ToLower(clause.value)
	switch {
	case clause.whole:
		return text == value
	case clause.prefix:
		return strings.HasPrefix(text, value)
	}
	return strings.Contains(text, value)
}
