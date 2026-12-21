//go:build !leafen_noapps

package app

import (
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/approoms"
)

// The sessions guests opened by their links (app_platform_guests.go), kept
// in the server's memory: how many there are, whose a request is, and which
// end.

const appGuestHeader = "X-Leafen-Guest"

type appGuestSession struct {
	LinkID, InstallID, Tenancy, Room string
	// MadeBy is the person who made the link, by whom the session stands (appHolder).
	MadeBy  string
	Expires time.Time
	// AddressHash names the guest's address for its link, to keep a
	// blocked guest out of it.
	AddressHash string
}

type appGuestSessions struct {
	mu       sync.Mutex
	sessions map[string]appGuestSession
	// opening counts the links opened a minute by where they are opened from
	// (request_limit_holders.go), as the app platform's are.
	opening *requestHolderLimiter
	// seen is when each guest was last in their room, or asked for something.
	seen *approoms.GuestsSeen
}

var appGuests = &appGuestSessions{sessions: map[string]appGuestSession{}, opening: newRequestHolderLimiter(approoms.GuestOpensPerMinute, time.Minute),
	seen: approoms.NewGuestsSeen()}

// open keeps one more guest's session, false when the server has no room for
// it. Where its link holds its share, or the server its most, the guests
// longest away from their rooms give their places up (approoms.GuestsSeen):
// the link's own or, on a full server, the fullest link's.
func (guests *appGuestSessions) open(token string, opened appGuestSession, now time.Time) bool {
	guests.mu.Lock()
	defer guests.mu.Unlock()
	byLink := map[string][]string{}
	for key, session := range guests.sessions {
		if !session.Expires.After(now) {
			delete(guests.sessions, key)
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
			delete(guests.sessions, names[guest])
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
	maps.DeleteFunc(appGuests.sessions, func(_ string, session appGuestSession) bool { return ends(session) })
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
