package app

import (
	"encoding/json"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A screen's sidebar draws the content of pages beside the open one — a
// database view section's rows and heading, a favorite database's views
// unfolded, a database menu's views (web sidebar/sidebarHolderGraph.ts) —
// whose rooms aren't open there, so a change to them made on another screen
// or device, through the API or by an agent wasn't heard: a view section
// showed its rows as first read until the address changed (2026-11-18). The
// screen says over its change socket which pages it draws so,
// {"graphs":[…]}, each one the person may read, and the socket tells it
// {"graphs":[…]} once a change to one of their graphs is committed
// (announceGraphReadersAfterCommit), at the next look (a quarter second), as
// the page list's changes reach the sidebar within about a second.

// workspaceChangeGraphsMax bounds the pages a screen follows so; its
// sidebar holds ten view sections a tab at most.
const workspaceChangeGraphsMax = 64

// workspaceChangeGraphsBefore is how long before a page is named its screen may
// have read it: one changed in that time is said to have changed as it is
// first named, or what came between the read and the word was never told
// (2026-12-31: a task finished as another person's 내 작업 opened stayed undone
// there till the next change).
const workspaceChangeGraphsBefore = 10 * time.Second

// workspaceChangeSocketReadLimit bounds what a screen may send its socket:
// the pages it draws, nothing more.
const workspaceChangeSocketReadLimit = 16 * 1024

// takeWatchedGraphsWord follows the pages a screen's word names, those the
// person may read, in place of the ones it named before; a word that names
// none isn't one.
func (watch *workspacePageListWatch) takeWatchedGraphsWord(app core.App, waiter *workspacePageListWaiter, message []byte) {
	word := struct {
		Graphs []string `json:"graphs"`
	}{}
	if err := json.Unmarshal(message, &word); err != nil || word.Graphs == nil {
		return
	}
	pages := map[string]struct{}{}
	for _, id := range word.Graphs {
		id = strings.TrimSpace(id)
		if _, seen := pages[id]; seen || id == "" || len(id) > 64 {
			continue
		}
		if len(pages) == workspaceChangeGraphsMax {
			break
		}
		// dropped read: unread, the page's change isn't told, never one the person can't read
		if _, err := authorizePage(app, waiter.userID, id, permissionWorkspaceRead); err != nil {
			continue
		}
		pages[id] = struct{}{}
	}
	watch.mu.Lock()
	defer watch.mu.Unlock()
	named := map[string]struct{}{}
	for page := range pages {
		if _, before := waiter.watched[page]; !before {
			named[page] = struct{}{}
		}
	}
	waiter.watched = pages
	changed := graphsChangedSince(named, time.Now().Add(-workspaceChangeGraphsBefore))
	// Those that changed while the screen held no socket, once it says which it draws.
	if since := waiter.graphsSince; !since.IsZero() {
		waiter.graphsSince = time.Time{}
		changed = append(changed, graphsChangedSince(pages, since)...)
	}
	for _, page := range changed {
		waiter.changedGraph(page)
	}
}

// noteWatchedGraphChange marks, on every server watch, the waits of the
// screens drawing a page's content in their sidebars, once a change to its
// graph is committed; the next look ends them.
func noteWatchedGraphChange(pageID string) {
	keepGraphChanged(pageID)
	workspacePageListWatches.Range(func(_, watch any) bool {
		w := watch.(*workspacePageListWatch)
		w.mu.Lock()
		for waiter := range w.waiters {
			if _, watched := waiter.watched[pageID]; !watched {
				continue
			}
			waiter.changedGraph(pageID)
		}
		w.mu.Unlock()
		return true
	})
}

// changedGraph marks a page's graph changed for a waiter; the next look ends its wait.
func (waiter *workspacePageListWaiter) changedGraph(pageID string) {
	if waiter.graphs == nil {
		waiter.graphs = map[string]struct{}{}
	}
	waiter.graphs[pageID] = struct{}{}
}

// changedGraphs are the pages a waiter heard changed, in order, which it
// then forgets.
func (waiter *workspacePageListWaiter) changedGraphs() []string {
	if len(waiter.graphs) == 0 {
		return nil
	}
	pages := make([]string, 0, len(waiter.graphs))
	for page := range waiter.graphs {
		pages = append(pages, page)
	}
	slices.Sort(pages)
	waiter.graphs = nil
	return pages
}
