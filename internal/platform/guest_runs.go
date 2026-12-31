package platform

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/outbound"
)

// What someone with no account has an app do: POST
// /a/<slug>/_/guest/actions/<action>, by their visit's session (guests.go). An
// action runs only where the manifest names it (guests.actions), and one it
// doesn't open to anyone with the address (byAddress) only for who came by a
// link of the app's own. It runs as a guest's (who_runs.go): none of the
// server's services, other apps or the internet is in its reach.
//
// Anyone may call these, so what they take is bounded four ways. A visit runs
// an action so many times a minute (perMinute), and all the visits from one
// place ten times that; where the server can't tell places apart, everyone
// there ten times that again (countedGuest). Only so many of an app's guests'
// runs, and of the server's, wait at a time: past that the next hears at once
// that it is busy. And they wait in a line of their own (later_line.go), one of
// an app's at a time, so however many come, none stands before the app's people.

const (
	// guestPlaceTimes is how many times one visit's number all the visits from one place have together.
	guestPlaceTimes = 10
	// maxGuestInput bounds what a guest's screen sends an action.
	maxGuestInput = 64 << 10
	// How many of the guests' runs go or wait at a time: of one visit, of one
	// place, of one app and of them all.
	guestRunsOfVisit = 4
	guestRunsOfPlace = 20
	guestRunsOfApp   = 40
	guestRunsMost    = 200
	// pressedHeader says the guest pressed or typed something in the page the
	// app's screen is in, since it opened (platform-web/src/guestActions.ts).
	pressedHeader = "X-Leafen-Pressed"
	// maxSameKept is how large the answers kept for the same question are together, and maxSameAnswer one of them.
	maxSameKept   = 16 << 20
	maxSameAnswer = 1 << 20
)

// guestActs counts the guests' runs by the minute.
var guestActs = outbound.NewGate()

// guestAction runs an action for someone with no account, and answers what it answered.
func (service *Service) guestAction(response http.ResponseWriter, request *http.Request) {
	app, visit, ok := service.guestHere(response, request)
	if !ok {
		return
	}
	act, given := app.manifest.guestAction(request.PathValue("action"))
	switch {
	case len(partOf(app.whole.Guests).Actions) == 0:
		// An app from before guests ran any says it as it did.
		refuse(response, http.StatusForbidden, "guest_refused", "A guest reaches only the link's room.")
		return
	case !given:
		refuse(response, http.StatusForbidden, reasonGuests, "The app gives this to no one without an account.")
		return
	case !act.ByAddress && visit.ownLink() == "":
		refuse(response, http.StatusForbidden, "guest_link_needed", "The app gives this only to who came by a link it made them.")
		return
	case !app.manifest.actionReads(act.Action) && request.Header.Get(pressedHeader) == "":
		// What opens a link by itself, as a mail program looking what is there does, changes nothing.
		refuse(response, http.StatusForbidden, "not_pressed", "This changes something: it runs once the person pressed or typed something in the app.")
		return
	case app.data == nil:
		refuse(response, http.StatusServiceUnavailable, reasonFailed, "The app's data can't be used now.")
		return
	}
	body, err := io.ReadAll(io.LimitReader(request.Body, maxGuestInput+1))
	if err != nil || len(body) > maxGuestInput {
		refuse(response, http.StatusRequestEntityTooLarge, "input_too_large", fmt.Sprintf("What a guest sends an action is at most %d KB.", maxGuestInput>>10))
		return
	}
	input, err := actionInput(bytes.NewReader(body))
	if err != nil {
		refuse(response, http.StatusBadRequest, "input_invalid", "An action takes JSON.")
		return
	}
	if !service.countsAct(request, app, visit, act) {
		response.Header().Set("Retry-After", "60")
		refuse(response, http.StatusTooManyRequests, reasonTooMany, "Too many tries; wait a minute.")
		return
	}
	run := performance{app: app, action: act.Action, by: byGuest, guest: visit.told(), guests: true, reaches: act.Reaches, line: guestRun, wait: appCallWait,
		told: map[string]any{"input": input, "language": service.languageOf(request)}, made: request}
	output, err := []byte(nil), error(nil)
	if act.Same > 0 {
		run.guest = nil
		output, err = service.guestSame.ask(request.Context(), sameKey(app, run, input), time.Duration(act.Same)*time.Second, func(ctx context.Context) ([]byte, error) {
			return service.performGuest(ctx, request, visit, run)
		})
	} else {
		output, err = service.performGuest(request.Context(), request, visit, run)
	}
	if err != nil {
		status, code, message := guestRefusal(err)
		if status == http.StatusServiceUnavailable {
			response.Header().Set("Retry-After", service.guestsLater("app\x00"+app.manifest.ID))
		}
		refuse(response, status, code, message)
		return
	}
	if !json.Valid(output) {
		output, _ = json.Marshal(string(output))
	}
	answer(response, map[string]any{"ok": true, "output": json.RawMessage(output)})
}

// countsAct counts a run against its visit's minute and its place's, false once one is full.
func (service *Service) countsAct(request *http.Request, app *installed, visit guestVisit, act guestAction) bool {
	most := act.PerMinute
	if most == 0 {
		most = guestActionsPerMinute
	}
	count := func(kind, key string, most int) bool {
		release, refused := guestActs.Admit(kind+"\x00"+app.manifest.ID+"\x00"+act.Action, key, outbound.GateLimits{PerMinute: most, Concurrent: 1 << 20}, appNow(), new(uint64))
		if refused != 0 {
			return false
		}
		release()
		return true
	}
	if !count("visit", visit.guest, most) {
		return false
	}
	for _, each := range service.countedGuest(request) {
		if !count("place", each.Key, most*guestPlaceTimes*max(each.Times, 1)) {
			return false
		}
	}
	return true
}

// performGuest runs a guest's action once there is room for it among the
// guests' that go or wait.
func (service *Service) performGuest(ctx context.Context, request *http.Request, visit guestVisit, run performance) ([]byte, error) {
	app := run.app.manifest.ID
	most := map[string]int{"": guestRunsMost, "app\x00" + app: guestRunsOfApp, "visit\x00" + visit.guest: guestRunsOfVisit}
	for _, each := range service.countedGuest(request) {
		most["place\x00"+app+"\x00"+each.Key] = guestRunsOfPlace * max(each.Times, 1)
	}
	leave, entered := service.guestsEnter("app\x00"+app, most)
	if !entered {
		return nil, errAppBusy
	}
	defer leave()
	return service.perform(ctx, run)
}

// guestsEnter takes a place of each of those named (guestsUnder.enter), where
// all is the one that counts all of an app's; what goes under it tells its pace,
// for when one turned away is to come again (guestsLater).
func (service *Service) guestsEnter(all string, most map[string]int) (func(), bool) {
	leave, entered := service.guestsUnder.enter(most)
	if !entered {
		return nil, false
	}
	// So many ended in the time one of them took.
	began, many := time.Now(), service.guestsUnder.count(all)
	return func() {
		leave()
		guestActs.Took(all, time.Since(began), many)
	}, true
}

// guestsLater is in how many seconds a guest turned away for how many there are may come again.
func (service *Service) guestsLater(all string) string {
	return strconv.Itoa(guestActs.Later(all, service.guestsUnder.count(all), time.Now()))
}

// guestRefusal is how a guest's run that failed is answered: in the app's own
// words where it refused, and otherwise with nothing of the app's or the
// server's insides, which are none of someone's with no account.
func guestRefusal(err error) (status int, code, message string) {
	refusal, past, paused := appengine.Refusal{}, appengine.PastLimit{}, appPaused{}
	switch {
	case errors.As(err, &refusal):
		return http.StatusUnprocessableEntity, "app_refused", refusal.Reason
	case tooBusy(err):
		return http.StatusServiceUnavailable, reasonBusy, "Too many are here just now; try again in a moment."
	case errors.As(err, &paused), errors.Is(err, errAppGone):
		return http.StatusUnauthorized, "guest_session_over", "The guest's time ran out, or the link was revoked."
	case errors.As(err, &past):
		return http.StatusGatewayTimeout, "app_too_slow", "The app took too long."
	}
	return http.StatusBadGateway, reasonFailed, "It didn't go through."
}

// guestsUnder is how many of the guests' runs go or wait now, by whom they count for.
type guestsUnder struct {
	mu    sync.Mutex
	under map[string]int
}

// count is how many go or wait under a name.
func (guests *guestsUnder) count(key string) int {
	guests.mu.Lock()
	defer guests.mu.Unlock()
	return guests.under[key]
}

// enter takes a place of each of those named, no more than most of each, or none at all.
func (guests *guestsUnder) enter(most map[string]int) (leave func(), entered bool) {
	guests.mu.Lock()
	defer guests.mu.Unlock()
	for key, each := range most {
		if guests.under[key] >= each {
			return nil, false
		}
	}
	if guests.under == nil {
		guests.under = map[string]int{}
	}
	for key := range most {
		guests.under[key]++
	}
	return sync.OnceFunc(func() {
		guests.mu.Lock()
		defer guests.mu.Unlock()
		for key := range most {
			if guests.under[key]--; guests.under[key] <= 0 {
				delete(guests.under, key)
			}
		}
	}), true
}

// sameKey names a question: the action of a version of an app with its data as
// it is open, what it was sent, and the language it answers in.
func sameKey(app *installed, run performance, input []byte) string {
	sent := bytes.Buffer{}
	if json.Compact(&sent, input) != nil {
		sent.Write(input)
	}
	sum := sha256.Sum256([]byte(strings.Join([]string{fmt.Sprintf("%p", app.data), app.digest, run.action, run.language(), sent.String()}, "\x00")))
	return hex.EncodeToString(sum[:])
}

// sameAnswers are the answers given lately to the same question (the
// manifest's same): many who look at one list at once have it read once. A
// question asked while the first who asked it waits is given that one's answer.
type sameAnswers struct {
	mu   sync.Mutex
	kept map[string]*sameAnswer
	// bytes is how large those kept are together.
	bytes int
}

type sameAnswer struct {
	// done is closed once output and err are there, and over is when the answer isn't given any more.
	done   chan struct{}
	over   time.Time
	output []byte
	err    error
}

// ask is the answer to a question: the one given lately, or what run answers
// now, which is given again for so long. One that fails is given to those who
// waited for it alone.
func (answers *sameAnswers) ask(ctx context.Context, key string, lasts time.Duration, run func(context.Context) ([]byte, error)) ([]byte, error) {
	answers.mu.Lock()
	if held := answers.kept[key]; held != nil && (held.over.IsZero() || appNow().Before(held.over)) {
		answers.mu.Unlock()
		select {
		case <-held.done:
			return held.output, held.err
		case <-ctx.Done():
			return nil, errAppBusy
		}
	}
	mine := &sameAnswer{done: make(chan struct{}), err: errAppBusy}
	answers.clear(appNow(), key)
	if answers.kept == nil {
		answers.kept = map[string]*sameAnswer{}
	}
	answers.kept[key] = mine
	answers.mu.Unlock()
	defer func() {
		answers.mu.Lock()
		mine.over = appNow().Add(lasts)
		if mine.err != nil || len(mine.output) > maxSameAnswer || answers.bytes+len(mine.output) > maxSameKept {
			delete(answers.kept, key)
		} else {
			answers.bytes += len(mine.output)
		}
		answers.mu.Unlock()
		close(mine.done)
	}()
	// Whoever asked first may leave: the others wait on.
	mine.output, mine.err = run(context.WithoutCancel(ctx))
	return mine.output, mine.err
}

// clear lets go of the answers that are over, and of a question's own; the caller holds mu.
func (answers *sameAnswers) clear(now time.Time, key string) {
	for each, held := range answers.kept {
		if !held.over.IsZero() && (each == key || !now.Before(held.over)) {
			answers.bytes -= len(held.output)
			delete(answers.kept, each)
		}
	}
}
