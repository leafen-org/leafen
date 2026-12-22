package app

import (
	"context"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A database page's last edited time is its row page's (leafen_database_row_pages):
// its page's '마지막 편집', its database's last edited time property, the
// Public API's last_edited_time, backlinks and MCP all read that one value.
// A value written to its row moves it (the row's own time, copied by its
// trigger); so does its body changed (a paragraph added to its body
// minutes after it was made moves its API last_edited_time and its
// backlinks' and fetch's time to the edit) — by its socket's text (noteDatabaseRowBodyChangeAt) or by its
// content graph, a block made, changed or taken out through MCP or the
// editor, made or changed through the Public API (notePageContentEdited). A
// block the Public API takes out or brings back, and nothing else, keeps it
// (noteRowPageBodyKept).

// A database page's body changed tells the views open on its database at
// once, as a change of its icon does (announceDatabaseRowPageChange), so
// what they draw of the body follows — the lined or empty page a row without
// an icon shows, and its last edited time — in a table, board, gallery, list,
// timeline or calendar alike (an open table's row turns lined within seconds
// of a paragraph written to its page elsewhere, and empty when it is taken
// out, its last edited time moving with a block written and staying for one
// the API takes out). Before, they
// showed it only once read again. A change of blocks tells every time, one
// that keeps the time too; its socket's text, which leaves its blocks, tells
// when its last edited minute moves on or when it changes words those views
// draw (rowPageBodyWordsDrawn), which their row's body revision has them
// read again.

// noteRowPageBodyEdited moves a database page's last edited time on to now
// after its body changed, with its body revision, as its socket's text does,
// and tells its database's views; a page that is no database page's, or one
// an import is still bringing in (which keeps the time it came with, and
// whose views read it again when it ends), stays as it is.
func noteRowPageBodyEdited(ctx context.Context, app core.App, pageID string) error {
	return noteRowPageBodyChange(ctx, app, pageID, time.Now().UTC().UnixMilli())
}

// noteRowPageBodyKept moves a database page's body revision on after a
// block the Notion-compatible API took out of its body or brought back,
// keeping its last edited time, as Notion's API does (noteGraphPageEdited).
func noteRowPageBodyKept(ctx context.Context, app core.App, pageID string) error {
	return noteRowPageBodyChange(ctx, app, pageID, 0)
}

// noteRowPageBodyChange moves a database page's body revision on, and its
// last edited time to edited where that is later (0 keeps it), and tells
// its database's views.
func noteRowPageBodyChange(ctx context.Context, app core.App, pageID string, edited int64) error {
	result, err := app.DB().NewQuery(`
		UPDATE {{leafen_database_row_pages}}
		SET [[body_snapshot_revision]]=[[body_snapshot_revision]]+1, [[updated]]=MAX([[updated]], {:edited})
		WHERE [[row_id]]={:rowId} AND NOT EXISTS (
			SELECT 1 FROM {{leafen_pages}} WHERE [[id]]={:rowId} AND [[notion_import_staging]]
		)
	`).WithContext(ctx).Bind(dbx.Params{"rowId": pageID, "edited": edited}).Execute()
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil || changed == 0 {
		return err
	}
	if err := markDatabaseRowSearchDirty(app, pageID); err != nil {
		return err
	}
	return announceDatabaseRowPageChange(app, pageID)
}

// rowPageBodyMinuteMoved says whether a database page's body text written at
// edited moves its last edited time into a later minute than it had, the
// time its views draw (before, its last edited time as it was).
func rowPageBodyMinuteMoved(before int64, edited time.Time) bool {
	return edited.UTC().UnixMilli()/time.Minute.Milliseconds() > before/time.Minute.Milliseconds()
}

// feedPostBodyBlocks is how many of a database page's blocks a feed post
// reads (FEED_POST_BODY_BLOCKS in the web app).
const feedPostBodyBlocks = 24

// rowPageBodyWordsDrawn says whether the texts a change wrote to a database
// page's body include words a view of its database draws: a card's "페이지
// 콘텐츠", the first block or a first callout's first line, and, where the
// database has a feed view, the blocks its post reads. An open card kept the
// words it first read while they were typed elsewhere within the minute.
func rowPageBodyWordsDrawn(app core.App, rowID string, written []crdt.TextChange) (bool, error) {
	if len(written) == 0 {
		return false, nil
	}
	drawn, err := loadDatabaseRowPageFirstBlock(app, rowID)
	if err != nil {
		return false, err
	}
	if len(drawn) > 1 && drawn[0].Type != graphBlockTypeCallout {
		drawn = drawn[:1]
	}
	var feeds bool
	// A view of the database stands on its page or on a page linking it.
	if err := app.DB().NewQuery(`
		SELECT EXISTS (SELECT 1 FROM {{leafen_database_rows}} AS [[row]]
			JOIN {{leafen_database_views}} AS [[view]] ON [[view]].[[data_source_id]]=[[row]].[[data_source_id]]
				AND [[view]].[[page_id]] IN (SELECT [[row]].[[page_id]] UNION
					SELECT [[member]].[[page_id]] FROM {{leafen_database_container_sources}} AS [[member]]
					WHERE [[member]].[[owner]]=[[row]].[[owner]] AND [[member]].[[workspace_id]]=[[row]].[[workspace_id]]
						AND [[member]].[[data_source_id]]=[[row]].[[data_source_id]])
			WHERE [[row]].[[id]]={:rowId} AND [[view]].[[type]]={:feed})
	`).Bind(dbx.Params{"rowId": rowID, "feed": graphViewTypeFeed}).Row(&feeds); err != nil {
		return false, err
	}
	if feeds {
		var owner string
		if err := app.DB().NewQuery(`SELECT [[owner]] FROM {{leafen_database_rows}} WHERE [[id]]={:rowId}`).
			Bind(dbx.Params{"rowId": rowID}).Row(&owner); err != nil {
			return false, err
		}
		post, err := loadDatabaseRowPageBodyWindow(app, owner, rowID, databaseRowPageBlockPlace{}, feedPostBodyBlocks)
		if err != nil {
			return false, err
		}
		drawn = append(drawn, post...)
	}
	return slices.ContainsFunc(drawn, func(block storedDatabaseRowPageBodyBlock) bool {
		return slices.ContainsFunc(written, func(change crdt.TextChange) bool {
			return change.Name == ygoBlockTextRootPrefix+block.ID
		})
	}), nil
}

// databaseRowPageEditedAt is a database page's last edited time, as its row
// page keeps it; "" for a page that is none.
func databaseRowPageEditedAt(app core.App, rowID string) string {
	var edited int64
	// dropped read: words only; unread, no edit time is told
	if app.DB().NewQuery(`SELECT [[updated]] FROM {{leafen_database_row_pages}} WHERE [[row_id]]={:rowId}`).
		Bind(dbx.Params{"rowId": rowID}).Row(&edited) != nil || edited <= 0 {
		return ""
	}
	return time.UnixMilli(edited).UTC().Format(time.RFC3339Nano)
}
