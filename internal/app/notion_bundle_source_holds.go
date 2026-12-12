package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A move from another tool's bundle reads the workspace the bundle went into
// (notion_bundle_sources.go), so what the bundle holds is known there, where a
// move from Notion can't know it before asking: whether it has comments at
// all, and whether any of its databases' views keeps an order people put the
// rows in by hand. A move asks a bundle only what it holds: one without
// comments has no comments step (none to say it moves, none to stop), and one
// whose views keep no hand-set order reports no order its source didn't give
// (2026-12-09: a Bear export, with no comments, showed "댓글 가져오는 중…"
// and "댓글은 그만 옮기기"; an Evernote export, whose notebooks list notes
// in their own order, warned that the tool didn't give a hand-set one).

// moveSourceHolds is what a move's source may hold, as far as the move asks.
type moveSourceHolds struct {
	// bundle: the source is another tool's bundle, which the rest describe;
	// a move from Notion may hold both.
	bundle    bool
	comments  bool
	rowOrders bool
}

// holdsComments says whether the move asks its source for comments.
func (holds moveSourceHolds) holdsComments() bool {
	return !holds.bundle || holds.comments
}

// holdsRowOrders says whether a view of the source may keep rows in an order set by hand.
func (holds moveSourceHolds) holdsRowOrders() bool {
	return !holds.bundle || holds.rowOrders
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
	held := struct {
		Comments  bool `db:"comments"`
		RowOrders bool `db:"row_orders"`
	}{}
	// dropped read: unread, the move asks for everything as a move from Notion does
	if err := app.DB().NewQuery(`
		SELECT
			EXISTS(SELECT 1 FROM {{leafen_comments}} WHERE [[workspace_id]] = {:workspace}) AS [[comments]],
			EXISTS(SELECT 1 FROM {{leafen_database_views}} WHERE [[workspace_id]] = {:workspace}
				AND json_valid([[config]]) AND json_array_length(COALESCE(json_extract([[config]], '$.rowOrder'), '[]')) > 0) AS [[row_orders]]
	`).Bind(dbx.Params{"workspace": staging}).One(&held); err != nil {
		return all
	}
	return moveSourceHolds{bundle: true, comments: held.Comments, rowOrders: held.RowOrders}
}
