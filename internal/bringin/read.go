package bringin

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"
)

// What comes in is read more than once: by whoever looks a file through for
// Leafen's list, by the window that says what is in it, and by what puts it in
// its place. JSON lets one name stand twice in an object, and doesn't say which
// is meant: one reader takes the last, another puts the two together, so that
// words, a link or a step that sends could be there for one and not for the
// other. Nor do all of them take "Value" for "value". So whatever comes in is
// read here, one way for all: a name is what it is letter by letter, stands once,
// and once in whatever letters, and what isn't written so isn't read at all.
// Nothing Leafen writes is written so.

// errNoText is bytes that are no text: each reader puts something of its own in
// their place.
var errNoText = errors.New("it isn't UTF-8")

// errNamedTwice is an object with a name in it twice, in other letters.
var errNamedTwice = errors.New("a name stands twice in it")

// Names that aren't Leafen's may differ in their letters alone: those of the
// objects in namedByID are IDs, or what an app calls what a step is given, and
// all there is in those of anApps is an app's own.
var (
	namedByID = map[string]bool{"values": true, "cells": true, "inputs": true}
	anApps    = map[string]bool{"props": true, "appInput": true, "data": true}
)

// readOnce are how what comes in is read: as encoding/json does otherwise.
var readOnce = jsonv2.JoinOptions(json.DefaultOptionsV1(), jsontext.AllowDuplicateNames(false), jsonv2.MatchCaseInsensitiveNames(false))

// ReadJSON reads one JSON value of what came in. A name that stands twice in an
// object, however deep, is an error, as in a value into keeps as it is written.
func ReadJSON(raw []byte, into any, more ...jsonv2.Options) error {
	if !utf8.Valid(raw) {
		return errNoText
	}
	if err := namedOnce(raw); err != nil {
		return err
	}
	return jsonv2.Unmarshal(raw, into, append([]jsonv2.Options{readOnce}, more...)...)
}

// ReadJSONValues reads the values that stand one after another in what came in,
// as ReadJSON reads each, their numbers as they are written.
func ReadJSONValues(raw []byte) ([]any, error) {
	if !utf8.Valid(raw) {
		return nil, errNoText
	}
	if err := namedOnce(raw); err != nil {
		return nil, err
	}
	each, values := jsontext.NewDecoder(bytes.NewReader(raw), readOnce), []any{}
	for {
		written, err := each.ReadValue()
		if errors.Is(err, io.EOF) {
			return values, nil
		}
		if err != nil {
			return nil, err
		}
		decoder := json.NewDecoder(bytes.NewReader(written))
		decoder.UseNumber()
		var value any
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		values = append(values, value)
	}
}

// namedOnce refuses an object two of whose names differ in their letters alone.
// What is no JSON at all is left for its reader to say.
func namedOnce(raw []byte) error {
	reader := jsontext.NewDecoder(bytes.NewReader(raw), readOnce)
	// open are the objects and lists being read, each with the names it had so
	// far, none where they aren't Leafen's.
	type opened struct {
		names map[string]bool
		apps  bool
		last  string
	}
	open := []opened{{}}
	for {
		token, err := reader.ReadToken()
		if err != nil {
			return nil
		}
		in := &open[len(open)-1]
		switch token.Kind() {
		case '{', '[':
			next := opened{apps: in.apps || anApps[in.last]}
			if token.Kind() == '{' && !next.apps && !namedByID[in.last] {
				next.names = map[string]bool{}
			}
			open = append(open, next)
			continue
		case '}', ']':
			open = open[:len(open)-1]
			continue
		}
		if kind, length := reader.StackIndex(reader.StackDepth()); kind != '{' || length%2 == 0 {
			continue
		}
		in.last = token.String()
		if in.names == nil {
			continue
		}
		folded := FoldedLetters(in.last)
		if in.names[folded] {
			return errNamedTwice
		}
		in.names[folded] = true
	}
}

// FoldedLetters is a name as the readers that don't mind its letters compare it:
// each as the first of those it folds with.
func FoldedLetters(name string) string {
	return strings.Map(func(letter rune) rune {
		first := letter
		for next := unicode.SimpleFold(letter); next != letter; next = unicode.SimpleFold(next) {
			first = min(first, next)
		}
		return first
	}, name)
}
