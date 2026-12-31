package app

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
)

// requestWord is one thing a request says: Field is where, a path of names as
// its handler reads them ("/blocks/0/url", a query's or a form's name), and
// Value what, decoded however it was written.
type requestWord struct{ Field, Value string }

// requestWords is all a request says, its path, its query and its body, at any
// depth: JSON, a form, one in parts, JSON in any of those. false is for a body
// that isn't what it says it is, whose handler may still read it.
func requestWords(request *http.Request) ([]requestWord, bool, error) {
	words := []requestWord{{Value: request.URL.Path}}
	for name, given := range request.URL.Query() {
		for _, value := range given {
			words = valueSays(words, "?"+name, value)
		}
	}
	body, err := readUserKeyBody(request)
	if err != nil || len(bytes.TrimSpace(body)) == 0 {
		return words, true, err
	}
	words, read := bodyWords(words, "", request.Header.Get("Content-Type"), body)
	return words, read, nil
}

// bodyWords adds what a body of a kind says, or one of its parts.
func bodyWords(words []requestWord, field, kind string, body []byte) ([]requestWord, bool) {
	media, params, err := mime.ParseMediaType(kind)
	if err != nil {
		media = ""
	}
	switch {
	case media == "application/x-www-form-urlencoded":
		values, err := url.ParseQuery(string(body))
		for name, given := range values {
			for _, value := range given {
				words = valueSays(words, field+"/"+name, value)
			}
		}
		return words, err == nil
	case strings.HasPrefix(media, "multipart/") && params["boundary"] != "":
		reader := multipart.NewReader(bytes.NewReader(body), params["boundary"])
		for parts := 0; ; parts++ {
			part, err := reader.NextPart()
			if err != nil {
				return words, errors.Is(err, io.EOF)
			}
			said, err := io.ReadAll(part)
			if err != nil {
				return words, false
			}
			name := field + "/" + part.FormName()
			for _, value := range []string{part.FileName(), part.Header.Get("Content-Location")} {
				if value != "" {
					words = append(words, requestWord{name + ":name", value})
				}
			}
			switch kind := part.Header.Get("Content-Type"); {
			case part.FileName() != "" || media == "multipart/related" && parts > 0:
				// A file's bytes: its name and what is said of it go before.
				words = append(words, requestWord{name + ":bytes", string(said)})
			case kind == "" || strings.HasPrefix(kind, "text/plain"):
				words = valueSays(words, name, string(said))
			default:
				read := false
				if words, read = bodyWords(words, name, kind, said); !read {
					return words, false
				}
			}
		}
	case media == "" || strings.HasSuffix(media, "json"):
		if more, isJSON := jsonSays(words, field, body); isJSON {
			return more, true
		}
		// With no kind said it may be a file's bytes.
		return append(words, requestWord{field + "/", string(body)}), media == ""
	}
	// JSON whatever it is said to be, as a handler that reads it itself takes
	// it; else a file's bytes, or something no handler reads as words.
	if more, isJSON := jsonSays(words, field, body); isJSON {
		return more, true
	}
	return append(words, requestWord{field + ":bytes", string(body)}), true
}

// valueSays adds a value, and what is in it where it is JSON itself.
func valueSays(words []requestWord, field, value string) []requestWord {
	words = append(words, requestWord{field, value})
	if trimmed := strings.TrimSpace(value); strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		if more, isJSON := jsonSays(words, field, []byte(trimmed)); isJSON {
			return more
		}
	}
	return words
}

// opensAsJSON says a value is JSON itself, whose words are said after it.
func opensAsJSON(value string) bool {
	trimmed := strings.TrimSpace(value)
	return (strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[")) && jsontext.Value(trimmed).IsValid(jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true))
}

// whereSaid is how much is said of where some JSON's strings are, at most, for
// each letter of it: a name as long as the JSON, or arrays as deep, are in
// where each string among them is, and would take its length times over.
const whereSaid = 32

// nowhereSaid is where a string is past that: in no field that is known, so
// what it names is asked about.
const nowhereSaid = "/…"

// jsonSays adds the strings of some JSON, its fields' names left out: they are
// in where each is, but for one that is an address itself, a word as any other
// (what each address is given). false is for what isn't JSON.
func jsonSays(words []requestWord, field string, value []byte) ([]requestWord, bool) {
	reader := jsontext.NewDecoder(bytes.NewReader(value), jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true))
	said, left := words, whereSaid*len(value)
	where := func() string {
		if left <= 0 || field == nowhereSaid {
			return nowhereSaid
		}
		at := field + string(reader.StackPointer())
		left -= len(at)
		return at
	}
	for {
		token, err := reader.ReadToken()
		if errors.Is(err, io.EOF) {
			return said, true
		} else if err != nil {
			return words, false
		}
		if token.Kind() != jsontext.KindString {
			continue
		}
		if kind, length := reader.StackIndex(reader.StackDepth()); kind == jsontext.KindBeginObject && length%2 == 1 {
			// A field's name.
			if name := token.String(); strings.Contains(name, "@") || strings.Contains(name, "//") {
				said = append(said, requestWord{where(), name})
			}
			continue
		}
		said = valueSays(said, where(), token.String())
	}
}
