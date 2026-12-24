package app

import (
	"context"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Search's index is made in the background: a change marks its page dirty
// (workspace_search_dirty.go) and wakes the indexer, which waits a
// moment for the changes around it and settles the dirty pages a window at
// a time, each workspace under its stripe so two never settle the same one.
// A search reads the index as it stands and never waits on it; it settles a
// few waiting pages itself only when no one else is (advanceWorkspaceSearch).

const (
	workspaceSearchIndexInterval = time.Second
	// A change waits this long for the changes around it, and turns come at
	// most this often: a page edited all the time is read again a few times a
	// second, not without pause.
	workspaceSearchIndexSettle     = 150 * time.Millisecond
	workspaceSearchIndexMinTurn    = 500 * time.Millisecond
	workspaceSearchIndexWorkspaces = 32
)

const workspaceSearchIndexerStoreKey = "leafen.workspaceSearchIndexer"

type workspaceSearchIndexer struct {
	app    core.App
	wakeup chan struct{}
	mu     sync.Mutex
	stop   context.CancelFunc
	done   chan struct{}
	// A merge of the index is under way (workspace_search_merge.go).
	merging bool
	// The workspaces a defect past any one page's own work keeps waiting.
	workspaces *projectionPace
}

func newWorkspaceSearchIndexer(app core.App) *workspaceSearchIndexer {
	return &workspaceSearchIndexer{app: app, wakeup: make(chan struct{}, 1), workspaces: newProjectionPace(0)}
}

// wakeWorkspaceSearchIndexer tells the indexer pages are waiting; it looks
// on its own every second too.
func wakeWorkspaceSearchIndexer(app core.App) {
	if indexer, ok := app.Store().Get(workspaceSearchIndexerStoreKey).(*workspaceSearchIndexer); ok && indexer != nil {
		select {
		case indexer.wakeup <- struct{}{}:
		default:
		}
	}
}

func (indexer *workspaceSearchIndexer) Start() {
	indexer.mu.Lock()
	defer indexer.mu.Unlock()
	if indexer.stop != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	indexer.stop, indexer.done = cancel, make(chan struct{})
	go runGuarded(indexer.app, "search Korean warm-up", func() { warmSearchKorean(indexer.app) })
	go runGuardedLoop(ctx, indexer.app, "search index runner", indexer.done, func(ctx context.Context, done chan struct{}) {
		defer close(done)
		ticker := time.NewTicker(workspaceSearchIndexInterval)
		defer ticker.Stop()
		for {
			began := time.Now()
			indexer.runTurn(ctx)
			indexer.mergeIndex(ctx)
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			case <-indexer.wakeup:
				wait := max(workspaceSearchIndexSettle, workspaceSearchIndexMinTurn-time.Since(began))
				select {
				case <-ctx.Done():
					return
				case <-time.After(wait):
				}
			}
		}
	})
}

func (indexer *workspaceSearchIndexer) Shutdown(ctx context.Context) error {
	indexer.mu.Lock()
	stop, done := indexer.stop, indexer.done
	indexer.stop, indexer.done = nil, nil
	indexer.mu.Unlock()
	if stop == nil {
		return nil
	}
	stop()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// runTurn settles a window of what waits in each workspace, so none waits
// behind a large one, and goes round again only while a backlog is larger
// than a window and settling; pages changed again meanwhile, and a
// workspace whose pages fail, are left for the next turn.
func (indexer *workspaceSearchIndexer) runTurn(ctx context.Context) {
	failed := map[string]bool{}
	for ctx.Err() == nil {
		workspaces := []string{}
		if err := indexer.app.DB().NewQuery(`
			SELECT [[workspace_id]] FROM {{leafen_search_dirty}}
			GROUP BY [[workspace_id]] ORDER BY MIN([[enqueued_at]]) LIMIT {:limit}
		`).Bind(dbx.Params{"limit": workspaceSearchIndexWorkspaces + len(failed)}).Column(&workspaces); err != nil {
			indexer.app.Logger().Warn("search index: reading what waits failed", "error", err)
			return
		}
		backlog := false
		for _, workspaceID := range workspaces {
			if failed[workspaceID] || ctx.Err() != nil {
				continue
			}
			if ready, _ := indexer.workspaces.ready(workspaceID, time.Now()); !ready {
				failed[workspaceID] = true
				continue
			}
			settled, more, err := indexer.settleWorkspace(workspaceID)
			if err != nil {
				failed[workspaceID] = true
				indexer.app.Logger().Warn("search index: settling pages failed", "workspaceId", workspaceID, "error", err)
			}
			backlog = backlog || (more && settled > 0)
		}
		if !backlog {
			return
		}
	}
}

// settleWorkspace settles a window of a workspace's waiting pages under its
// stripe, let go of however it ends: held after a defect, it kept the
// indexer, started again after its rest, waiting on it for good, and no page
// of any workspace was indexed until the server started again. A defect past
// any one page's work is the workspace's failure, which rests while the
// others go on.
func (indexer *workspaceSearchIndexer) settleWorkspace(workspaceID string) (settled int, more bool, err error) {
	stripe := workspaceSearchStripe(workspaceID)
	stripe.Lock()
	defer stripe.Unlock()
	returned, err := guardedReturn(indexer.app, "search index", func() (err error) {
		settled, more, err = drainWorkspaceSearchProjection(indexer.app, workspaceID, true, 0)
		return err
	})
	if now := time.Now(); returned {
		indexer.workspaces.made(workspaceID, now, now)
	} else {
		indexer.workspaces.rest(workspaceID, now)
	}
	return settled, more, err
}

// workspaceSearchBacklog is whether more of a workspace's pages wait for the
// index than a turn settles: a big change is still being indexed, and a
// search may miss some of it, which the screen and agents are told
// (2026-10-15: indexing waits for people's edits, and after a big import it
// takes a while).
func workspaceSearchBacklog(app core.App, workspaceID string) bool {
	var waiting int
	// dropped read: unread, search isn't taken as behind and reads as it stands
	if err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM (SELECT 1 FROM {{leafen_search_dirty}} [[dirty]] WHERE [[workspace_id]] = {:workspaceId}` +
		searchDirtyPublished("[[dirty]]") + ` LIMIT {:limit})
	`).Bind(dbx.Params{"workspaceId": workspaceID, "limit": workspaceSearchProjectionWindow + 1}).Row(&waiting); err != nil {
		return false
	}
	return waiting > workspaceSearchProjectionWindow
}

// searchDirtyPublished leaves out of what the index settles the pages an
// import is still making: no one finds them before they are put in place,
// and putting them in place marks them again (publishWorkspaceArchiveImport).
// Settled as an import wrote them, a long page was read whole for the index
// after each turn of its import — a second copy of its document beside the
// import's own, and the copy the import kept for its next turn taken from it,
// so the import read the page again too (2026-12-21: a 10,000-paragraph page
// moved into a 512 MiB server ended it). Their marks wait meanwhile.
func searchDirtyPublished(dirty string) string {
	return ` AND NOT EXISTS (SELECT 1 FROM {{leafen_pages}} [[making]] WHERE [[making]].[[id]] = ` + dirty +
		`.[[page_id]] AND [[making]].[[notion_import_staging]] = TRUE)`
}
