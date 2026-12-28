package outbound

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// A call that carries a file: what it sends is one, larger than a request's
// body may be, or what it is answered goes into one as it comes, rather than
// into the answer. Everything else of it is as any call's — where it goes, what
// it carries in its headers, the data rules, its record —, and the app's
// secrets are masked in a file as they are in an answer.
const (
	LargeBytes   = 50 << 20
	LargeTimeout = time.Minute
)

// Large is what such a call carries.
type Large struct {
	// Body goes in place of the request's, nil for a call that sends none.
	Body []byte
	// Into takes the body of an answer that went well (2xx), nil for a call
	// whose answer comes back as any does: kind is the type it says it is, and
	// size its length, below zero where it doesn't say. An answer that didn't
	// go well comes back as any does.
	Into func(kind string, size int64, body io.Reader) error
}

func (call Call) bounds() (bytes int, lasts time.Duration) {
	if call.Large == nil {
		return MaxRequestBytes, Timeout
	}
	if call.Large.Body == nil {
		return MaxRequestBytes, LargeTimeout
	}
	return LargeBytes, LargeTimeout
}

// answer is the call's answer from the address it came to, its body gone into a
// file where the call has one for it.
func (call Call) answer(response *http.Response, from *url.URL, masked map[string]string, record *Record) (Response, error) {
	answered, failed := Response{}, error(nil)
	if call.Large == nil || call.Large.Into == nil || response.StatusCode < 200 || response.StatusCode > 299 {
		answered, failed = answer(response, masked, record, call.Errors.Failed)
	} else {
		answered, failed = call.answerInto(response, masked, record)
	}
	if failed != nil {
		return Response{}, failed
	}
	answered.URL = answeredAt(from, masked)
	if response.TLS != nil && len(response.TLS.PeerCertificates) > 0 {
		answered.CertificateUntil = response.TLS.PeerCertificates[0].NotAfter.UTC().Format(time.RFC3339)
	}
	return answered, nil
}

// answerInto is an answer whose body goes into the call's file.
func (call Call) answerInto(response *http.Response, masked map[string]string, record *Record) (Response, error) {
	failed := call.Errors.Failed
	record.Status, record.Outcome = response.StatusCode, "failed"
	tooLarge := func() (Response, error) {
		return Response{}, refuse(failed, WhySize, "the answer is larger than %d bytes", LargeBytes)
	}
	if response.ContentLength > LargeBytes {
		return tooLarge()
	}
	came := &countedAnswer{from: response.Body}
	size := response.ContentLength
	if masks(masked) {
		size = -1 // what is masked is of another length
	}
	if err := call.Large.Into(response.Header.Get("Content-Type"), size, maskedReader(came, masked)); err != nil {
		record.ResponseBytes = int(came.read)
		switch {
		case errors.Is(came.broke, errAnswerLong):
			return tooLarge()
		case came.broke != nil:
			return Response{}, caused((&way{}).cause(came.broke), refuse(failed, WhyFailed, "the answer broke off"))
		}
		return Response{}, err
	}
	record.ResponseBytes, record.Outcome = int(came.read), "ok"
	return Response{Status: response.StatusCode, Headers: maskedHeaders(response.Header, masked)}, nil
}

var errAnswerLong = errors.New("the answer is longer than one that goes into a file may be")

// countedAnswer reads an answer's body up to LargeBytes, and keeps why it
// broke off, told apart from what its reader did with it.
type countedAnswer struct {
	from  io.Reader
	read  int64
	broke error
}

func (came *countedAnswer) Read(into []byte) (int, error) {
	if came.broke != nil {
		return 0, came.broke
	}
	read, err := came.from.Read(into)
	came.read += int64(read)
	if came.read > LargeBytes {
		err = errAnswerLong
	}
	if err != nil && err != io.EOF {
		came.broke = err
		return 0, err
	}
	return read, err
}

// maskedHeaders are an answer's headers as an app is told them. A redirect
// answered as it is names an address, which writes a value as addresses do.
func maskedHeaders(given http.Header, masked map[string]string) map[string]string {
	mask, headers := Masker(masked), map[string]string{}
	for name, values := range given {
		lower := strings.ToLower(name)
		if droppedHeaders[lower] {
			continue
		}
		headers[lower] = toldAddress(string(mask([]byte(strings.Join(values, ", ")))), masked)
	}
	return headers
}

// maskedRead is how much maskedReader reads at a time.
const maskedRead = 64 << 10

func masks(values map[string]string) bool { return longestMasked(values) > 0 }

// longestMasked is how long the longest of the values Masker hides is.
func longestMasked(values map[string]string) int {
	longest := 0
	for _, value := range values {
		if len(value) >= 4 {
			longest = max(longest, len(value))
		}
	}
	return longest
}

// maskedReader is a body as Masker leaves it, read as it comes: a value split
// between two reads is found as one that isn't.
func maskedReader(from io.Reader, values map[string]string) io.Reader {
	longest := longestMasked(values)
	if longest == 0 {
		return from
	}
	return &masking{from: from, mask: Masker(values), kept: longest - 1}
}

type masking struct {
	from io.Reader
	mask func([]byte) []byte
	// held is what was read and not given yet, given the first bytes of it that
	// may be; the last kept bytes wait, as a value may begin among them.
	held        []byte
	given, kept int
	end         error
}

func (one *masking) Read(into []byte) (int, error) {
	for one.given == 0 {
		if one.end != nil {
			return 0, one.end
		}
		part := make([]byte, maskedRead)
		read, err := one.from.Read(part)
		one.held, one.end = one.mask(append(one.held, part[:read]...)), err
		if one.given = len(one.held) - one.kept; err != nil {
			one.given = len(one.held)
		}
		one.given = max(one.given, 0)
	}
	read := copy(into, one.held[:one.given])
	one.held, one.given = one.held[read:], one.given-read
	return read, nil
}
