//go:build (darwin && !ios) || windows

package main

import (
	"encoding/json"
	"os"
	"strings"
	"sync"
	"time"
)

// The window no longer shows pages: it opens on the app's own start screen,
// and pages open in the browser. The first start of such a version hands
// what the window kept open to the browser, once (BrowserHandoff): the tabs
// an earlier version's windows kept in tabs.json wait in
// browser-handoff.json beside the data until a page of their sign-in has
// sent every change the window kept unsent for that account — the window's
// store is the only place those are, and a browser can't read it — and then
// opens them in the browser, signed in; the window then shows its start
// screen and says once what happened. A sign-in whose changes can't be sent
// yet (its server away) keeps the pages in the window as before until they
// go, and the window then goes on to the next sign-in with tabs waiting
// (web/src/lib/desktopHandoff.ts). A sign-in the app no longer keeps — its
// account signed out, or its server taken off — can't open its tabs, so they
// are let go (LetGo): they hold nothing back, and the notice says how many
// didn't open. A first install has nothing to hand.

// tabsFile is where an earlier version kept its windows and their tabs.
const tabsFile = "tabs.json"

// maxSignIn is the longest kept sign-in read.
const maxSignIn = 1024

// keptTab is a tab as an earlier version kept it: its page and the sign-in
// its page showed.
type keptTab struct {
	Path   string `json:"path"`
	SignIn string `json:"signIn,omitempty"`
}

// keptTabs is tabs.json: its windows, front first, and the tab spaces a
// still earlier version kept.
type keptTabs struct {
	Windows []*struct {
		Tabs []keptTab `json:"tabs"`
	} `json:"windows"`
	Spaces []*struct {
		Tabs []keptTab `json:"tabs"`
	} `json:"spaces,omitempty"`
}

// handoffFile keeps the tabs still to hand over and the one notice.
const handoffFile = "browser-handoff.json"

// handoffTab is a kept tab still to open in the browser: its page and the
// sign-in it showed — the server profile and the account ("" for the one
// used last there; a tab kept before tabs kept sign-ins has no profile).
type handoffTab struct {
	Path    string `json:"path"`
	Profile string `json:"profile,omitempty"`
	User    string `json:"user,omitempty"`
}

// handoffKept is the file.
type handoffKept struct {
	// Pending: tabs are still to hand over.
	Pending bool         `json:"pending"`
	Tabs    []handoffTab `json:"tabs,omitempty"`
	// Handed: a sign-in's tabs went or were let go (or there were none to
	// send); Opened is how many opened before the notice showed, and
	// NoticeDue says it hasn't shown yet.
	Handed    bool `json:"handed,omitempty"`
	Opened    int  `json:"opened,omitempty"`
	NoticeDue bool `json:"noticeDue,omitempty"`
	// Unopened is how many tabs were let go since the notice last showed:
	// their sign-in isn't kept here any more.
	Unopened int `json:"unopened,omitempty"`
}

// BrowserHandoff is the first start's hand-over, as the window's pages ask.
type BrowserHandoff struct {
	mu   sync.Mutex
	kept handoffKept
	// The sign-ins a page is handing over now, which no other page takes.
	taken map[string]bool
	// The tabs handed over a moment ago, and when: a tab's page starting just
	// then on one of them leaves it rather than opening it in the browser again.
	gone   []handoffTab
	goneAt time.Time
}

// handoffGoneFor is how long a page starting on a tab just handed over leaves it.
const handoffGoneFor = time.Minute

// BrowserHandoffState is what a page is told: the tabs still to hand over,
// and the notice.
type BrowserHandoffState struct {
	Pending   bool         `json:"pending"`
	Tabs      []handoffTab `json:"tabs"`
	NoticeDue bool         `json:"noticeDue"`
	Opened    int          `json:"opened"`
	// Gone are the tabs handed over within the last minute.
	Gone []handoffTab `json:"gone"`
}

// browserHandoff is the app's one; made with the window's services.
var browserHandoff *BrowserHandoff

func browserHandoffAtStart() *BrowserHandoff {
	if browserHandoff == nil {
		browserHandoff = newBrowserHandoff()
	}
	return browserHandoff
}

func newBrowserHandoff() *BrowserHandoff {
	handoff := &BrowserHandoff{taken: map[string]bool{}}
	path, err := besideData(handoffFile)
	if err != nil {
		return handoff
	}
	if data, err := os.ReadFile(path); err == nil && json.Unmarshal(data, &handoff.kept) == nil {
		return handoff
	}
	// The first start of this version: what the window kept open is to go.
	tabs, used := keptTabsToHand()
	switch {
	case !used:
		// A first install: nothing was used in the window.
		handoff.kept = handoffKept{Handed: true}
	case len(tabs) == 0:
		// The window was used, but no tab was on a page: the notice alone.
		handoff.kept = handoffKept{Handed: true, NoticeDue: true}
	default:
		handoff.kept = handoffKept{Pending: true, Tabs: tabs}
	}
	_ = handoff.save()
	return handoff
}

// keptTabsToHand are the pages tabs.json kept open, each once, front window
// first — every window's tabs and an earlier version's tab spaces' — and
// whether there was a tabs.json at all. A tab on the start page ("/") has
// no page of its own to open.
func keptTabsToHand() ([]handoffTab, bool) {
	path, err := besideData(tabsFile)
	if err != nil {
		return nil, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	var file keptTabs
	if json.Unmarshal(data, &file) != nil {
		return nil, true
	}
	var saved []keptTab
	for _, frame := range file.Windows {
		if frame != nil {
			saved = append(saved, frame.Tabs...)
		}
	}
	for _, space := range file.Spaces {
		if space != nil {
			saved = append(saved, space.Tabs...)
		}
	}
	var tabs []handoffTab
	seen := map[handoffTab]bool{}
	for _, tab := range saved {
		// Only the app's own pages: a path on its server.
		if tab.Path == "/" || !strings.HasPrefix(tab.Path, "/") || strings.HasPrefix(tab.Path, "//") || len(tab.Path) > maxLinkLength {
			continue
		}
		kept := handoffTab{Path: tab.Path}
		kept.Profile, kept.User = handoffSignIn(tab.SignIn)
		if !seen[kept] {
			seen[kept] = true
			tabs = append(tabs, kept)
		}
	}
	return tabs, true
}

// handoffSignIn reads a tab's kept sign-in: its server profile and account.
func handoffSignIn(kept string) (profile, user string) {
	var signIn struct {
		Profile string `json:"profile"`
		User    string `json:"user"`
	}
	if kept == "" || len(kept) > maxSignIn || json.Unmarshal([]byte(kept), &signIn) != nil {
		return "", ""
	}
	return signIn.Profile, signIn.User
}

// handedBy says whether a kept tab is the sign-in's: its server profile and
// account, or the account used last there, or any where it kept none.
func (tab handoffTab) handedBy(profile, user string) bool {
	return tab.Profile == "" || tab.Profile == profile && (tab.User == "" || tab.User == user)
}

func handoffKey(profile, user string) string { return profile + "\x00" + user }

func (handoff *BrowserHandoff) save() error {
	path, err := besideData(handoffFile)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(handoff.kept, "", "  ")
	if err != nil {
		return err
	}
	temporary := path + ".tmp"
	if err := os.WriteFile(temporary, data, 0o600); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}

// State says what is still to hand over, and whether the notice is due.
func (handoff *BrowserHandoff) State() BrowserHandoffState {
	handoff.mu.Lock()
	defer handoff.mu.Unlock()
	tabs := append([]handoffTab{}, handoff.kept.Tabs...)
	gone := []handoffTab{}
	if time.Since(handoff.goneAt) < handoffGoneFor {
		gone = append(gone, handoff.gone...)
	}
	return BrowserHandoffState{Pending: handoff.kept.Pending, Tabs: tabs, NoticeDue: handoff.kept.NoticeDue, Opened: handoff.kept.Opened, Gone: gone}
}

// Take gives a page the paths of the tabs its sign-in kept, once its
// changes are all sent; while it hands them over (Handed) or gives them back
// (GiveBack), no other page of the sign-in takes them. None: nothing is
// left for it, or another page has them.
func (handoff *BrowserHandoff) Take(profile, user string) []string {
	handoff.mu.Lock()
	defer handoff.mu.Unlock()
	key := handoffKey(profile, user)
	if !handoff.kept.Pending || profile == "" || handoff.taken[key] {
		return nil
	}
	paths := []string{}
	for _, tab := range handoff.kept.Tabs {
		if tab.handedBy(profile, user) {
			paths = append(paths, tab.Path)
		}
	}
	if len(paths) == 0 {
		return nil
	}
	handoff.taken[key] = true
	return paths
}

// GiveBack lets the sign-in's tabs be taken again: its page couldn't open them.
func (handoff *BrowserHandoff) GiveBack(profile, user string) {
	handoff.mu.Lock()
	defer handoff.mu.Unlock()
	delete(handoff.taken, handoffKey(profile, user))
}

// Handed notes the sign-in's tabs opened in the browser, opened of them,
// which the notice says when it is still to show.
func (handoff *BrowserHandoff) Handed(profile, user string, opened int) error {
	handoff.mu.Lock()
	key := handoffKey(profile, user)
	if !handoff.taken[key] {
		handoff.mu.Unlock()
		return nil
	}
	delete(handoff.taken, key)
	var left, gone []handoffTab
	for _, tab := range handoff.kept.Tabs {
		if tab.handedBy(profile, user) {
			gone = append(gone, tab)
		} else {
			left = append(left, tab)
		}
	}
	handoff.kept.Tabs = left
	handoff.kept.Pending = len(left) > 0
	handoff.gone, handoff.goneAt = append(handoff.gone, gone...), time.Now()
	// Counted into the notice while it is still to show: a window going on to
	// the next sign-in's tabs shows its start screen after them.
	if !handoff.kept.Handed || handoff.kept.NoticeDue {
		handoff.kept.Handed, handoff.kept.Opened, handoff.kept.NoticeDue = true, handoff.kept.Opened+opened, true
	}
	err := handoff.save()
	handoff.mu.Unlock()
	return err
}

// LetGo lets go of the tabs of a sign-in the app no longer keeps — exactly
// that server profile and account — so they hold the hand-over back no more:
// none opens, and the notice says how many didn't. It answers how many went.
// One a page is handing over now is that page's sign-in, kept, and stays.
func (handoff *BrowserHandoff) LetGo(profile, user string) (int, error) {
	handoff.mu.Lock()
	defer handoff.mu.Unlock()
	if !handoff.kept.Pending || profile == "" || handoff.taken[handoffKey(profile, user)] {
		return 0, nil
	}
	var left []handoffTab
	for _, tab := range handoff.kept.Tabs {
		if tab.Profile != profile || tab.User != user {
			left = append(left, tab)
		}
	}
	gone := len(handoff.kept.Tabs) - len(left)
	if gone == 0 {
		return 0, nil
	}
	handoff.kept.Tabs = left
	handoff.kept.Pending = len(left) > 0
	// Said with what the notice says still, or alone once it has shown.
	handoff.kept.Handed, handoff.kept.NoticeDue = true, true
	handoff.kept.Unopened += gone
	return gone, handoff.save()
}

// HandoffNotice is the one notice of the hand-over: whether this page shows
// it, how many tabs opened in the browser, and how many were let go.
type HandoffNotice struct {
	Due      bool `json:"due"`
	Opened   int  `json:"opened"`
	Unopened int  `json:"unopened"`
}

// TakeNotice gives the notice to the one page that shows it: due once, and
// again only for tabs let go after it showed.
func (handoff *BrowserHandoff) TakeNotice() HandoffNotice {
	handoff.mu.Lock()
	defer handoff.mu.Unlock()
	if !handoff.kept.NoticeDue {
		return HandoffNotice{}
	}
	notice := HandoffNotice{Due: true, Opened: handoff.kept.Opened, Unopened: handoff.kept.Unopened}
	handoff.kept.NoticeDue, handoff.kept.Opened, handoff.kept.Unopened = false, 0, 0
	_ = handoff.save()
	return notice
}
