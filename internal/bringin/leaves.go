package bringin

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html"
	"io"
	"net/url"
	"strings"

	"leafen.org/leafen/internal/meant"
)

// What of this server may never leave it — who its people are to it, a token,
// where a button sends, an app's secret — is taken out by the service that
// writes a part. This is the second door: a part's bytes are read again as
// they are written (Packing.Out), against the very values this server keeps,
// and the making stops at the first of them. A name isn't one of them: "Bora"
// is a word people write in pages too.

// ErrLeaves is a part that holds what may not leave. The error it comes in is
// a *Refusal too, saying which part and what kind of thing.
var ErrLeaves = errors.New("share file: a part holds what may not leave this server")

// PrivateKind is what a value that may not leave is.
type PrivateKind string

const (
	PrivateAccount PrivateKind = "account" // an account's ID
	PrivateEmail   PrivateKind = "email"   // an account's email address
	PrivateToken   PrivateKind = "token"   // what is kept of a live token to know it by: its first letters
	PrivateSend    PrivateKind = "send"    // where a step sends, or a header it sends with
	PrivateSecret  PrivateKind = "secret"  // an app's secret or setting
)

// PrivateShortest is the shortest value looked for, in bytes: a setting of
// "on" or "42" is in every part, and says nothing of whose it was.
const PrivateShortest = 8

// Private are the values of this server that may not leave it, ready to be
// looked for in what is written. It is read by many at once.
type Private struct {
	// begin tells at once that no value begins with four bytes, by a hash of them.
	begin [1 << 12]uint64
	// by are the values by their first bytes (key), each with its letters folded.
	by      map[uint64][]private
	longest int
}

type private struct {
	folded, value string
	kind          PrivateKind
}

// NewPrivate readies values to be looked for.
func NewPrivate() *Private { return &Private{by: map[uint64][]private{}} }

// Add takes one more. It is looked for as it is and as JSON, HTML, an address,
// hexadecimal and base64 write it, whatever the case of its letters.
func (all *Private) Add(kind PrivateKind, value string) {
	value = strings.TrimSpace(value)
	if len(value) < PrivateShortest {
		return
	}
	seen := map[string]bool{}
	for _, written := range writtenAs(value) {
		folded := string(fold(nil, []byte(written)))
		if len(folded) < PrivateShortest || seen[folded] {
			continue
		}
		seen[folded] = true
		at := beginHash(folded)
		all.begin[at/64] |= 1 << (at % 64)
		key := beginKey(folded)
		all.by[key] = append(all.by[key], private{folded: folded, value: value, kind: kind})
		all.longest = max(all.longest, len(folded))
	}
}

// writtenAs is a value as other text would have it.
func writtenAs(value string) []string {
	quoted := func(text string, html bool) string {
		var written bytes.Buffer
		encoder := json.NewEncoder(&written)
		encoder.SetEscapeHTML(html)
		// A string is always written.
		_ = encoder.Encode(text)
		return strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(written.String()), `"`), `"`)
	}
	ways := []string{value, quoted(value, true), quoted(value, false), quoted(quoted(value, true), true), quoted(quoted(value, false), false),
		html.EscapeString(value), url.QueryEscape(value), url.PathEscape(value), hex.EncodeToString([]byte(value))}
	// Base64 writes a value three ways, by where among three bytes it begins:
	// of each, the letters its neighbours have no part in.
	for shift := range 3 {
		padded := append(make([]byte, shift), value...)
		padded = padded[:len(padded)/3*3]
		for _, letters := range []*base64.Encoding{base64.StdEncoding, base64.URLEncoding} {
			if written := letters.EncodeToString(padded); len(written) > 4 {
				ways = append(ways, written[(shift+2)/3*4:])
			}
		}
	}
	return ways
}

// fold makes ASCII letters small.
func fold(to, from []byte) []byte {
	for _, letter := range from {
		if letter >= 'A' && letter <= 'Z' {
			letter += 'a' - 'A'
		}
		to = append(to, letter)
	}
	return to
}

type letters interface{ ~string | ~[]byte }

func beginKey[text letters](folded text) uint64 {
	var key uint64
	for index := range PrivateShortest {
		key = key<<8 | uint64(folded[index])
	}
	return key
}

func beginHash[text letters](folded text) uint32 {
	four := uint32(folded[0]) | uint32(folded[1])<<8 | uint32(folded[2])<<16 | uint32(folded[3])<<24
	return four * 2654435761 >> 14
}

// find is the first of the values in folded text that begins before end.
func (all *Private) find(folded []byte, end int) (private, bool) {
	for at := 0; at < end && at+PrivateShortest <= len(folded); at++ {
		hash := beginHash(folded[at:])
		if all.begin[hash/64]&(1<<(hash%64)) == 0 {
			continue
		}
		for _, one := range all.by[beginKey(folded[at:])] {
			if len(folded)-at >= len(one.folded) && string(folded[at:at+len(one.folded)]) == one.folded {
				return one, true
			}
		}
	}
	return private{}, false
}

// Watched is where a part is written, held to what may not leave.
type Watched struct {
	to      io.Writer
	private *Private
	title   string
	// tail are the last bytes written, folded: a value may go on into the next.
	tail    []byte
	stopped error
}

// Watch holds what is written to a part, of this title, to what may not leave:
// Packing.Out is one. With no values it only writes on.
func (all *Private) Watch(to io.Writer, title string) *Watched {
	return &Watched{to: to, private: all, title: title}
}

// Write writes on, or stops for good at the first value that may not leave:
// nothing of the write it is in goes on.
func (watched *Watched) Write(written []byte) (int, error) {
	if watched.stopped != nil {
		return 0, watched.stopped
	}
	if watched.private != nil && watched.private.longest > 0 {
		text := fold(watched.tail, written)
		if found, is := watched.private.find(text, len(text)); is {
			watched.stopped = errors.Join(ErrLeaves, &Refusal{Code: CodeLeaves, Why: meant.ShareLeaves(meant.Name(watched.title), found.said())})
			return 0, watched.stopped
		}
		keep := min(len(text), watched.private.longest-1)
		watched.tail = append(make([]byte, 0, keep+len(written)), text[len(text)-keep:]...)
	}
	return watched.to.Write(written)
}

// Unwatched is where, of a part written to out (Packing.Out), the bytes of a
// file someone put in go: a photo, a document. What is inside of those is not
// read here, nor taken for a value begun in the text around them. A writer
// that keeps bytes back (a zip.Writer) is flushed before and after.
func Unwatched(out io.Writer) io.Writer {
	watched, is := out.(*Watched)
	if !is {
		return out
	}
	return writerFunc(func(written []byte) (int, error) {
		if watched.stopped != nil {
			return 0, watched.stopped
		}
		watched.tail = watched.tail[:0]
		return watched.to.Write(written)
	})
}

type writerFunc func([]byte) (int, error)

func (write writerFunc) Write(written []byte) (int, error) { return write(written) }

// said is what was found, as its maker is told. An email address is said, as
// they have it in what they share; nothing else is.
func (found private) said() meant.Value {
	switch found.kind {
	case PrivateEmail:
		return meant.Said(meant.ShareLeavesEmail(meant.Name(found.value)))
	case PrivateAccount:
		return meant.Said(meant.ShareLeavesAccount)
	case PrivateToken:
		return meant.Said(meant.ShareLeavesToken)
	case PrivateSend:
		return meant.Said(meant.ShareLeavesSend)
	}
	return meant.Said(meant.ShareLeavesSecret)
}
