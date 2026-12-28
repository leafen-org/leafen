// Package pressedtabs sends a tab a page opened as its person pressed on to
// where it goes, once that is known.
//
// A tab for a page outside Leafen, or for a place still to be made, opens as
// its person presses, as a browser lets a page open none later — before the
// server has said whether it may, or where it goes. Opened empty and sent on
// once it had, it kept the empty page behind the one it went to: on an iPhone
// the way back led to a blank page, however it was sent there. So it opens at
// an address of its own here, which the page makes for that press, and which
// answers once the page has said where it goes: with a redirect, which leaves
// nothing behind it. The way back then closes the tab, on the page it was
// opened from.
//
// Every tab opened so waits here: an app's page outside, which its app's list
// admits (internal/platform's pressed_tab_route.go), and the server's own
// screens' tabs (internal/app's opened_tabs.go).
//
// A tab goes on for the browser that opened it alone. Others may say where one
// of theirs goes — anyone at all, for a screen no one is signed in to —, and a
// browser can be led to a tab's address from this server's own pages: by a
// link in one, or by a device code's address, which goes on at the page it
// names. So the page leaves a cookie of the tab's name for the moment it waits
// (shared-web/src/tabAhead.ts markTab), and without it the address takes no one
// anywhere.
package pressedtabs

import (
	"net/http"
	"regexp"
	"sync"
	"time"
)

const (
	// How long a tab waits for its page's word, or the word for its tab.
	wait = time.Minute
	// Past this many at once, the page sends its tab on itself, as one that names none does.
	most = 1000
)

// markCookie and the tab's name are the cookie its page leaves.
const markCookie = "leafen-tab-"

// key is what a page names its tab by: random, so no one else knows one that waits.
var key = regexp.MustCompile(`^[0-9a-f]{32}$`)

// Key says whether text may name a tab.
func Key(text string) bool { return key.MatchString(text) }

// marked says whether a request is of the browser whose page opened the tab.
func marked(request *http.Request, key string) bool {
	if !Key(key) {
		return false
	}
	_, err := request.Cookie(markCookie + key)
	return err == nil
}

// Tabs are the tabs that wait now, and the words for ones still to come.
type Tabs struct {
	mu   sync.Mutex
	open map[string]*tab
}

type tab struct {
	until time.Time
	// said is closed once address holds where the tab goes.
	said    chan struct{}
	address string
}

// at is the tab a page named by key within place, whichever of its two
// requests came first; nil for no such key, or past the most there may be.
func (tabs *Tabs) at(place, key string) *tab {
	if !Key(key) {
		return nil
	}
	now, name := time.Now(), place+"/"+key
	tabs.mu.Lock()
	defer tabs.mu.Unlock()
	if one := tabs.open[name]; one != nil && now.Before(one.until) {
		return one
	}
	for each, one := range tabs.open {
		if !now.Before(one.until) {
			delete(tabs.open, each)
		}
	}
	if len(tabs.open) >= most {
		return nil
	}
	if tabs.open == nil {
		tabs.open = map[string]*tab{}
	}
	one := &tab{until: now.Add(wait), said: make(chan struct{})}
	tabs.open[name] = one
	return one
}

// Sends says where a tab goes, by the request of the page that opened it, once,
// and whether it does: false leaves the page to send it on.
func (tabs *Tabs) Sends(request *http.Request, place, key, address string) bool {
	if !marked(request, key) {
		return false
	}
	one := tabs.at(place, key)
	if one == nil {
		return false
	}
	tabs.mu.Lock()
	defer tabs.mu.Unlock()
	if one.address != "" {
		return false
	}
	one.address = address
	close(one.said)
	return true
}

// gone forgets a tab that was answered.
func (tabs *Tabs) gone(place, key string) {
	tabs.mu.Lock()
	defer tabs.mu.Unlock()
	delete(tabs.open, place+"/"+key)
}

// Serve answers the tab's own request, once its page has said where it goes.
// Only a page of this server opens one, in the browser it is in: its address
// sent to someone takes them nowhere. One with no mark is left empty, as a page
// opened before the server's update has it, which sends it on itself; and one
// whose page was refused is closed by it, and is left as it is.
func (tabs *Tabs) Serve(response http.ResponseWriter, request *http.Request, place, key string) {
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("Referrer-Policy", "no-referrer")
	if site := request.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" || !Key(key) {
		http.NotFound(response, request)
		return
	}
	if !marked(request, key) {
		response.WriteHeader(http.StatusNoContent)
		return
	}
	one := tabs.at(place, key)
	if one == nil {
		response.WriteHeader(http.StatusNoContent)
		return
	}
	waited := time.NewTimer(wait)
	defer waited.Stop()
	select {
	case <-one.said:
		tabs.gone(place, key)
		http.Redirect(response, request, one.address, http.StatusSeeOther)
	case <-waited.C:
		response.WriteHeader(http.StatusNoContent)
	case <-request.Context().Done():
	}
}
