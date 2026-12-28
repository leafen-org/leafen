package app

import (
	"bytes"
	"crypto/sha256"
	"io"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
)

// A browser sends a request again by itself when the connection it kept open
// ends with no answer to it — a server behind a phone's network, a proxy that
// closes what it finds idle —, a POST too: Chrome and Firefox do. The first
// may have been done all the same, so one press made two — two guest links,
// two keys, two invitations by name, two folders in the drive — or made one
// and was told it is already there: an administrator who made an account read
// that its address is taken, and its first link was gone with the answer.
//
// So every write the screens send carries a name for that one sending
// (X-Leafen-Send-Id; nameSending in shared-web/src/signedInRequests.ts), and
// the same write under the same name is answered with what the first was
// told, not done again; while the first is still being done, it waits for
// it. That the first's answer found nobody to hear it changes nothing: it is
// kept all the same.
// This is the one place for it, before every handler, the documents' and the
// services': no route is written for it, and a new one needs nothing.
//
// It stands after the sign-in is checked (validateBrowserSession,
// authenticateUserKey): a sign-in that ended meanwhile is refused as ever,
// and an answer goes only to the very credential, method, address and body
// the first came with. A guest of an app is told so by their visit's secret,
// which its app checks as it does the write; nothing is done for one retold.
// A press made again by the person is another sending, with a name of its
// own, and is done.
//
// The answers are kept in memory and for minutes: a browser sends again at
// once. What the server forgot — it started again, or the answer was too
// large — is done as a request without a name is.

const (
	sendIDHeader = "X-Leafen-Send-Id"
	// How long an answer serves the same sending.
	sendAnswerServes = 5 * time.Minute
	// The longest body told apart by what it holds as well; a longer one, a
	// file's bytes, is by its length.
	sendBodyMaxBytes = 1 << 20
	// The largest answer kept, and all of them together.
	sendAnswerMaxBytes  = 64 << 10
	sendAnswersMaxBytes = 16 << 20
	sendAnswersMax      = 4096
)

// What a call of an app carries, named here for the server without apps too:
// which session its guest is in (app_platform_guest_sessions.go), and the
// person's approval of an action (app_platform_actions.go).
const (
	appGuestHeader    = "X-Leafen-Guest"
	appApprovalHeader = "X-Leafen-Approval"
)

// sendTellingHeaders say what a write is beside its address and body: whose
// it is, how its body reads, and what it was let or asked to do.
var sendTellingHeaders = []string{"Authorization", appGuestHeader, "Content-Type", "Content-Range", "If-Match",
	"Idempotency-Key", userKeyConfirmationHeader, appApprovalHeader, "X-Leafen-Pressed", "X-Leafen-Request-Id"}

type sendKey [sha256.Size]byte

// sendAnswer is what a sending was told, once done is closed; kept says
// whether it is there to be told again.
type sendAnswer struct {
	key    sendKey
	done   chan struct{}
	kept   bool
	status int
	header http.Header
	body   []byte
}

func (answer *sendAnswer) size() int { return len(answer.body) + 512 }

// sendAnswers are a server's sendings under way and lately answered.
type sendAnswers struct {
	mu    sync.Mutex
	byKey map[sendKey]*sendAnswer
	// Those answered, the oldest first, and what they take.
	answered []*sendAnswer
	bytes    int
}

func registerSendsAnsweredOnce(event *core.ServeEvent) {
	answers := &sendAnswers{byKey: map[sendKey]*sendAnswer{}}
	event.Router.BindFunc(answers.answerOnce)
}

// answerOnce does a named write, or answers it as the same sending was.
func (answers *sendAnswers) answerOnce(event *core.RequestEvent) error {
	key, named := sendKeyOf(event)
	if !named {
		return event.Next()
	}
	for {
		answer, first := answers.enter(key)
		if first {
			return answers.do(event, answer)
		}
		// The first is under way or answered: its turn goes to others while it waits.
		select {
		case <-answer.done:
		default:
			context := event.Request.Context()
			if !whileWaiting(event.Request, func() {
				select {
				case <-answer.done:
				case <-context.Done():
				}
			}) {
				return serverBusy(event)
			}
			if err := context.Err(); err != nil {
				return err
			}
		}
		if answer.kept {
			return answer.tell(event)
		}
		// Refused for now, or failed: this one is done as it came.
	}
}

// sendKeyOf is what tells a sending from another, for a write that names its
// own, of someone signed in or of an app's guest. Two of one name are the same sending only
// where all else of them is the same too, so a client that names two alike
// has both done.
func sendKeyOf(event *core.RequestEvent) (sendKey, bool) {
	request := event.Request
	name := request.Header.Get(sendIDHeader)
	guest := event.Auth == nil && request.Header.Get(appGuestHeader) != ""
	if !validSendID(name) || !guest && (request.Header.Get("Authorization") == "" || !signInCheckedHere(event)) || requestReads(request) {
		return sendKey{}, false
	}
	hash := sha256.New()
	for _, part := range []string{name, request.Method, request.URL.RequestURI(), strconv.FormatInt(request.ContentLength, 10)} {
		hash.Write([]byte(part))
		hash.Write([]byte{0})
	}
	for _, header := range sendTellingHeaders {
		hash.Write([]byte(strings.Join(request.Header.Values(header), "\x01")))
		hash.Write([]byte{0})
	}
	if request.ContentLength > 0 && request.ContentLength <= sendBodyMaxBytes {
		body, err := io.ReadAll(request.Body)
		// The handler reads it from its start, as often as the router's own
		// lets it; one whose reading failed fails there as it did here.
		again := io.Reader(bytes.NewReader(body))
		if err != nil {
			again = io.MultiReader(again, failedReader{err})
		}
		request.Body = &router.RereadableReadCloser{ReadCloser: readAgain{Reader: again, Closer: request.Body}}
		if err != nil {
			return sendKey{}, false
		}
		hash.Write(body)
	}
	return sendKey(hash.Sum(nil)), true
}

// readAgain is a body read already, given anew and closed as itself.
type readAgain struct {
	io.Reader
	io.Closer
}

// failedReader fails as a body's reading did.
type failedReader struct{ err error }

func (failed failedReader) Read([]byte) (int, error) { return 0, failed.err }

// validSendID is whether a name is one a screen gives: a UUID, or as long
// and plain, so none names two sendings by chance.
func validSendID(name string) bool {
	return len(name) >= 32 && len(name) <= 64 && strings.IndexFunc(name, func(r rune) bool {
		return r != '-' && (r < '0' || r > '9') && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z')
	}) < 0
}

// enter finds the sending, or begins it: first says it is this one's to do.
func (answers *sendAnswers) enter(key sendKey) (answer *sendAnswer, first bool) {
	answers.mu.Lock()
	defer answers.mu.Unlock()
	if answer := answers.byKey[key]; answer != nil {
		return answer, false
	}
	answer = &sendAnswer{key: key, done: make(chan struct{})}
	answers.byKey[key] = answer
	return answer, true
}

// do has the write done, and keeps what it was told.
func (answers *sendAnswers) do(event *core.RequestEvent, answer *sendAnswer) error {
	came := event.Response
	told := &sendRecorder{ResponseWriter: came, before: came.Header().Clone()}
	event.Response = told
	ended := false
	defer func() {
		event.Response = came
		answers.finish(answer, told, ended)
	}()
	err := event.Next()
	ended = err == nil
	return err
}

// finish keeps an answer to be told again, or lets the sending be done anew,
// and has whoever waits for it go on.
func (answers *sendAnswers) finish(answer *sendAnswer, told *sendRecorder, ended bool) {
	answers.mu.Lock()
	defer answers.mu.Unlock()
	if ended && told.whole() && sendAnswerStands(told.status) {
		answer.kept, answer.status, answer.header, answer.body = true, told.status, told.header, told.body.Bytes()
		answers.answered = append(answers.answered, answer)
		answers.bytes += answer.size()
		for len(answers.answered) > sendAnswersMax || answers.bytes > sendAnswersMaxBytes {
			answers.forget(answers.answered[0])
		}
		// An answer may hold a key shown once: it goes on time, not at the next request.
		time.AfterFunc(sendAnswerServes, func() {
			answers.mu.Lock()
			defer answers.mu.Unlock()
			answers.forget(answer)
		})
	} else {
		delete(answers.byKey, answer.key)
	}
	close(answer.done)
}

// forget drops an answered sending; the caller holds the lock.
func (answers *sendAnswers) forget(answer *sendAnswer) {
	at := slices.Index(answers.answered, answer)
	if at < 0 {
		return
	}
	answers.answered = slices.Delete(answers.answered, at, at+1)
	answers.bytes -= answer.size()
	delete(answers.byKey, answer.key)
}

// sendAnswerStands is whether an answer is what came of the write, done or
// refused: not one that asks for it again — the server is busy or failed, a
// limit, a sign-in to renew — or that its client left before it was done
// (499), which the same sending then has done.
func sendAnswerStands(status int) bool {
	switch status {
	case http.StatusUnauthorized, http.StatusRequestTimeout, http.StatusTooEarly, http.StatusTooManyRequests, statusClientClosedRequest:
		return false
	}
	return status >= http.StatusOK && status < http.StatusInternalServerError
}

// tell answers a sending as the first was, its body, if it wasn't read,
// read to its end first: a browser still sending it wouldn't hear.
func (answer *sendAnswer) tell(event *core.RequestEvent) error {
	if _, err := io.Copy(io.Discard, event.Request.Body); err != nil {
		return err
	}
	maps.Copy(event.Response.Header(), answer.header.Clone())
	event.Response.WriteHeader(answer.status)
	_, err := event.Response.Write(answer.body)
	return err
}

// sendRecorder keeps an answer beside sending it, until it is too large or
// goes out in parts as it is made (a stream), which isn't kept.
type sendRecorder struct {
	http.ResponseWriter
	// The headers set before the write was begun, each request's own.
	before http.Header
	status int
	header http.Header
	body   bytes.Buffer
	passed bool
}

// whole is whether all of an answer was kept.
func (told *sendRecorder) whole() bool { return told.status != 0 && !told.passed }

// began notes an answer's status and the headers that are its own.
func (told *sendRecorder) began(status int) {
	if told.status != 0 || status < http.StatusOK {
		return
	}
	told.status, told.header = status, http.Header{}
	for name, values := range told.Header() {
		if !slices.Equal(values, told.before[name]) {
			told.header[name] = slices.Clone(values)
		}
	}
}

func (told *sendRecorder) WriteHeader(status int) {
	told.began(status)
	told.ResponseWriter.WriteHeader(status)
}

// Write sends an answer's bytes; that they reach nobody is no failure of a
// write done, while they are kept to be told again.
func (told *sendRecorder) Write(data []byte) (int, error) {
	told.began(http.StatusOK)
	if !told.passed && told.body.Len()+len(data) > sendAnswerMaxBytes {
		told.pass()
	}
	if told.passed {
		return told.ResponseWriter.Write(data)
	}
	told.body.Write(data)
	_, _ = told.ResponseWriter.Write(data)
	return len(data), nil
}

// pass lets an answer go by unkept from here on.
func (told *sendRecorder) pass() { told.passed, told.body = true, bytes.Buffer{} }

// Flush sends what is written so far, as a stream does.
func (told *sendRecorder) Flush() { _ = told.FlushError() }

func (told *sendRecorder) FlushError() error {
	told.pass()
	return http.NewResponseController(told.ResponseWriter).Flush()
}

func (told *sendRecorder) Unwrap() http.ResponseWriter { return told.ResponseWriter }
