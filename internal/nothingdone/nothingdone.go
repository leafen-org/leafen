// Package nothingdone has the server say of a request it refused that it did
// nothing of it, so that whoever asked may ask again by itself: a screen's
// send, save or share goes through once the file it writes is free, and is
// never made twice.
//
// The documents' own refusals say so by their code (LEAFEN_SERVER_BUSY,
// internal/app/api_error_busy.go). A service answers in the form its API is
// known by, which has no word for it — the drive's 500 backendError and the
// messenger's service_unavailable are said of a change that is half made too
// —, so it says it here, in a header any form carries, with 503 and
// Retry-After.
//
// A request that comes to a service is watched (Watch). Whatever does
// something a refusal doesn't take back — a change kept in a service's file,
// the directory's or the documents', something asked of another server, a
// proof of who someone is used up — says so (Did). A write that found its
// file held then fails with what tells whether anything was done before it
// (Held), and who answers the failure says it (Status) — or, in a service
// whose failures are told apart where they are answered, all its answers go by
// a handler that does (Answers). Where nobody watches — work of the server's
// own, a request made inside it — nothing is ever said.
package nothingdone

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"

	"modernc.org/sqlite"
	sqlitecodes "modernc.org/sqlite/lib"
)

const (
	// Header says, on a refusal, that nothing of the request was done.
	Header = "X-Leafen-Nothing-Done"
	// comeAgain is how long to wait before asking again, in seconds, as the
	// server says of its own busy refusals.
	comeAgain = "2"
)

// noted is what is known of one request: whether it did something, and
// whether a write of it found its file held.
type noted struct{ did, met atomic.Bool }

type notedKey struct{}

func of(ctx context.Context) *noted {
	one, _ := ctx.Value(notedKey{}).(*noted)
	return one
}

// Watch is the request with whether it did something noted from here on.
func Watch(request *http.Request) *http.Request {
	return request.WithContext(context.WithValue(request.Context(), notedKey{}, &noted{}))
}

// Did notes that the request a context belongs to did something a refusal
// doesn't take back.
func Did(ctx context.Context) {
	if one := of(ctx); one != nil {
		one.did.Store(true)
	}
}

// held is a write its file wasn't free for.
type held struct {
	error
	request *noted
}

func (one *held) Unwrap() error { return one.error }

// Held is the failure of a write asked for on a context, with whose request it
// was where the file wasn't free for it in time: busy says so, or SQLite does.
// Any other failure, and none, is as it is.
func Held(ctx context.Context, err error, busy bool) error {
	request := of(ctx)
	if err == nil || request == nil || !busy && !sqliteBusy(err) {
		return err
	}
	request.met.Store(true)
	return &held{error: err, request: request}
}

func sqliteBusy(err error) bool {
	var refused *sqlite.Error
	return errors.As(err, &refused) && refused.Code()&0xff == sqlitecodes.SQLITE_BUSY
}

// Tell says on an answer's header that nothing of its request was done, and
// when to ask again, where err is a write its file wasn't free for (Held) and
// nothing was done by now; whoever answers then does it with 503.
func Tell(header http.Header, err error) bool {
	var one *held
	if !errors.As(err, &one) || one.request.did.Load() {
		return false
	}
	Say(header)
	return true
}

// Status is the status a failure is answered with, whatever form the answer
// has: 503 where nothing of the request was done, said on its header (Tell),
// else 500.
func Status(header http.Header, err error) int {
	if Tell(header, err) {
		return http.StatusServiceUnavailable
	}
	return http.StatusInternalServerError
}

// Answers has a service's own failures (500) go out as Status says, of a
// request that found a file held and did nothing.
func Answers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if one := of(request.Context()); one != nil {
			response = &answer{ResponseWriter: response, request: one}
		}
		next.ServeHTTP(response, request)
	})
}

type answer struct {
	http.ResponseWriter
	request *noted
}

func (one *answer) WriteHeader(status int) {
	if status == http.StatusInternalServerError && one.request.met.Load() && !one.request.did.Load() {
		Say(one.Header())
		status = http.StatusServiceUnavailable
	}
	one.ResponseWriter.WriteHeader(status)
}

// Unwrap lets a response controller reach the response beneath.
func (one *answer) Unwrap() http.ResponseWriter { return one.ResponseWriter }

// Say says it of a request refused before anything ran of it.
func Say(header http.Header) {
	header.Set(Header, "1")
	if header.Get("Retry-After") == "" {
		header.Set("Retry-After", comeAgain)
	}
}
