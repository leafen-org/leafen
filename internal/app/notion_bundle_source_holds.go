package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A move from another tool's bundle reads the workspace the bundle went into
// (notion_bundle_sources.go), so what the bundle holds is known there, where a
// move from Notion can't know it before asking: whether it has comments at
// all, and the order each of its databases' views shows their rows in. A move
// asks a bundle only what it holds: one without comments has no comments step
// (none to say it moves, none to stop), and none reports an order of rows its
// source didn't give, as the views take the bundle's
// (notion_bundle_row_orders.go) (2026-12-09: a Bear export, with no comments,
// showed "댓글 가져오는 중…" and "댓글은 그만 옮기기"; an Evernote export,
// whose notebooks list notes in their own order, warned that the tool didn't
// give a hand-set one).

// moveSourceHolds is what a move's source may hold, as far as the move asks.
type moveSourceHolds struct {
	// bundle: the source is another tool's bundle, which the rest describe;
	// a move from Notion may hold both.
	bundle   bool
	comments bool
}

// holdsComments says whether the move asks its source for comments.
func (holds moveSourceHolds) holdsComments() bool {
	return !holds.bundle || holds.comments
}

// keepsRowOrders says whether the source keeps the order its views show their
// rows in to itself, as Notion's API does.
func (holds moveSourceHolds) keepsRowOrders() bool {
	return !holds.bundle
}

// moveSourceHoldsOf reads what a migration's source holds; a move from Notion,
// a plain import (no migration) and a source that can't be read are taken
// to hold everything, as before a bundle was known.
func moveSourceHoldsOf(app core.App, migrationID string) moveSourceHolds {
	all := moveSourceHolds{}
	if migrationID == "" {
		return all
	}
	var staging string
	// dropped read: unread, the move asks for everything as a move from Notion does
	if err := app.DB().NewQuery(`
		SELECT [[bundle]].[[staging_workspace_id]] FROM {{leafen_bundle_import_sources}} AS [[bundle]]
		JOIN {{leafen_notion_migrations}} AS [[migration]] ON [[migration]].[[connection_id]] = [[bundle]].[[connection_id]]
		WHERE [[migration]].[[id]] = {:id}
	`).Bind(dbx.Params{"id": migrationID}).Row(&staging); err != nil || staging == "" {
		return all
	}
	comments := false
	// dropped read: unread, the move asks for everything as a move from Notion does
	if err := app.DB().NewQuery(`SELECT EXISTS(SELECT 1 FROM {{leafen_comments}} WHERE [[workspace_id]] = {:workspace})`).
		Bind(dbx.Params{"workspace": staging}).Row(&comments); err != nil {
		return all
	}
	return moveSourceHolds{bundle: true, comments: comments}
}
