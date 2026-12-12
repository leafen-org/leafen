package app

import (
	"bytes"
	"encoding/json"
	"mime"
	"net/http"
	"strings"
	"sync"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
)

// An agent's call names an object by the ID it was given — an MCP tool's or
// the Notion-compatible API's, which the native API takes
// (native_api_id_aliases.go) — and its answer names that object by the same
// ID (2026-12-09: a database's settings read by the IDs notion-fetch gave
// answered with dataSourceId and pageId the agent had never seen, and a
// refusal named the data source by Leafen's own ID). Each ID a request's
// path, query or body gave in another form is kept beside the one it named,
// and the JSON answer to an agent's key gives it back as sent wherever it
// stands as a whole string value — a refusal within its words too, so its
// message and its target name what it didn't find the same way, as sent
// (2026-12-09: a copy under a page that isn't there, named without its
// dashes, said the ID with them in its message and without in its target);
// the person's screen, which names its objects by their own IDs, reads them
// so. Answers that aren't JSON pass as they come.

const nativeIDsSentKey = "leafenNativeIDsSent"

// nativeIDsSent are the IDs a request gave in another form: the object's
// own ID, and the form sent. A body read as it streams adds them as it is
// read, so it is shared and locked.
type nativeIDsSent struct {
	sync.Mutex
	byOwn map[string]string
}

// keepNativeIDSent keeps that a request gave own as sent.
func keepNativeIDSent(event *core.RequestEvent, own, sent string) {
	if own == sent || own == "" || sent == "" {
		return
	}
	kept, _ := event.Get(nativeIDsSentKey).(*nativeIDsSent)
	if kept == nil {
		kept = &nativeIDsSent{byOwn: map[string]string{}}
		event.Set(nativeIDsSentKey, kept)
	}
	kept.Lock()
	defer kept.Unlock()
	if _, given := kept.byOwn[own]; !given {
		kept.byOwn[own] = sent
	}
}

// nativeIDsSentOf are a request's IDs given in another form, none if none.
func nativeIDsSentOf(event *core.RequestEvent) map[string]string {
	kept, _ := event.Get(nativeIDsSentKey).(*nativeIDsSent)
	if kept == nil {
		return nil
	}
	kept.Lock()
	defer kept.Unlock()
	if len(kept.byOwn) == 0 {
		return nil
	}
	copied := make(map[string]string, len(kept.byOwn))
	for own, sent := range kept.byOwn {
		copied[own] = sent
	}
	return copied
}

// registerNativeIDAnswers gives an agent's answers its IDs as sent, inside
// the answer's compression (response_compression.go), so it reads the
// answer as written.
func registerNativeIDAnswers(event *core.ServeEvent) {
	event.Router.Bind(&hook.Handler[*core.RequestEvent]{
		Id: "leafenNativeIDAnswers", Priority: 10, Func: answerNativeIDsAsSent,
	})
}

func answerNativeIDsAsSent(event *core.RequestEvent) error {
	if !strings.HasPrefix(event.Request.URL.Path, apiRoot+"/") || !apiErrorAgentRequest(event) {
		return event.Next()
	}
	writer := &nativeIDAnswerWriter{ResponseWriter: event.Response, event: event}
	event.Response = writer
	err := event.Next()
	event.Response = writer.ResponseWriter
	writer.finish()
	return err
}

// nativeIDAnswerWriter holds a JSON answer while its request gave IDs in
// another form, and writes any other as it comes.
type nativeIDAnswerWriter struct {
	http.ResponseWriter
	event     *core.RequestEvent
	sent      map[string]string
	decided   bool
	buffering bool
	status    int
	body      bytes.Buffer
}

func (writer *nativeIDAnswerWriter) decide() {
	if writer.decided {
		return
	}
	writer.decided = true
	media, _, _ := mime.ParseMediaType(writer.Header().Get("Content-Type"))
	if writer.Header().Get("Content-Encoding") != "" || media != "application/json" && !strings.HasSuffix(media, "+json") {
		return
	}
	writer.sent = nativeIDsSentOf(writer.event)
	writer.buffering = len(writer.sent) > 0
}

func (writer *nativeIDAnswerWriter) WriteHeader(status int) {
	writer.decide()
	if !writer.buffering {
		writer.ResponseWriter.WriteHeader(status)
		return
	}
	if writer.status == 0 {
		writer.status = status
	}
}

func (writer *nativeIDAnswerWriter) Write(data []byte) (int, error) {
	if !writer.decided {
		writer.WriteHeader(http.StatusOK)
	}
	if !writer.buffering {
		return writer.ResponseWriter.Write(data)
	}
	return writer.body.Write(data)
}

func (writer *nativeIDAnswerWriter) Flush() {
	if flusher, ok := writer.ResponseWriter.(http.Flusher); ok && !writer.buffering {
		flusher.Flush()
	}
}

func (writer *nativeIDAnswerWriter) Unwrap() http.ResponseWriter { return writer.ResponseWriter }

// Status and Written say what the router asks of an answer: the one held,
// or the one written through.
func (writer *nativeIDAnswerWriter) Status() int {
	if writer.buffering {
		return writer.status
	}
	if inner, ok := writer.ResponseWriter.(interface{ Status() int }); ok {
		return inner.Status()
	}
	return 0
}

func (writer *nativeIDAnswerWriter) Written() bool {
	if writer.buffering {
		return writer.status != 0
	}
	if inner, ok := writer.ResponseWriter.(interface{ Written() bool }); ok {
		return inner.Written()
	}
	return writer.decided
}

func (writer *nativeIDAnswerWriter) finish() {
	if !writer.buffering {
		return
	}
	body := writer.body.Bytes()
	refusal := writer.status >= http.StatusBadRequest
	for own, sent := range writer.sent {
		quotedOwn, ownErr := json.Marshal(own)
		quotedSent, sentErr := json.Marshal(sent)
		if ownErr != nil || sentErr != nil {
			continue
		}
		if refusal {
			// Within a refusal's words as well, each escaped as a JSON string holds it.
			quotedOwn, quotedSent = quotedOwn[1:len(quotedOwn)-1], quotedSent[1:len(quotedSent)-1]
		}
		body = bytes.ReplaceAll(body, quotedOwn, quotedSent)
	}
	writer.Header().Del("Content-Length")
	writer.ResponseWriter.WriteHeader(writer.status)
	_, _ = writer.ResponseWriter.Write(body)
}
