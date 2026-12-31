//go:build !leafen_noapps

package app

import (
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/approoms"
)

// The sessions guests opened by their links (app_platform_guests.go), kept
// in the server's memory: how many there are, whose a request is, and which
// end.

type appGuestSession struct {
	LinkID, InstallID, Tenancy, Room string
	// MadeBy is the person who made the link, by whom the session stands (appHolder).
	MadeBy  string
	Expires time.Time
	// AddressHash names the guest's address for its link, to keep a
	// blocked guest out of it.
	AddressHash string
	// ended closes as the session ends before its time, for the guest's open
	// screen, which waits to hear it (serveAppGuestStanding).
	ended chan struct{}
}

type appGuestSessions struct {
	mu       sync.Mutex
	sessions map[string]appGuestSession
	// opening counts the links opened a minute by where they are opened from
	// (request_limit_holders.go), as the app platform's are.
	opening *requestHolderLimiter
	// seen is when each guest was last in their room, or asked for something.
	seen *approoms.GuestsSeen
	// gaveUp are the sessions that gave their place up to another guest, until
	// they would have ended: their screens hear so whenever they ask next.
	gaveUp map[string]time.Time
}

var appGuests = &appGuestSessions{sessions: map[string]appGuestSession{}, opening: newRequestHolderLimiter(approoms.GuestOpensPerMinute, time.Minute),
	seen: approoms.NewGuestsSeen(), gaveUp: map[string]time.Time{}}

// open keeps one more guest's session, false when the server has no room for
// it. Where its link holds its share, or the server its most, the guests
// longest away from their rooms give their places up (approoms.GuestsSeen):
// the link's own or, on a full server, the fullest link's.
func (guests *appGuestSessions) open(token string, opened appGuestSession, now time.Time) bool {
	guests.mu.Lock()
	defer guests.mu.Unlock()
	maps.DeleteFunc(guests.gaveUp, func(_ string, until time.Time) bool { return !until.After(now) })
	byLink := map[string][]string{}
	for key, session := range guests.sessions {
		if !session.Expires.After(now) {
			guests.endLocked(key, false)
			continue
		}
		byLink[session.LinkID] = append(byLink[session.LinkID], key)
	}
	// letGo ends so many of a link's, and says how many more it was to end than it could.
	letGo := func(link string, so int) int {
		names := map[string]string{}
		for _, key := range byLink[link] {
			names[approoms.GuestName(key)] = key
		}
		for _, guest := range guests.seen.LetGo(slices.Collect(maps.Keys(names)), so) {
			guests.endLocked(names[guest], true)
			so--
		}
		return so
	}
	if over := len(byLink[opened.LinkID]) - approoms.GuestSessionsPerLink + 1; over > 0 {
		if letGo(opened.LinkID, over) > 0 {
			return false
		}
	} else if over := len(guests.sessions) - approoms.GuestSessionsMost + 1; over > 0 {
		fullest := slices.SortedFunc(maps.Keys(byLink), func(one, other string) int { return len(byLink[other]) - len(byLink[one]) })
		for _, link := range fullest {
			if over = letGo(link, over); over == 0 {
				break
			}
		}
		if over > 0 {
			return false
		}
	}
	opened.ended = make(chan struct{})
	guests.sessions[token] = opened
	guests.seen.Saw(approoms.GuestName(token), now)
	return true
}

func appGuestFromRequest(request *http.Request) (appGuestSession, string, bool) {
	token := request.Header.Get(appGuestHeader)
	appGuests.mu.Lock()
	defer appGuests.mu.Unlock()
	session, ok := appGuests.sessions[token]
	if !ok || !session.Expires.After(time.Now()) {
		return appGuestSession{}, "", false
	}
	appGuests.seen.Saw(approoms.GuestName(token), time.Now())
	return session, token, true
}

// endAppGuests ends the guest sessions of a link, or of every link of an app.
func endAppGuests(installID, linkID string) {
	endAppGuestSessions(func(session appGuestSession) bool {
		return session.InstallID == installID && (linkID == "" || session.LinkID == linkID)
	})
}

// endAppGuestSessions ends the guest sessions ends says.
func endAppGuestSessions(ends func(appGuestSession) bool) {
	appGuests.mu.Lock()
	defer appGuests.mu.Unlock()
	for token, session := range appGuests.sessions {
		if ends(session) {
			appGuests.endLocked(token, false)
		}
	}
}

// endLocked ends a session, the one way each of them goes, and has the
// guest's open screen hear it, and whether it gave its place up to another.
func (guests *appGuestSessions) endLocked(token string, gaveUp bool) {
	session, ok := guests.sessions[token]
	if !ok {
		return
	}
	delete(guests.sessions, token)
	// As many as there are places are remembered: past that one hears only that it ended.
	if gaveUp && len(guests.gaveUp) < approoms.GuestSessionsMost {
		guests.gaveUp[token] = session.Expires
	}
	if session.ended != nil {
		close(session.ended)
	}
}

// appGuestsTooMany is what a guest hears that the server, or the link, has no place for.
const appGuestsTooMany = "The server has too many guests right now; try again later."

// appGuestStandingWait is how long a guest's screen is held to hear that its
// session ended, before it asks again: shorter than a proxy waits.
const appGuestStandingWait = 20 * time.Second

// serveAppGuestStanding holds the request of a guest's open screen while the
// session stands, and refuses it as the session ends: the link cut or run
// out, guests turned off, the app stopped or taken back from who made the
// link, the guest blocked. The screen heard of that only at the guest's next
// call to Leafen: one that only spoke in its room went on, minutes after an
// administrator was told that its guests leave at once, with what they wrote
// going nowhere (2026-12-30). A guest whose place went to another is told that
// there are too many: the screen opens its link again where its session ended
// otherwise, and with more guests looking on than a link holds each of them so
// come back put the next one out, hundreds a second. It takes none of the
// server's turns while it waits (request_admission.go).
func serveAppGuestStanding(event *core.RequestEvent) error {
	guest, _, ok := appGuestFromRequest(event.Request)
	if ok {
		wait := time.NewTimer(min(appGuestStandingWait, time.Until(guest.Expires)))
		defer wait.Stop()
		select {
		case <-guest.ended:
			ok = false
		case <-wait.C:
			ok = guest.Expires.After(time.Now())
		case <-event.Request.Context().Done():
			return nil
		}
	}
	if !ok {
		return appGuestEnded(event)
	}
	return event.NoContent(http.StatusNoContent)
}

// appGuestEnded refuses a guest whose session ended, saying whether it gave
// its place up to another.
func appGuestEnded(event *core.RequestEvent) error {
	appGuests.mu.Lock()
	until := appGuests.gaveUp[event.Request.Header.Get(appGuestHeader)]
	appGuests.mu.Unlock()
	if until.After(time.Now()) {
		return apiError(event, http.StatusServiceUnavailable, errorCodeAppRelayLimited, appGuestsTooMany)
	}
	return apiError(event, http.StatusUnauthorized, errorCodeAppGuestRefused, "The guest session ended.")
}

func init() {
	pagePluginGuest = func(request *http.Request) string {
		if !strings.HasPrefix(request.URL.Path, apiRoot+"/app-guests/") {
			return ""
		}
		_, token, ok := appGuestFromRequest(request)
		if !ok {
			return ""
		}
		return approoms.GuestName(token)
	}
}
