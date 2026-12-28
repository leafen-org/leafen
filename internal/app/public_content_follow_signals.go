package app

import (
	"encoding/json"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What tells a page visitors follow (public_content_follows.go) that it
// changed: the text its room takes from who is writing, and the server's own;
// a change committed to its graph, or to one it reads (the linked databases,
// relations and rollups of ygo_room_graph_readers.go); its workspace's page
// list, for its name and look and whether it is in the trash; sharing changed
// in its workspace; and, a while later, any other change in the workspace,
// for what it shows of other pages. One look a quarter of a second does for
// all of them, and none is made while no visitor follows a page.

const publicContentFollowLookEvery = 250 * time.Millisecond

// publicContentStanding is that a source shows a page: where, until when, and
// the page's own name and look.
type publicContentStanding struct {
	workspaceID string
	expires     time.Time
	record      publicContentMark
}

func publicContentStandingOf(app core.App, source publicContentFollowSource, now time.Time) (publicContentStanding, error) {
	request := source.request()
	authorization, _, page, err := authorizePublicContentPage(app, &request, source.secret, now)
	if err != nil {
		return publicContentStanding{}, err
	}
	response, err := pageRecordResponseWithWiki(app, page)
	if err != nil {
		return publicContentStanding{}, err
	}
	record, err := publicContentPageMark(response)
	return publicContentStanding{workspaceID: authorization.WorkspaceID, expires: authorization.Expires, record: record}, err
}

// publicContentFollowsNow are the follows of the server, nil while no visitor
// ever followed a page.
func publicContentFollowsNow(app core.App) *publicContentFollows {
	follows, _ := app.Store().Get(publicContentFollowsStoreKey).(*publicContentFollows)
	return follows
}

// publicPagesHearText has a page read for its visitors once its text changed.
func publicPagesHearText(app core.App, pageID string) {
	if follows := publicContentFollowsNow(app); follows != nil {
		follows.readWhere(func(follow *publicContentFollow) bool { return follow.source.pageID == pageID })
	}
}

// publicPagesHearSharing has the pages of a workspace read for their visitors
// once sharing there changed.
func publicPagesHearSharing(app core.App, workspaceID string) {
	if follows := publicContentFollowsNow(app); follows != nil {
		follows.readWhere(func(follow *publicContentFollow) bool { return follow.workspaceID == workspaceID })
	}
}

// publicPagesHearViewLinks has the pages open at view links read once one is
// revoked.
func publicPagesHearViewLinks(app core.App) {
	if follows := publicContentFollowsNow(app); follows != nil {
		follows.readWhere(func(follow *publicContentFollow) bool { return follow.source.kind == publicContentSourceView })
	}
}

// publicPagesHearGraph keeps a page whose graph a committed change changed for
// the next look.
func publicPagesHearGraph(app core.App, pageID string) {
	follows := publicContentFollowsNow(app)
	if follows == nil {
		return
	}
	follows.mu.Lock()
	defer follows.mu.Unlock()
	if len(follows.pages) > 0 {
		follows.changed[pageID] = struct{}{}
	}
}

func (follows *publicContentFollows) readWhere(named func(*publicContentFollow) bool) {
	follows.mu.Lock()
	defer follows.mu.Unlock()
	now := time.Now()
	for _, follow := range follows.pages {
		if named(follow) {
			follow.readBy(now)
		}
	}
}

// publicContentFollowRevisions are how far a workspace's content and page list
// had come at a look.
type publicContentFollowRevisions struct {
	Content int64 `db:"revision"`
	List    int64 `db:"page_list_revision"`
}

// lookOn looks until no visitor follows a page.
func (follows *publicContentFollows) lookOn() {
	seen := map[string]publicContentFollowRevisions{}
	ticker := time.NewTicker(publicContentFollowLookEvery)
	defer ticker.Stop()
	for range ticker.C {
		follows.mu.Lock()
		if len(follows.pages) == 0 {
			follows.looking = false
			clear(follows.changed)
			follows.mu.Unlock()
			return
		}
		changed := follows.changed
		follows.changed = map[string]struct{}{}
		pages, workspaces := map[string]struct{}{}, map[string]struct{}{}
		for source, follow := range follows.pages {
			pages[source.pageID] = struct{}{}
			if follow.workspaceID != "" {
				workspaces[follow.workspaceID] = struct{}{}
			}
		}
		follows.mu.Unlock()
		runGuarded(follows.app, "public content follow look", func() {
			follows.lookAtGraphs(workspaceExportSortedKeys(pages), changed)
			follows.lookAtWorkspaces(workspaceExportSortedKeys(workspaces), seen)
		})
	}
}

// lookAtGraphs has the followed pages read whose own graph changed, or one
// theirs reads; a row's page follows the page that holds its database.
func (follows *publicContentFollows) lookAtGraphs(pages []string, changed map[string]struct{}) {
	if len(changed) == 0 {
		return
	}
	holders, readers, err := graphReaderRooms(follows.app, pages)
	var reading map[string]struct{}
	if err == nil {
		reading, err = graphReaderPagesReading(follows.app, readers, changed)
	}
	if err != nil {
		// Its workspace's own revision has a page read a while later all the same.
		follows.app.Logger().Warn("which followed public pages a change reaches wasn't read", "error", err.Error())
		return
	}
	moved := func(page string) bool {
		_, own := changed[page]
		_, reads := reading[page]
		return own || reads
	}
	follows.readWhere(func(follow *publicContentFollow) bool {
		page := follow.source.pageID
		return moved(page) || holders[page] != "" && moved(holders[page])
	})
}

// lookAtWorkspaces asks the followed pages of a workspace whose page list
// moved whether they stand as they did, and has those of one that changed at
// all read a while later.
func (follows *publicContentFollows) lookAtWorkspaces(workspaces []string, seen map[string]publicContentFollowRevisions) {
	if len(workspaces) == 0 {
		return
	}
	encoded, err := json.Marshal(workspaces)
	if err != nil {
		return
	}
	rows := []struct {
		WorkspaceID string `db:"workspace_id"`
		publicContentFollowRevisions
	}{}
	// dropped read: a look only; unread, the next look reads them again
	if err := follows.app.DB().NewQuery(`
		SELECT [[workspace_id]], [[revision]], [[page_list_revision]] FROM {{leafen_workspace_content_revisions}}
		WHERE [[workspace_id]] IN (SELECT [[value]] FROM json_each({:workspaces}))
	`).Bind(dbx.Params{"workspaces": string(encoded)}).All(&rows); err != nil {
		return
	}
	now := time.Now()
	follows.mu.Lock()
	defer follows.mu.Unlock()
	for _, row := range rows {
		before, known := seen[row.WorkspaceID]
		seen[row.WorkspaceID] = row.publicContentFollowRevisions
		if !known || before == row.publicContentFollowRevisions {
			continue
		}
		for _, follow := range follows.pages {
			if follow.workspaceID != row.WorkspaceID {
				continue
			}
			if before.List != row.List && now.Before(follow.standsAt) {
				follow.standsAt = now
				follow.woken()
			}
			follow.readBy(now.Add(publicContentFollowLater))
		}
	}
}
