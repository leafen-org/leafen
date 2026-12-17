package app

import (
	"bufio"
	"io"
	"maps"
	"net"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

// A body that says no length — sent in chunks — can't be refused before
// it is read: it is read under its route's limit, whose reader fails as
// the body grows past it, and a route answers that failure as it answers
// any body it can't read — a body that doesn't read, a failed upload, a
// request that failed — naming no limit. So once its body has run past
// the limit, what the route answers is held back, and the limit's own
// refusal goes in its place: the same status, code and words as for a
// body whose length says it is too long, in the form of the place it came
// to. An answer the route had begun to send before goes as it is.

// answerBodyOverrun runs next on a request whose body says no length,
// watching it as it is read under the limit of most bytes next puts on it;
// if it runs past them before anything of the answer is sent, refuse
// answers in the route's place. A body that says its length can't run past
// it, and is handed to next as it is.
func answerBodyOverrun(event *core.RequestEvent, most int64, refuse, next func(*core.RequestEvent) error) error {
	request := event.Request
	if request.ContentLength >= 0 || request.Body == nil || request.Body == http.NoBody {
		return next(event)
	}
	watch := &bodyOverrunWatch{ReadCloser: request.Body, most: most}
	request.Body = watch
	answer := &bodyOverrunAnswer{ResponseWriter: event.Response, watch: watch, header: event.Response.Header().Clone()}
	event.Response = answer
	err := next(event)
	event.Response = answer.ResponseWriter
	if !answer.holds() {
		return err
	}
	// The route's headers, and what it said of the body's fields and why,
	// went with its answer.
	header := event.Response.Header()
	clear(header)
	maps.Copy(header, answer.header)
	event.Set(apiErrorNamedKey, nil)
	event.Set(apiErrorBecauseKey, nil)
	return refuse(event)
}

// bodyOverrunWatch is a request's body under a limit's reader, noting when
// more of it came than the limit takes: the reader asks for one byte past
// the limit to know.
type bodyOverrunWatch struct {
	io.ReadCloser
	most, read int64
	over       bool
}

func (watch *bodyOverrunWatch) Read(data []byte) (int, error) {
	count, err := watch.ReadCloser.Read(data)
	watch.read += int64(count)
	if watch.read > watch.most {
		watch.over = true
	}
	return count, err
}

// Reread lets the router's body be read again, as it does, counted from
// its start again; once past the limit, it stays so.
func (watch *bodyOverrunWatch) Reread() {
	if rereader, rereads := watch.ReadCloser.(router.Rereader); rereads {
		rereader.Reread()
		watch.read = 0
	}
}

// bodyOverrunAnswer holds back the answer a route makes once its body ran
// past its limit, when nothing of the answer was sent before.
type bodyOverrunAnswer struct {
	http.ResponseWriter
	watch *bodyOverrunWatch
	// header is the answer's headers as they were before the route.
	header http.Header
	sent   bool
	held   bool
}

// holds says whether the route's answer is held back.
func (w *bodyOverrunAnswer) holds() bool {
	return !w.sent && w.watch.over
}

func (w *bodyOverrunAnswer) WriteHeader(status int) {
	if w.holds() {
		w.held = true
		return
	}
	if status >= http.StatusOK {
		w.sent = true
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *bodyOverrunAnswer) Write(data []byte) (int, error) {
	if w.holds() {
		w.held = true
		return len(data), nil
	}
	w.sent = true
	return w.ResponseWriter.Write(data)
}

func (w *bodyOverrunAnswer) Flush() {
	_ = w.FlushError()
}

func (w *bodyOverrunAnswer) FlushError() error {
	if w.holds() {
		return nil
	}
	err := http.NewResponseController(w.ResponseWriter).Flush()
	if err == nil {
		w.sent = true
	}
	return err
}

func (w *bodyOverrunAnswer) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, readWriter, err := http.NewResponseController(w.ResponseWriter).Hijack()
	if err == nil {
		w.sent = true
	}
	return conn, readWriter, err
}

func (w *bodyOverrunAnswer) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// Written says the route answered, held back or sent.
func (w *bodyOverrunAnswer) Written() bool {
	return w.sent || w.held
}

// Status is the status that goes: the refusal's while the route's answer
// is held back, otherwise as the writers under it read it.
func (w *bodyOverrunAnswer) Status() int {
	if w.holds() {
		return http.StatusRequestEntityTooLarge
	}
	for writer := w.ResponseWriter; writer != nil; {
		if tracker, tracks := writer.(router.StatusTracker); tracks {
			return tracker.Status()
		}
		unwrapper, unwraps := writer.(router.RWUnwrapper)
		if !unwraps {
			break
		}
		writer = unwrapper.Unwrap()
	}
	return 0
}
