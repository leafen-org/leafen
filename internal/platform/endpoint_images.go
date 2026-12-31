package platform

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// An endpoint with "images": "anywhere": the images it answers show on other
// websites too, once an administrator opened it — a badge on someone's blog —,
// where a browser shows no other endpoint's. A website many people look at asks
// for its image as often, so an answer whose app says how long it stays good is
// held for that long, up to imageHeldFor, and given again with no run of the
// app. Held is what the run answered, not the bytes: an image that is one of
// the app's files still goes by the drive, which looks each time whether it may.

// imagesAnywhere is the one value of an endpoint's images.
const imagesAnywhere = "anywhere"

const (
	// imageHeldFor is the longest an answer is given again, whatever its app says.
	imageHeldFor = time.Minute
	// An app's answers held are at most so many, and so many bytes together.
	imagesHeld     = 200
	imageHeldBytes = 8 << 20
)

const crossOriginResource = "Cross-Origin-Resource-Policy"

// imagesOut sends the answers of an endpoint whose images show anywhere.
type imagesOut struct {
	http.ResponseWriter
	// held is where the app's answers are held, and asked what this request
	// asks (imageAsked).
	held         *imageAnswers
	appID, asked string
	// given is what it asked of an answer held that goes out for it.
	given string
	// output is what the app's run answered, to be held for so long once it
	// goes out as an image.
	output []byte
	so     time.Duration
	begun  bool
	// drew tells those waiting for what this request draws that it is there, or
	// won't be (answered); nil for one no one waits for.
	drew func()
}

// answered is heldAnswer once whoever draws the same just now is done. A
// website's many people ask at once as an image's time ends, and one answer
// serves them all: in the app's line, which is short, most would be turned
// away. With no one drawing it this request does, until drawn. Those who
// waited for an answer that isn't held go on to the line, later by that one run.
func (sent *imagesOut) answered(ctx context.Context) []byte {
	output := sent.heldAnswer()
	if output != nil || sent == nil || sent.asked == "" {
		return output
	}
	another, drew := sent.held.draws(sent.appID + "\n" + sent.asked)
	if another == nil {
		sent.drew = drew
		return nil
	}
	select {
	case <-another:
	case <-ctx.Done():
	case <-time.After(endpointGateWait):
	}
	return sent.heldAnswer()
}

// drawn has whoever waits for what this request draws go on.
func (sent *imagesOut) drawn() {
	if sent != nil && sent.drew != nil {
		sent.drew()
	}
}

// heldAnswer is what an app's run answered the same a moment ago, nil for
// nothing: whoever keeps it on is told how old it is.
func (sent *imagesOut) heldAnswer() []byte {
	if sent == nil || sent.asked == "" {
		return nil
	}
	now := appNow()
	answer := sent.held.of(sent.appID, sent.asked, now)
	if answer == nil {
		return nil
	}
	sent.asked, sent.given = "", sent.asked
	sent.Header().Set("Age", strconv.Itoa(int(now.Sub(answer.since)/time.Second)))
	return answer.output
}

// mayHold says what a run answered, and by which headers.
func (sent *imagesOut) mayHold(output []byte, headers map[string]string) {
	if sent != nil && sent.asked != "" {
		sent.output, sent.so = output, answerHeldFor(headers)
	}
}

func (sent *imagesOut) Unwrap() http.ResponseWriter { return sent.ResponseWriter }

func (sent *imagesOut) WriteHeader(status int) {
	if !sent.begun && status >= http.StatusOK {
		sent.begun = true
		header, holds := sent.Header(), false
		switch {
		case status == http.StatusOK && strings.HasPrefix(strings.ToLower(header.Get("Content-Type")), "image/"):
			header.Set(crossOriginResource, "cross-origin")
			holds = true
		case status == http.StatusNotModified:
			// A browser lays these headers over those of the image it has: with none said, that image keeps its own.
			header.Del(crossOriginResource)
			holds = true
		case sent.given != "":
			// The file it names is gone, say: the app is asked again next time.
			sent.held.drop(sent.appID, sent.given)
		}
		if now := appNow(); holds && sent.so > 0 {
			sent.held.hold(sent.appID, imageAnswer{asked: sent.asked, output: sent.output, since: now, until: now.Add(sent.so)})
		}
		sent.drawn()
	}
	sent.ResponseWriter.WriteHeader(status)
}

func (sent *imagesOut) Write(part []byte) (int, error) {
	if !sent.begun {
		sent.WriteHeader(http.StatusOK)
	}
	return sent.ResponseWriter.Write(part)
}

// imageAsked names what a request asks of an endpoint whose images show
// anywhere, for its answer to be given again to whoever asks the same; "" for
// one that is answered to its caller alone: one that says who it is, wants a
// part, or isn't a plain reading. Its whole address counts, and the address the
// app is told is its own (endpointOrigin), and what the caller has already, by
// which an app says that it hasn't changed.
func imageAsked(app *installed, endpoint endpointPart, request *http.Request, origin string) string {
	if endpoint.Images != imagesAnywhere || request.Method != http.MethodGet || request.ContentLength != 0 ||
		request.Header.Get("Authorization") != "" || request.Header.Get("Range") != "" {
		return ""
	}
	return strings.Join([]string{app.digest, endpoint.Key, origin, request.URL.EscapedPath(), request.URL.RawQuery,
		request.Header.Get("If-None-Match"), request.Header.Get("If-Modified-Since")}, "\n")
}

// answerHeldFor is how long an answer may be given again by its own headers:
// for as long as Cache-Control says anyone may keep it, and not at all where
// that says no such thing, or Vary that it is another for another caller.
func answerHeldFor(headers map[string]string) time.Duration {
	said := map[string]string{}
	for name, value := range headers {
		switch strings.ToLower(name) {
		case "vary":
			if strings.TrimSpace(value) != "" {
				return 0
			}
		case "cache-control":
			for _, each := range strings.Split(strings.ToLower(value), ",") {
				directive, given, _ := strings.Cut(each, "=")
				said[strings.TrimSpace(directive)] = strings.Trim(strings.TrimSpace(given), `"`)
			}
		}
	}
	for _, own := range []string{"private", "no-store", "no-cache"} {
		if _, is := said[own]; is {
			return 0
		}
	}
	// What a keeper for many goes by comes before what a browser does.
	given, is := said["s-maxage"]
	if !is {
		given = said["max-age"]
	}
	seconds, err := strconv.ParseUint(given, 10, 31)
	if err != nil {
		return 0
	}
	return min(time.Duration(seconds)*time.Second, imageHeldFor)
}

// imageAnswer is what an app's run answered an endpoint's request, held from
// since until until.
type imageAnswer struct {
	asked        string
	output       []byte
	since, until time.Time
}

// imageAnswers holds the apps' answers, each app's by its ID, the oldest first.
type imageAnswers struct {
	mu   sync.Mutex
	apps map[string][]imageAnswer
	// drawing is what is being drawn now, each closed once it is.
	drawing map[string]chan struct{}
}

// draws is what another request draws by that name now, or nil with what says
// that this one, which draws it from here on, is done.
func (held *imageAnswers) draws(name string) (another <-chan struct{}, drew func()) {
	held.mu.Lock()
	defer held.mu.Unlock()
	if under := held.drawing[name]; under != nil {
		return under, nil
	}
	if held.drawing == nil {
		held.drawing = map[string]chan struct{}{}
	}
	mine := make(chan struct{})
	held.drawing[name] = mine
	return nil, sync.OnceFunc(func() {
		held.mu.Lock()
		defer held.mu.Unlock()
		delete(held.drawing, name)
		close(mine)
	})
}

// of is the answer held for what was asked, nil for none.
func (held *imageAnswers) of(appID, asked string, now time.Time) *imageAnswer {
	if asked == "" {
		return nil
	}
	held.mu.Lock()
	defer held.mu.Unlock()
	at := slices.IndexFunc(held.apps[appID], func(each imageAnswer) bool { return each.asked == asked && now.Before(each.until) })
	if at < 0 {
		return nil
	}
	answer := held.apps[appID][at]
	return &answer
}

// hold keeps an answer, and drops the app's oldest past what it may have held.
func (held *imageAnswers) hold(appID string, answer imageAnswer) {
	if len(answer.asked)+len(answer.output) > imageHeldBytes {
		return
	}
	held.mu.Lock()
	defer held.mu.Unlock()
	if held.apps == nil {
		held.apps = map[string][]imageAnswer{}
	}
	kept := append(slices.DeleteFunc(held.apps[appID], func(each imageAnswer) bool { return each.asked == answer.asked }), answer)
	size, from := 0, len(kept)
	for from > 0 && len(kept)-from < imagesHeld && size+len(kept[from-1].asked)+len(kept[from-1].output) <= imageHeldBytes {
		from--
		size += len(kept[from].asked) + len(kept[from].output)
	}
	held.apps[appID] = slices.Delete(kept, 0, from)
	time.AfterFunc(imageHeldFor, held.dropOld)
}

// drop lets go of the answer held for what was asked.
func (held *imageAnswers) drop(appID, asked string) {
	held.mu.Lock()
	defer held.mu.Unlock()
	held.apps[appID] = slices.DeleteFunc(held.apps[appID], func(each imageAnswer) bool { return each.asked == asked })
}

// dropOld drops every answer past its time.
func (held *imageAnswers) dropOld() {
	held.mu.Lock()
	defer held.mu.Unlock()
	now := appNow()
	for appID, answers := range held.apps {
		if answers = slices.DeleteFunc(answers, func(each imageAnswer) bool { return !now.Before(each.until) }); len(answers) == 0 {
			delete(held.apps, appID)
			continue
		}
		held.apps[appID] = answers
	}
}

// checkImages says why an endpoint can't have the images it asks for.
func (endpoint endpointPart) checkImages() string {
	switch {
	case endpoint.Images == "":
		return ""
	case endpoint.Images != imagesAnywhere:
		return `images may only be "` + imagesAnywhere + `"`
	case !endpoint.Public:
		return "shows its images anywhere only as a public endpoint (public)"
	}
	return ""
}
