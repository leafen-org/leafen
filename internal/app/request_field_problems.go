package app

import (
	"fmt"
	"unicode/utf8"
)

// Why a field many requests send isn't one (request_refusal.go), as the
// refusal of each says it after its own words, or "" for a field that is:
// a body that doesn't read, the request's new id, the revision it changes.

// requestBodyProblem is why a body didn't read as its request, or "" for one
// that did.
func requestBodyProblem(request string, err error) string {
	if err == nil {
		return ""
	}
	return bodyRefusalReason(request, err)
}

// newIDProblem is why the new id a request names itself or what it makes by
// can't be one.
func newIDProblem(field, value string, most int) string {
	switch count := utf8.RuneCountInString(value); {
	case value == "":
		return fmt.Sprintf("%s is empty: give a new id of yours, up to %d characters, so the same request sent again isn't done twice", field, most)
	case count > most:
		return fmt.Sprintf("%s is %d characters, over %d", field, count, most)
	}
	return ""
}

// newIDBytesProblem is newIDProblem for an id bounded in bytes.
func newIDBytesProblem(field, value string, most int) string {
	if len(value) > most {
		return fmt.Sprintf("%s is %d bytes, over %d", field, len(value), most)
	}
	return newIDProblem(field, value, most)
}

// expectedRevisionProblem is why a revision a change was made from can't be
// one: read says whose it is and where it is read.
func expectedRevisionProblem(field string, revision, least int, read string) string {
	if revision >= least {
		return ""
	}
	return fmt.Sprintf("%s is %s, %d or more, not %d", field, read, least, revision)
}

// textFieldProblem is why a text a request sends is too long, or empty where
// it is needed.
func textFieldProblem(field, value string, most int, required bool) string {
	switch count := utf8.RuneCountInString(value); {
	case value == "" && required:
		return field + " is empty"
	case count > most:
		return fmt.Sprintf("%s is %d characters, over %d", field, count, most)
	}
	return ""
}
