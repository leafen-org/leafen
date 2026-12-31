package outbound

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// People's email addresses that go out in a call's body, which the app that
// makes it never has: where the body holds {{person:<ID>.email}}, for each ID
// the call names (Request.People), Leafen writes that person's address as the
// call leaves. The call names them beside the body because what people write
// is in the body too — a title, a note —, and one who wrote those very letters
// there would have someone's address filled in: a mention the call doesn't
// name stays the text it is.
//
// They go to an address the app's manifest names for it alone (Entry.Emails),
// in the body alone: an address and a header are kept in records on the way.
// An answer that leads elsewhere is the call's answer, and isn't followed. And
// they don't come back into this server, where the app would read them at a
// place of its own (ComesBack).

// personMentioned begins a mention of a person in a body.
const personMentioned = "{{person:"

// PersonEmail is how a body mentions a person's address, by their ID.
func PersonEmail(id string) string { return personMentioned + id + ".email}}" }

// peopleAsked is why a call may not carry people's addresses as it asks to,
// "" where it may.
func (asked Request) peopleAsked(call Call, body []byte) string {
	for name, value := range asked.Headers {
		if strings.Contains(name+value, personMentioned) {
			return "people's email addresses go only into the body"
		}
	}
	switch {
	case strings.Contains(asked.URL, personMentioned):
		return "people's email addresses go only into the body"
	case len(asked.People) == 0:
		return ""
	case call.Large != nil:
		return "a call that carries people's email addresses carries no file"
	case asked.BodyBase64:
		return "people's email addresses go into a body of text, not one in base64"
	}
	for _, id := range asked.People {
		if !bytes.Contains(body, []byte(PersonEmail(id))) {
			return "people names " + quoted(id) + ", whom the body doesn't mention as " + personMentioned + "<ID>.email}}"
		}
	}
	return ""
}

func quoted(id string) string { return `"` + strings.ToValidUTF8(id[:min(len(id), 60)], "") + `"` }

// takesEmails says an address is under an entry people's addresses may go to.
func takesEmails(entries []Entry, target *url.URL) bool {
	_, takes := EntryFor(slices.DeleteFunc(slices.Clone(entries), func(entry Entry) bool { return !entry.Emails }), target)
	return takes
}

// withPeople is a body with the addresses of those the call names, each
// written as a body of its kind writes a text.
func (asked Request) withPeople(ctx context.Context, call Call, body []byte, contentType string) ([]byte, error) {
	addresses, err := call.People(ctx, asked.People)
	if err != nil {
		return nil, err
	}
	written := writtenIn(contentType)
	for _, id := range asked.People {
		body = bytes.ReplaceAll(body, []byte(PersonEmail(id)), []byte(written(addresses[id])))
	}
	return body, nil
}

// writtenIn is how a text stands within one of a content type's.
func writtenIn(contentType string) func(string) string {
	kind, _, _ := mime.ParseMediaType(contentType)
	switch {
	case kind == "application/x-www-form-urlencoded":
		return url.QueryEscape
	case kind == "application/json" || strings.HasSuffix(kind, "+json"):
		return func(text string) string {
			held := bytes.Buffer{}
			encoder := json.NewEncoder(&held)
			encoder.SetEscapeHTML(false)
			_ = encoder.Encode(text)
			return strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(held.String()), `"`), `"`)
		}
	case kind == "application/xml" || kind == "text/xml" || strings.HasSuffix(kind, "+xml"):
		return func(text string) string {
			held := strings.Builder{}
			_ = xml.EscapeText(&held, []byte(text))
			return held.String()
		}
	}
	return func(text string) string { return text }
}

// peopleHeader marks a call that carries people's addresses, so that this
// server knows it as its own wherever it comes in by: its public address, a
// tunnel's, one on the office's network, another name someone gave it. Each
// call's mark is another, and says nothing to anyone else.
const peopleHeader = "X-Leafen-Relayed"

var peopleKey = func() []byte {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	return key
}()

func peopleMark(nonce string) string {
	mac := hmac.New(sha256.New, peopleKey)
	_, _ = mac.Write([]byte(nonce))
	return nonce + "." + hex.EncodeToString(mac.Sum(nil)[:16])
}

func markPeople(headers http.Header) {
	nonce := make([]byte, 12)
	_, _ = rand.Read(nonce)
	headers.Set(peopleHeader, peopleMark(hex.EncodeToString(nonce)))
}

// ComesBack says a request is one of this server's own that carries people's
// addresses, come in at the server itself: it is refused before anything
// reads it.
func ComesBack(request *http.Request) bool {
	mark := request.Header.Get(peopleHeader)
	nonce, _, marked := strings.Cut(mark, ".")
	return marked && hmac.Equal([]byte(mark), []byte(peopleMark(nonce)))
}
