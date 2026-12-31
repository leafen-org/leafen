package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
)

// The upkeep settles the queued pages of the share graphs: a page whose
// parent is in a graph joins it, to be expanded with the pages under it, and
// any other page leaves it with the pages under it. A database page sits under the page holding its database. Page changes
// arrive through requests and jobs, so the upkeep wakes after each write
// request and each window of a job, and also looks for work now and then.

const (
	publicShareGraphUpkeepRunnerStoreKey = "leafenPublicShareGraphUpkeepRunner"
	publicShareGraphUpkeepWakeHandlerID  = "leafenPublicShareGraphUpkeepWake"
	publicShareGraphUpkeepBurst          = 64
	publicShareGraphUpkeepTurnDelay      = time.Millisecond
	publicShareGraphUpkeepFailureDelay   = time.Second
	publicShareGraphUpkeepIdlePoll       = 30 * time.Second
	publicShareGraphChildWindow          = 256
	errorCodePublicShareGraphUpkeep      = "LEAFEN_PUBLIC_SHARE_GRAPH_UPKEEP_FAILED"
)

type storedPublicShareGraphJob struct {
	LinkID string `db:"share_link_id"`
	PageID string `db:"page_id"`
}

type storedPublicShareGraphLink struct {
	WorkspaceID     string `db:"workspace_id"`
	OwnerID         string `db:"owner_id"`
	RootPageID      string `db:"root_page_id"`
	RootContainerID string `db:"root_container_id"`
	SourceRevision  int    `db:"source_revision"`
	Enabled         bool   `db:"enabled"`
}

// publicShareGraphRests are the queued pages the upkeep goes past a while in
// a graph, each having failed there (runner_item_rests.go), and
// publicShareGraphExpansionRests those that joined one, to be expanded.
func publicShareGraphRests(app core.App) *itemRests {
	return runnerItemRests(app, "public share graph", publicShareGraphUpkeepFailureDelay)
}

func publicShareGraphExpansionRests(app core.App) *itemRests {
	return runnerItemRests(app, "public share graph expansion", publicShareGraphUpkeepFailureDelay)
}

// advancePublicShareGraphUpkeep settles one queued page, or else expands one
// page that joined a graph, and reports whether it found work.
func advancePublicShareGraphUpkeep(ctx context.Context, app core.App) (bool, error) {
	worked, job, rests := false, storedPublicShareGraphJob{}, publicShareGraphRests(app)
	err := runGuardedTransaction(app, "public share upkeep", func(txApp core.App) error {
		now, params := time.Now(), dbx.Params{}
		err := rests.pick(itemRestKeySQL("[[share_link_id]]", "[[page_id]]"), params, now, func(among string) error {
			return txApp.DB().NewQuery(`
				SELECT [[share_link_id]], [[page_id]] FROM {{leafen_public_share_graph_jobs}}
				INDEXED BY [[idx_leafen_public_share_graph_jobs_ready]]
				WHERE 1` + among + `
				ORDER BY [[queued_at]], [[share_link_id]], [[page_id]] LIMIT 1
			`).WithContext(ctx).Bind(params).One(&job)
		})
		if err == nil {
			worked = true
			return settlePublicShareGraphPage(ctx, txApp, job)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		rests = publicShareGraphExpansionRests(app)
		err = rests.pick(itemRestKeySQL("[[member]].[[share_link_id]]", "[[member]].[[page_id]]"), params, now, func(among string) error {
			return txApp.DB().NewQuery(`
				SELECT [[member]].[[share_link_id]], [[member]].[[page_id]]
				FROM {{leafen_public_share_graph_memberships}} [[member]]
					INDEXED BY [[idx_leafen_public_share_graph_building]]
				JOIN {{leafen_public_share_links}} [[link]] ON [[link]].[[id]] = [[member]].[[share_link_id]]
					AND [[link]].[[source_revision]] = [[member]].[[source_revision]] AND [[link]].[[enabled]] = 1
				WHERE [[member]].[[state]] = 'building'` + among + `
				LIMIT 1
			`).WithContext(ctx).Bind(params).One(&job)
		})
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		worked = true
		return expandPublicShareGraphPage(ctx, txApp, job)
	})
	if worked && ctx.Err() == nil {
		if key := itemRestKey(job.LinkID, job.PageID); err != nil {
			rests.failed(key, err, time.Now())
		} else {
			rests.done(key)
		}
	}
	return worked, err
}

func loadPublicShareGraphLink(ctx context.Context, app core.App, linkID string) (storedPublicShareGraphLink, bool, error) {
	link := storedPublicShareGraphLink{}
	err := app.DB().NewQuery(`
		SELECT [[link]].[[workspace_id]], [[workspace]].[[owner]] AS [[owner_id]], [[link]].[[root_page_id]],
			[[link]].[[root_container_id]], [[link]].[[source_revision]], [[link]].[[enabled]]
		FROM {{leafen_public_share_links}} [[link]]
		JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[link]].[[workspace_id]]
		WHERE [[link]].[[id]] = {:linkId}
	`).WithContext(ctx).Bind(dbx.Params{"linkId": linkID}).One(&link)
	if errors.Is(err, sql.ErrNoRows) {
		return link, false, nil
	}
	return link, err == nil, err
}

// settlePublicShareGraphPage puts a queued page in its graph when the page it
// sits under is there, and takes it out, with the pages under it, when not. Under the page holding a database published alone, only that
// database's rows are (public_database_root.go).
func settlePublicShareGraphPage(ctx context.Context, app core.App, job storedPublicShareGraphJob) error {
	link, found, err := loadPublicShareGraphLink(ctx, app, job.LinkID)
	if err != nil {
		return err
	}
	params := dbx.Params{
		"linkId": job.LinkID, "pageId": job.PageID, "rootPageId": link.RootPageID, "rootContainerId": link.RootContainerID,
		"workspaceId": link.WorkspaceID, "ownerId": link.OwnerID, "revision": link.SourceRevision,
		"now": time.Now().UTC().Format(time.RFC3339Nano), "queuedAt": time.Now().UnixMilli(),
	}
	if found && link.Enabled && job.PageID != link.RootPageID {
		belongs := 0
		if err := app.DB().NewQuery(`
			SELECT COUNT(*) FROM {{leafen_pages}} [[page]] WHERE [[page]].[[id]] = {:pageId} AND ` + publicShareGraphBelongsSQL("[[page]]") + `
		`).WithContext(ctx).Bind(params).Row(&belongs); err != nil {
			return err
		}
		if belongs > 0 {
			err = insertPublicShareGraphMember(ctx, app, params)
		} else {
			err = removePublicShareGraphMember(ctx, app, params)
		}
		if err != nil {
			return err
		}
	}
	_, err = app.DB().NewQuery(`
		DELETE FROM {{leafen_public_share_graph_jobs}} WHERE [[share_link_id]] = {:linkId} AND [[page_id]] = {:pageId}
	`).WithContext(ctx).Bind(params).Execute()
	return err
}

// publicShareGraphBelongsSQL holds for a page, the alias, that belongs in the
// graph of the link {:linkId} at {:revision}: a live page of its workspace
// {:workspaceId} whose sharing isn't unlinked, under a page that is there.
func publicShareGraphBelongsSQL(page string) string {
	return `(` + page + `.[[workspace]] = {:workspaceId} AND ` + page + `.[[owner]] = {:ownerId} AND NOT ` + pageInTrashSQL(page) + `
		AND ` + page + `.[[notion_import_staging]] = 0
		AND NOT EXISTS (SELECT 1 FROM {{leafen_page_share_unlinks}} [[unlink]] WHERE [[unlink]].[[page_id]] = ` + page + `.[[id]])
		AND EXISTS (
			SELECT 1 FROM {{leafen_public_share_graph_memberships}} [[parent]]
			WHERE [[parent]].[[share_link_id]] = {:linkId} AND [[parent]].[[page_id]] = ` + pageAncestryParentSQL(page) + `
				AND [[parent]].[[source_revision]] = {:revision}
		)
		AND ({:rootContainerId} = '' OR ` + pageAncestryParentSQL(page) + ` != {:rootPageId} OR ` + publicDatabaseRootRowSQL(page) + `))`
}

// insertPublicShareGraphMember puts a page in a graph, or gives one there its
// position as it is now, and the pages under it theirs
// (public_share_graph_order.go).
func insertPublicShareGraphMember(ctx context.Context, app core.App, params dbx.Params) error {
	linkID, _ := params["linkId"].(string)
	pageID, _ := params["pageId"].(string)
	revision, _ := params["revision"].(int)
	before, err := publicShareGraphMemberPosition(ctx, app, linkID, pageID)
	if err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(publicShareGraphMemberSQL()).WithContext(ctx).Bind(params).Execute(); err != nil {
		return err
	}
	after, err := publicShareGraphMemberPosition(ctx, app, linkID, pageID)
	if err != nil {
		return err
	}
	return rekeyPublicShareGraphSubtree(ctx, app, linkID, revision, before, after)
}

// removePublicShareGraphMember takes a page out of a graph with the pages
// under it (dropPublicShareGraphSubtree), and queues any page still there that
// sits under it now, its position not worked out since it was put there.
func removePublicShareGraphMember(ctx context.Context, app core.App, params dbx.Params) error {
	linkID, _ := params["linkId"].(string)
	pageID, _ := params["pageId"].(string)
	if err := dropPublicShareGraphSubtree(ctx, app, linkID, pageID); err != nil {
		return err
	}
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_public_share_graph_jobs}} ([[share_link_id]], [[page_id]], [[queued_at]])
		SELECT [[member]].[[share_link_id]], [[member]].[[page_id]], {:queuedAt}
		FROM {{leafen_public_share_graph_memberships}} [[member]]
		WHERE [[member]].[[share_link_id]] = {:linkId}
			AND [[member]].[[page_id]] IN (` + publicShareGraphChildrenSQL("{:pageId}") + `)
		ON CONFLICT ([[share_link_id]], [[page_id]]) DO NOTHING
	`).WithContext(ctx).Bind(params).Execute()
	return err
}

// publicShareGraphChildrenSQL lists the pages under a page in the published
// page graph: its sub-pages, the pages of wikis that sit under it and the
// pages of the other databases it holds. A database's pages sit on the page
// holding their data source and a wiki page's sub-pages in its own data
// source, so each list is looked up by those keys and reads only the pages
// under the page; sub-pages and wikis are read by their page's index whatever
// order the statement asks for or however few wikis the server has
// (2026-11-08: by the data source alone, unlinking a page's sharing read
// every database page of the server).
func publicShareGraphChildrenSQL(parent string) string {
	return `SELECT [[id]] FROM {{leafen_pages}} INDEXED BY [[idx_leafen_pages_parent_source_lookup]]
			WHERE [[parent_id]] = ` + parent + ` AND [[data_source_id]] = ''
		UNION ALL
		SELECT [[wiki_child]].[[id]] FROM {{leafen_data_sources}} [[wiki_child_source]]
			INDEXED BY [[idx_leafen_data_sources_page_id_lookup]]
		JOIN {{leafen_database_rows}} [[wiki_child]] ON [[wiki_child]].[[owner]] = [[wiki_child_source]].[[owner]]
			AND [[wiki_child]].[[page_id]] = [[wiki_child_source]].[[page_id]]
			AND [[wiki_child]].[[data_source_id]] = [[wiki_child_source]].[[id]] AND [[wiki_child]].[[subitem_parent_id]] = ''
		WHERE [[wiki_child_source]].[[page_id]] = ` + parent + ` AND [[wiki_child_source]].[[wiki]] = 1
			AND [[wiki_child_source]].[[id]] NOT IN (` + heldDatabaseSourcesSQL + `)
		UNION ALL
		SELECT [[wiki_child]].[[id]] FROM {{leafen_database_rows}} [[wiki_parent]]
		CROSS JOIN {{leafen_data_sources}} [[wiki_child_source]] ON [[wiki_child_source]].[[id]] = [[wiki_parent]].[[data_source_id]]
			AND [[wiki_child_source]].[[wiki]] = 1
		JOIN {{leafen_database_rows}} [[wiki_child]] INDEXED BY [[idx_leafen_database_rows_subitem_order]]
			ON [[wiki_child]].[[owner]] = [[wiki_parent]].[[owner]] AND [[wiki_child]].[[page_id]] = [[wiki_parent]].[[page_id]]
			AND [[wiki_child]].[[data_source_id]] = [[wiki_parent]].[[data_source_id]]
			AND [[wiki_child]].[[subitem_parent_id]] = [[wiki_parent]].[[id]]
		WHERE [[wiki_parent]].[[id]] = ` + parent + `
		UNION ALL
		SELECT [[database_child]].[[id]] FROM {{leafen_data_sources}} [[database_child_source]]
		JOIN {{leafen_database_rows}} [[database_child]] ON [[database_child]].[[owner]] = [[database_child_source]].[[owner]]
			AND [[database_child]].[[page_id]] = [[database_child_source]].[[page_id]]
			AND [[database_child]].[[data_source_id]] = [[database_child_source]].[[id]]
		WHERE [[database_child_source]].[[page_id]] = ` + parent + ` AND [[database_child_source]].[[wiki]] = 0
			AND [[database_child_source]].[[id]] NOT IN (` + heldDatabaseSourcesSQL + `)
		UNION ALL ` + heldDatabaseTopRowsSQL(parent)
}

// publicShareGraphLiveChildrenSQL lists, by id after {:afterId}, up to
// {:limit} live pages under the page {:parentId} in the published page graph
// of the workspace {:workspaceId} owned by {:ownerId}. A page whose sharing
// is unlinked from its parent's leaves the graphs above it, with the pages
// under it, an unlinked page keeping its own general access. The pages
// under the page lead the join (2026-11-08: led by the workspace's pages in id
// order, each window read every page of the workspace after {:afterId}).
func publicShareGraphLiveChildrenSQL() string {
	return publicShareGraphLiveChildrenOf(publicShareGraphChildrenSQL("{:parentId}"))
}

// publicShareGraphLiveChildrenOf is publicShareGraphLiveChildrenSQL of the
// pages a query lists.
func publicShareGraphLiveChildrenOf(listed string) string {
	return `SELECT [[child]].[[id]] FROM (` + listed + `) [[child]]
		CROSS JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[child]].[[id]]
		WHERE [[page]].[[workspace]] = {:workspaceId} AND [[page]].[[owner]] = {:ownerId}
			AND [[page]].[[notion_import_staging]] = 0 AND NOT ` + pageInTrashSQL("[[page]]") + ` AND [[child]].[[id]] > {:afterId}
			AND NOT EXISTS (SELECT 1 FROM {{leafen_page_share_unlinks}} [[unlink]] WHERE [[unlink]].[[page_id]] = [[child]].[[id]])
		ORDER BY [[child]].[[id]] LIMIT {:limit}`
}

// expandPublicShareGraphPage puts the live pages under a page that joined a
// graph in it, its sub-pages and database pages, to be expanded in turn, and
// marks the page complete.
func expandPublicShareGraphPage(ctx context.Context, app core.App, job storedPublicShareGraphJob) error {
	link, found, err := loadPublicShareGraphLink(ctx, app, job.LinkID)
	if err != nil || !found {
		return err
	}
	params := dbx.Params{
		"linkId": job.LinkID, "parentId": job.PageID, "rootPageId": link.RootPageID, "rootContainerId": link.RootContainerID,
		"workspaceId": link.WorkspaceID, "ownerId": link.OwnerID, "revision": link.SourceRevision,
		"now": time.Now().UTC().Format(time.RFC3339Nano), "limit": publicShareGraphChildWindow,
	}
	// The page holding a database published alone takes in its rows alone.
	childrenSQL := publicShareGraphLiveChildrenSQL()
	if link.RootContainerID != "" && job.PageID == link.RootPageID {
		childrenSQL = publicShareGraphLiveChildrenOf(publicDatabaseRootChildrenSQL())
	}
	cursor := ""
	for {
		params["afterId"] = cursor
		children := []publicMutationRoutingPage{}
		if err := app.DB().NewQuery(childrenSQL).WithContext(ctx).Bind(params).All(&children); err != nil {
			return err
		}
		for _, child := range children {
			params["pageId"] = child.ID
			if err := insertPublicShareGraphMember(ctx, app, params); err != nil {
				return err
			}
		}
		if len(children) < publicShareGraphChildWindow {
			break
		}
		cursor = children[len(children)-1].ID
	}
	params["pageId"] = job.PageID
	_, err = app.DB().NewQuery(`
		UPDATE {{leafen_public_share_graph_memberships}} SET [[state]] = 'complete', [[updated_at]] = {:now}
		WHERE [[share_link_id]] = {:linkId} AND [[page_id]] = {:pageId} AND [[source_revision]] = {:revision}
	`).WithContext(ctx).Bind(params).Execute()
	return err
}

type publicShareGraphUpkeepRunner struct {
	app  core.App
	wake chan struct{}

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

func newPublicShareGraphUpkeepRunner(app core.App) *publicShareGraphUpkeepRunner {
	return &publicShareGraphUpkeepRunner{app: app, wake: make(chan struct{}, 1)}
}

func (runner *publicShareGraphUpkeepRunner) Start() {
	runner.mu.Lock()
	defer runner.mu.Unlock()
	if runner.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	runner.cancel = cancel
	runner.done = make(chan struct{})
	go runGuardedLoop(ctx, runner.app, "public share upkeep runner", runner.done, runner.run)
}

func (runner *publicShareGraphUpkeepRunner) Shutdown(ctx context.Context) error {
	runner.mu.Lock()
	cancel, done := runner.cancel, runner.done
	runner.cancel, runner.done = nil, nil
	runner.mu.Unlock()
	if cancel == nil {
		return nil
	}
	cancel()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("%s: %w", errorCodePublicShareGraphUpkeep, ctx.Err())
	}
}

func (runner *publicShareGraphUpkeepRunner) notify() {
	select {
	case runner.wake <- struct{}{}:
	default:
	}
}

// wakePublicShareGraphUpkeep has the upkeep look for work now, for a change
// that came by no request.
func wakePublicShareGraphUpkeep(app core.App) {
	if runner, ok := app.Store().Get(publicShareGraphUpkeepRunnerStoreKey).(*publicShareGraphUpkeepRunner); ok {
		runner.notify()
	}
}

func (runner *publicShareGraphUpkeepRunner) run(ctx context.Context, done chan struct{}) {
	defer close(done)
	checked, went := false, false
	for {
		// Once a start: pages a graph holds that aren't in it any more (public_share_graph_strays.go).
		if !checked {
			err := dropPublicShareGraphStrays(ctx, runner.app)
			if ctx.Err() != nil {
				return
			}
			if checked = err == nil; err != nil {
				logRunnerTurnError(runner.app, errorCodePublicShareGraphUpkeep, "public.share-graph.strays", err)
			}
		}
		turns, hasMore, err := runner.advanceBurst(ctx)
		if went = went || turns > 0; went && !hasMore && err == nil {
			// A page just found to be on a site is on the web by it from now on.
			takeLinksHearSites(runner.app)
			went = false
		}
		wait := publicShareGraphUpkeepIdlePoll
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			logRunnerTurnError(runner.app, errorCodePublicShareGraphUpkeep, "public.share-graph.upkeep", err)
			wait = publicShareGraphUpkeepFailureDelay
		} else if hasMore {
			wait = publicShareGraphUpkeepTurnDelay
		} else {
			now := time.Now()
			for _, rests := range []*itemRests{
				publicShareGraphRests(runner.app), publicShareGraphExpansionRests(runner.app), pageShareAccessNoticeRests(runner.app),
			} {
				wait = rests.wait(wait, now)
			}
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-runner.wake:
			timer.Stop()
		case <-timer.C:
		}
	}
}

// advanceBurst settles queued graph pages first, then the effects of
// sharing changes (advancePublicMutationEffect), which start new graphs. It
// says how many turns did something, and whether there is more to do.
func (runner *publicShareGraphUpkeepRunner) advanceBurst(ctx context.Context) (int, bool, error) {
	for turn := 0; turn < publicShareGraphUpkeepBurst; turn++ {
		// Woken after each of the setup screen's calls: the first setup's
		// claim first (write_lane_first_setup.go).
		waitForFirstSetup(ctx)
		worked, err := advancePublicShareGraphUpkeep(ctx, runner.app)
		if err != nil {
			return turn, false, err
		}
		if !worked {
			worked, err = advancePublicMutationEffect(ctx, runner.app)
		}
		if err == nil && !worked {
			worked, err = advancePageShareAccessNotice(ctx, runner.app)
		}
		if err != nil || !worked {
			return turn, false, err
		}
	}
	return publicShareGraphUpkeepBurst, true, nil
}

func registerPublicShareGraphUpkeepWake(event *core.ServeEvent, runner *publicShareGraphUpkeepRunner) {
	event.Router.Bind(&hook.Handler[*core.RequestEvent]{
		Id: publicShareGraphUpkeepWakeHandlerID,
		Func: func(request *core.RequestEvent) error {
			err := request.Next()
			// A change may have queued work; a read, sent as a POST too (requestReads), queued none.
			if !requestReads(request.Request) {
				runner.notify()
			}
			return err
		},
	})
}
