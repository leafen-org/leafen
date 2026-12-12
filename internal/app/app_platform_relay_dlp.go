package app

import (
	"bytes"
	"encoding/json"
	"mime"
	"net/url"
	"strings"
)

// appRelayDLPTexts is what an app's relayed request gives the address it
// goes to, as that address reads it, for the organization's data rules: the
// raw body and query, and also the query's keys and values and the path
// with their escapes undone (as a client's encodeURIComponent or
// URLSearchParams writes Korean), each header's name and value as the app
// sent it — a secret's {{secret:…}} place, never what fills it — and a JSON
// or form body's own strings, its \u escapes and %-escapes undone. A term
// in any of them keeps the request from leaving.
func appRelayDLPTexts(target *url.URL, headers map[string]string, contentType string, body []byte) []any {
	texts := []string{string(body), target.RawQuery, target.Path}
	// A query with a bad escape still gives what it could read.
	query, _ := url.ParseQuery(target.RawQuery)
	texts = appendDLPValues(texts, query)
	for name, value := range headers {
		texts = append(texts, name, value)
	}
	kind, _, _ := mime.ParseMediaType(contentType)
	switch {
	case kind == "application/x-www-form-urlencoded":
		form, _ := url.ParseQuery(string(body))
		texts = appendDLPValues(texts, form)
	case json.Valid(body):
		texts = appendJSONStrings(texts, body)
	}
	out := make([]any, 0, len(texts))
	for _, text := range texts {
		if strings.TrimSpace(text) != "" {
			out = append(out, text)
		}
	}
	return out
}

func appendDLPValues(texts []string, values url.Values) []string {
	for key, list := range values {
		texts = append(texts, key)
		texts = append(texts, list...)
	}
	return texts
}

// appendJSONStrings adds every string a JSON document holds, keys too.
func appendJSONStrings(texts []string, body []byte) []string {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	for {
		token, err := decoder.Token()
		if err != nil {
			return texts
		}
		if text, ok := token.(string); ok {
			texts = append(texts, text)
		}
	}
}
