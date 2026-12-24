package v3

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode"

	"leafen.org/leafen/internal/account"
)

// bodyMost is the most a request's JSON may hold: a resource and the picture
// given with a file (contentHints), 2 MB of it in base64.
const bodyMost = 3 << 20

// readJSON reads a request's JSON body into value; an empty body is an
// empty object, as the Drive API takes one.
func readJSON(body io.Reader, value any) error {
	limited := &io.LimitedReader{R: body, N: bodyMost + 1}
	err := json.NewDecoder(limited).Decode(value)
	if limited.N <= 0 {
		return errBodyTooLarge
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

// errBodyTooLarge is a JSON body longer than the drive reads (bodyMost), as
// the server says it of every route: with how much a body may hold.
var errBodyTooLarge error = &apiError{status: http.StatusRequestEntityTooLarge, reason: "requestTooLarge",
	message: "The request is too large: its body may hold 3 MiB at most."}

// writeUnreadJSON answers a JSON body that couldn't be read: one too long as
// such (413), any other as the Drive API does.
func writeUnreadJSON(response http.ResponseWriter, err error) {
	if errors.Is(err, errBodyTooLarge) {
		writeFailure(response, err)
		return
	}
	writeInvalid(response, "Invalid JSON payload received.")
}

// What is judged of a request by what its body sends, before its route does
// it — whether it can't be undone (console_final.go), and what its person is
// asked (agent_asks_said.go) — is judged of the body as its route will read
// it (readJSON): the first value sent, its names whatever their case, an
// empty body an empty object. A body that gives a name twice, alike or but
// for its case, could be judged by one value and done by the other, so it is
// refused, as one that can't be read is: what can't be judged isn't let by.

// sentBody is a request's JSON body, each name in it given once.
type sentBody map[string]any

// value is what the body sends by a name, as the route's decoder finds it:
// whatever its case; nil where it sends none.
func (sent sentBody) value(name string) any {
	for given, value := range sent {
		if strings.EqualFold(given, name) {
			return value
		}
	}
	return nil
}

// readSent reads a request's JSON body to judge it by.
func readSent(raw []byte) (sentBody, error) {
	sent := sentBody{}
	if len(bytes.TrimSpace(raw)) == 0 {
		return sent, nil
	}
	// Read whole first, which refuses one nested past what it can follow.
	if err := json.NewDecoder(bytes.NewReader(raw)).Decode(&sent); err != nil {
		return nil, invalid("Invalid JSON payload received.")
	}
	if err := eachOnce(json.NewDecoder(bytes.NewReader(raw))); err != nil {
		return nil, err
	}
	return sent, nil
}

// eachOnce reads a JSON value and refuses one in which an object, however
// deep, gives a name more than once.
func eachOnce(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return invalid("Invalid JSON payload received.")
	}
	given := map[string]bool{}
	switch token {
	case json.Delim('{'):
		for decoder.More() {
			name, err := decoder.Token()
			if err != nil {
				return invalid("Invalid JSON payload received.")
			}
			alike := anyCase(fmt.Sprint(name))
			if given[alike] {
				return invalid(fmt.Sprintf("Invalid JSON payload received. %q is given more than once.", name))
			}
			given[alike] = true
			if err := eachOnce(decoder); err != nil {
				return err
			}
		}
	case json.Delim('['):
		for decoder.More() {
			if err := eachOnce(decoder); err != nil {
				return err
			}
		}
	default:
		return nil
	}
	if _, err := decoder.Token(); err != nil {
		return invalid("Invalid JSON payload received.")
	}
	return nil
}

// anyCase is a name with each letter as the least of those it is in another
// case: names are alike by it where strings.EqualFold, which the decoder
// finds a field by, says so.
func anyCase(name string) string {
	return strings.Map(func(letter rune) rune {
		least := letter
		for next := unicode.SimpleFold(letter); next != letter; next = unicode.SimpleFold(next) {
			least = min(least, next)
		}
		return least
	}, name)
}

// peekSent is what a request's JSON body sends, which stays to be read.
func peekSent(request *http.Request) (sentBody, error) {
	if request.Body == nil || request.Body == http.NoBody {
		return sentBody{}, nil
	}
	read, err := io.ReadAll(io.LimitReader(request.Body, bodyMost+1))
	request.Body = struct {
		io.Reader
		io.Closer
	}{io.MultiReader(bytes.NewReader(read), request.Body), request.Body}
	if err != nil {
		return nil, invalid("Invalid JSON payload received.")
	}
	if len(read) > bodyMost {
		return nil, errBodyTooLarge
	}
	return readSent(read)
}

// unjudged refuses a request whose body can't be read to ask about it: here,
// with no one asked, for its route may read it all the same.
func unjudged(err error) error {
	refused := new(apiError)
	if !errors.As(err, &refused) {
		return err
	}
	return account.AppRefusal{Status: refused.status, Body: errorBody(refused.status, refused.reason, refused.message)}
}
