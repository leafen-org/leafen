package app

import (
	"encoding/json"
	"sync"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page's updates panel lists what its history, its locks, the workspace's
// updates of it (its trash moves, its permission lines) and of the database
// it is or holds say. Once something it lists is committed — the person's
// typing in another tab, another person, the API, an agent through MCP, an
// automation — the page's open room is told the updates' revision
// ("leafenUpdates"), and a panel open on it reads its updates again and takes
// the new ones in (web lib/pageUpdatesRevisionEvents.ts) within seconds, as
// the page itself already takes the change — an API edit, another tab's
// edit, a lock made in another tab; before, the panel here kept what it
// read when it opened until it was opened again.
//
// A transaction says each page once, however many of its updates it wrote,
// and only once it is committed; a room that isn't open hears nothing.

// pageUpdatesNamed are, per transaction under way, the pages and databases
// whose updates it wrote.
var pageUpdatesNamed sync.Map // *core.TxAppInfo -> *pageUpdatesTold

type pageUpdatesTold struct {
	mu      sync.Mutex
	pages   map[string]struct{}
	sources map[string]struct{}
}

// announcePageUpdatesAfterCommit tells the open rooms of the pages named, once
// the current change is committed, that their updates moved on.
func announcePageUpdatesAfterCommit(app core.App, pageIDs ...string) {
	notePageUpdatesAfterCommit(app, pageIDs, nil)
}

// announceSourceUpdatesAfterCommit tells the open room of the page a database
// is (a wiki's) or sits on, once the change is committed, that its updates
// moved on: a database's own updates are listed with that page's.
func announceSourceUpdatesAfterCommit(app core.App, sourceID string) {
	if sourceID != "" {
		notePageUpdatesAfterCommit(app, nil, []string{sourceID})
	}
}

func notePageUpdatesAfterCommit(app core.App, pageIDs, sourceIDs []string) {
	transaction := app.TxInfo()
	if transaction == nil {
		told := &pageUpdatesTold{pages: map[string]struct{}{}, sources: map[string]struct{}{}}
		told.add(pageIDs, sourceIDs)
		told.announce(app)
		return
	}
	found, loaded := pageUpdatesNamed.LoadOrStore(transaction, &pageUpdatesTold{pages: map[string]struct{}{}, sources: map[string]struct{}{}})
	told := found.(*pageUpdatesTold)
	told.add(pageIDs, sourceIDs)
	if !loaded {
		transaction.OnComplete(func(err error) error {
			pageUpdatesNamed.Delete(transaction)
			if err == nil {
				told.announce(app)
			}
			return nil
		})
	}
}

func (told *pageUpdatesTold) add(pageIDs, sourceIDs []string) {
	told.mu.Lock()
	defer told.mu.Unlock()
	for _, pageID := range pageIDs {
		if pageID != "" {
			told.pages[pageID] = struct{}{}
		}
	}
	for _, sourceID := range sourceIDs {
		told.sources[sourceID] = struct{}{}
	}
}

// announce tells the rooms open now among the pages named, and the pages the
// databases named are or sit on.
func (told *pageUpdatesTold) announce(app core.App) {
	authorization, ok := app.Store().Get(ygoRoomAuthorizationStoreKey).(*ygoRoomAuthorization)
	if !ok || authorization.server == nil || authorization.app == nil {
		return
	}
	rooms := authorization.server.Rooms()
	if len(rooms) == 0 {
		return
	}
	told.mu.Lock()
	pages := make(map[string]struct{}, len(told.pages))
	for page := range told.pages {
		pages[page] = struct{}{}
	}
	sources := make([]string, 0, len(told.sources))
	for source := range told.sources {
		sources = append(sources, source)
	}
	told.mu.Unlock()
	// The change's own app may be a transaction's, done by now.
	base := authorization.app
	if len(sources) > 0 {
		if encoded, err := json.Marshal(sources); err == nil {
			holders := []string{}
			// dropped read: whose room hears a database's update only; unread, its panel reads it when opened again
			if err := base.DB().NewQuery(`
				SELECT DISTINCT [[page_id]] FROM {{leafen_data_sources}}
				WHERE [[id]] IN (SELECT [[value]] FROM json_each({:sources}))
			`).Bind(dbx.Params{"sources": string(encoded)}).Column(&holders); err == nil {
				for _, page := range holders {
					pages[page] = struct{}{}
				}
			}
		}
	}
	revision := nextGraphReaderRevision()
	for _, room := range rooms {
		if _, named := pages[room]; named {
			announceRoomStateAfterCommit(base, room, "leafenUpdates", map[string]any{"revision": revision})
		}
	}
}
