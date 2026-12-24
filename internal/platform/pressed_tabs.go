package platform

import (
	"net/http"
	"regexp"
	"sync"
	"time"
)

// A tab for a page outside Leafen opens as its person presses, as a browser
// lets a page open none later — before the server has said whether it may, or
// where it goes. Opened empty and sent on once it had, it kept the empty page
// behind the one outside: on an iPhone the way back led to a blank page,
// however it was sent there. So it opens at an address of its own here, which
// the page around the screen makes for that press, and which answers once the
// page's own request has been: with a redirect, which leaves nothing behind
// it. The way back then closes the tab, on the page it was opened from.

const (
	// How long a tab waits for its page's request, or an answer for its tab.
	pressedTabWait = time.Minute
	// Past this many at once, the page sends its tab on itself, as one that names none does.
	pressedTabsMost = 1000
)

// pressedTabKey is what a page names its tab by: random, so no one else's address leads anywhere.
var pressedTabKey = regexp.MustCompile(`^[0-9a-f]{32}$`)

type pressedTabs struct {
	mu   sync.Mutex
	open map[string]*pressedTab
}

type pressedTab struct {
	until time.Time
	// said is closed once address holds where the tab goes.
	said    chan struct{}
	address string
}

// at is the tab an app's page named by key, whichever of its two requests
// came first; nil for no such key, or past the most there may be.
func (tabs *pressedTabs) at(slug, key string) *pressedTab {
	if !pressedTabKey.MatchString(key) {
		return nil
	}
	now, name := time.Now(), slug+"/"+key
	tabs.mu.Lock()
	defer tabs.mu.Unlock()
	if tab := tabs.open[name]; tab != nil && now.Before(tab.until) {
		return tab
	}
	for each, tab := range tabs.open {
		if !now.Before(tab.until) {
			delete(tabs.open, each)
		}
	}
	if len(tabs.open) >= pressedTabsMost {
		return nil
	}
	if tabs.open == nil {
		tabs.open = map[string]*pressedTab{}
	}
	tab := &pressedTab{until: now.Add(pressedTabWait), said: make(chan struct{})}
	tabs.open[name] = tab
	return tab
}

// sends says where a tab goes, once, and whether it does: false leaves the page to send it on.
func (tabs *pressedTabs) sends(slug, key, address string) bool {
	tab := tabs.at(slug, key)
	if tab == nil {
		return false
	}
	tabs.mu.Lock()
	defer tabs.mu.Unlock()
	if tab.address != "" {
		return false
	}
	tab.address = address
	close(tab.said)
	return true
}

// gone forgets a tab that was answered.
func (tabs *pressedTabs) gone(slug, key string) {
	tabs.mu.Lock()
	defer tabs.mu.Unlock()
	delete(tabs.open, slug+"/"+key)
}

// pressedTab sends a tab on to where its page's request may go: GET
// /a/<slug>/_/outside/<tab>. Only a page of this server opens one, so its
// address sent to someone takes them nowhere; one whose page was refused is
// closed by it, and is left as it is.
func (service *Service) pressedTab(response http.ResponseWriter, request *http.Request) {
	slug, key := request.PathValue("slug"), request.PathValue("tab")
	response.Header().Set("Cache-Control", "no-store")
	response.Header().Set("Referrer-Policy", "no-referrer")
	if site := request.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" || !pressedTabKey.MatchString(key) {
		http.NotFound(response, request)
		return
	}
	tab := service.tabs.at(slug, key)
	if tab == nil {
		response.WriteHeader(http.StatusNoContent)
		return
	}
	waited := time.NewTimer(pressedTabWait)
	defer waited.Stop()
	select {
	case <-tab.said:
		service.tabs.gone(slug, key)
		http.Redirect(response, request, tab.address, http.StatusSeeOther)
	case <-waited.C:
		response.WriteHeader(http.StatusNoContent)
	case <-request.Context().Done():
	}
}
