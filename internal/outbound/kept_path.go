package outbound

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Where a call went, as it is kept and as a refusal says it: the host, and of
// the path what reads as words. The address of a chat channel's webhook, a
// file shared by its link or a bot's own API is itself what lets whoever has
// it in, and the record of calls is read by others than the app's and goes
// into the server's backups. An administrator still sees which service, and
// which part of it, an app went to.

// hiddenPart stands in a kept path for a part that may let someone in.
const hiddenPart = "…"

var (
	// partsApart are what words within one part of a path stand apart by.
	partsApart = regexp.MustCompile(`[-_.~ ]+`)
	// plainWord is a word as addresses write them: small letters, words put
	// together by their capitals, a short run of capitals, a year or another
	// short number, a version of an API.
	plainWord = regexp.MustCompile(`^(?:[A-Za-z]?[a-z]{0,15}(?:[A-Z][a-z]{2,15})*|[A-Z]{2,5}|\d{1,4}|v\d{1,3}(?:(?:alpha|beta)\d{0,2})?)$`)
	// noWord is a run of letters no word has.
	noWord = regexp.MustCompile(`(?i)[bcdfghjklmnpqrstvwxz]{5}`)
	// letIn are the words an address names what lets someone in by, right before it.
	letIn = []string{"key", "keys", "apikey", "apikeys", "token", "tokens", "secret", "secrets", "password", "passwords"}
)

// KeptPath is an escaped path with each part that may be a secret hidden: one
// that doesn't read as words, and whatever comes after a part that says a
// webhook, a key or a token follows. Hidden once, it stays as it is.
func KeptPath(escaped string) string {
	parts, follows := strings.Split(escaped, "/"), false
	for index, part := range parts {
		if part == "" {
			continue
		}
		said, err := url.PathUnescape(part)
		if follows || err != nil || !readsAsWords(said) {
			parts[index] = hiddenPart
		}
		said = strings.ToLower(said)
		follows = follows || strings.Contains(said, "hook") || slices.Contains(letIn, said)
	}
	return strings.Join(parts, "/")
}

func readsAsWords(part string) bool {
	for _, word := range partsApart.Split(part, -1) {
		if word == "" {
			continue
		}
		if strings.ContainsFunc(word, func(letter rune) bool { return letter > unicode.MaxASCII }) {
			// No secret is written in the letters of another script.
			if strings.ContainsFunc(word, func(letter rune) bool { return !unicode.IsLetter(letter) && !unicode.IsMark(letter) }) {
				return false
			}
			continue
		}
		if !plainWord.MatchString(word) || noWord.MatchString(word) {
			return false
		}
	}
	return true
}

// keptAddress is an address as a refusal says it: its host and its kept path,
// the values a call was filled with hidden first, which may read as words.
func keptAddress(address *url.URL, masked map[string]string) string {
	if address.Scheme == "" || address.Host == "" {
		return "this address"
	}
	return address.Scheme + "://" + toldAddress(address.Host, masked) + KeptPath(toldAddress(address.EscapedPath(), masked))
}

// goes keeps where a call goes in its record.
func (record *Record) goes(target *url.URL, masked map[string]string) {
	record.Host, record.Path = target.Host, KeptPath(toldAddress(target.EscapedPath(), masked))
}
