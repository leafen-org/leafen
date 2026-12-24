package app

import (
	"encoding/json"
	"fmt"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 1028 brings home the comments left behind by blocks moved before
// a move took a database page's discussions along (comment_places.go). A
// block moved out of a database page left them on that page, where they stood
// as on a block no more there, while the page the block was on showed none;
// one moved into a database page had them kept as an ordinary page's are,
// which no database page shows: nobody read them anywhere. Each goes where
// its block is now, by the same step a move takes them with, so it is read by
// who reads that page, and its replies, reactions, attachments and notices are
// with it as after a move today. The notices of a comment that did go with
// its block, which kept opening the page it had left, open it where it is.
// Nobody is told anew: the notices are the ones they had, read or not.
//
// Only a comment whose block stands on a page now goes, and to a page that
// opens to no one new (pageReadersWithin): nobody chose to show it to them, as
// who moves a block with its comments does, so where someone else opens the
// block's page it stays on the page it was left on. One whose block was deleted
// stays as it is, and one between two pages of which one is in the trash, or
// being deleted, copied or brought in, until the page is back
// (settleWaitingComments). A block of another workspace is no home of a
// comment's, whatever its ID. Run again it finds nothing more to do.

// leftComment is a comment as kept, with the block it was said on as that is
// now.
type leftComment struct {
	ID          string `db:"id"`
	WorkspaceID string `db:"workspace_id"`
	PageID      string `db:"page_id"`
	TargetKind  string `db:"target_kind"`
	TargetID    string `db:"target_id"`
	// BlockID is the block it was said on, and BlockPageID the page that is
	// on, "" for none.
	BlockID     string `db:"block_id"`
	BlockPageID string `db:"block_page_id"`
	// OfSubPage says a page has the block's ID, whose line the block is or was.
	OfSubPage bool `db:"of_sub_page"`
}

// bringLeftCommentsHome is migration 1028's content.
func bringLeftCommentsHome(app core.App) error {
	settled, err := bringLeftComments(app)
	if err != nil {
		return err
	}
	notices, err := openLeftNoticesHome(app)
	if err != nil {
		return err
	}
	if settled.OnBlock+settled.Kept+settled.Waiting+notices > 0 {
		app.Logger().Info("leafen: comments left behind by moved blocks brought to their blocks",
			"comments", settled.OnBlock, "kept", settled.Kept, "waiting", settled.Waiting, "notices", notices)
	}
	return nil
}

// bringLeftComments settles the comments ordinary blocks left behind.
func bringLeftComments(app core.App) (leftCommentsSettled, error) {
	left := []leftComment{}
	// Where the comments are is read from their index alone, and a block by
	// its key: the comments' words aren't read. The + keeps SQLite, which has
	// counted nothing in a new or restored database, from looking for the block
	// among all of its workspace's.
	if err := app.DB().NewQuery(`
		SELECT [[comment]].[[id]], [[comment]].[[workspace_id]], [[comment]].[[page_id]],
			[[comment]].[[target_kind]], [[comment]].[[target_id]], [[comment]].[[block_id]], [[block]].[[page_id]] AS [[block_page_id]]
		FROM {{leafen_comments}} AS [[stands]] INDEXED BY [[idx_leafen_comments_target_order]]
		CROSS JOIN {{leafen_blocks}} AS [[block]] ON [[block]].[[id]] = [[stands]].[[block_id]]
		CROSS JOIN {{leafen_comments}} AS [[comment]] ON [[comment]].[[id]] = [[stands]].[[id]]
		WHERE [[stands]].[[block_id]] != '' AND +[[block]].[[workspace_id]] = [[stands]].[[workspace_id]]
			AND NOT ([[block]].[[type]] = 'child_page' AND EXISTS (
				SELECT 1 FROM {{leafen_pages}} AS [[page]] WHERE [[page]].[[id]] = [[block]].[[id]]))
			AND ([[block]].[[page_id]] != [[stands]].[[target_id]]
				OR [[stands]].[[target_kind]] = '` + commentTargetPage + `' AND EXISTS (
					SELECT 1 FROM {{leafen_pages}} AS [[page]]
					WHERE [[page]].[[id]] = [[stands]].[[target_id]] AND [[page]].[[data_source_id]] != ''))
		ORDER BY [[comment]].[[page_id]], [[comment]].[[target_id]], [[block]].[[page_id]], [[comment]].[[created_at]], [[comment]].[[id]]
	`).All(&left); err != nil || len(left) == 0 {
		return leftCommentsSettled{}, err
	}
	return settleLeftComments(app, left)
}

// openLeftNoticesHome has each notice, and each event notices come from, that
// opens a comment on a page it isn't on open it where it is: how many
// comments they tell of.
func openLeftNoticesHome(app core.App) (int, error) {
	type telling struct {
		ID          string `db:"id"`
		Target      string `db:"target"`
		CommentID   string `db:"comment_id"`
		WorkspaceID string `db:"workspace_id"`
		PageID      string `db:"page_id"`
		TargetID    string `db:"target_id"`
	}
	type going struct {
		workspaceID, pageID string
		comments, notices   []string
	}
	elsewhere, pages, counted := map[string]*going{}, []string{}, map[string]bool{}
	for _, told := range []struct{ table, comment string }{
		{"leafen_notification_events", `[[told]].[[source_kind]] = 'comment' AND [[comment]].[[id]] = [[told]].[[source_id]]`},
		{"leafen_notifications", `[[told]].[[comment_id]] != '' AND [[comment]].[[id]] = [[told]].[[comment_id]]`},
	} {
		rows := []telling{}
		if err := app.DB().NewQuery(`
			SELECT [[told]].[[id]], [[told]].[[target]], [[comment]].[[id]] AS [[comment_id]],
				[[comment]].[[workspace_id]], [[comment]].[[page_id]], [[comment]].[[target_id]]
			FROM {{` + told.table + `}} AS [[told]]
			CROSS JOIN {{leafen_comments}} AS [[comment]] ON ` + told.comment + `
			WHERE [[told]].[[workspace_id]] = +[[comment]].[[workspace_id]]
				AND substr([[told]].[[target]], 1, length([[comment]].[[target_id]]) + {:around}) != {:path} || [[comment]].[[target_id]] || '#'
		`).Bind(dbx.Params{"path": pagePathPrefix, "around": len(pagePathPrefix) + 1}).All(&rows); err != nil {
			return 0, err
		}
		for _, row := range rows {
			// An address written otherwise may name the page all the same.
			if notificationItemOf(row.Target) == row.TargetID {
				continue
			}
			to := elsewhere[row.TargetID]
			if to == nil {
				to = &going{workspaceID: row.WorkspaceID, pageID: row.PageID}
				elsewhere[row.TargetID] = to
				pages = append(pages, row.TargetID)
			}
			if !counted[row.CommentID] {
				counted[row.CommentID] = true
				to.comments = append(to.comments, row.CommentID)
			}
			if told.table == "leafen_notifications" {
				to.notices = append(to.notices, row.ID)
			}
		}
	}
	places, err := openCommentPlaces(app, pages)
	if err != nil {
		return 0, err
	}
	opened := 0
	for _, page := range pages {
		to := elsewhere[page]
		place, open := places[page]
		if !open || place.PageID != to.pageID || place.WorkspaceID != to.workspaceID {
			continue
		}
		if err := openNoticesAt(app, to.workspaceID, place, nil, to.comments, to.notices); err != nil {
			return 0, err
		}
		opened += len(to.comments)
	}
	return opened, nil
}

// openCommentPlaces are where the comments of those of the pages are kept that
// people can open: there, out of the trash with all above them, and not a page
// an import or a copy is still making.
func openCommentPlaces(app core.App, pageIDs []string) (map[string]commentPlace, error) {
	pages, places := uniqueStrings(pageIDs), map[string]commentPlace{}
	for start := 0; start < len(pages); start += 500 {
		part := pages[start:min(start+500, len(pages))]
		lives, err := readPageLives(app, part, true)
		if err != nil {
			return nil, err
		}
		encoded, err := json.Marshal(part)
		if err != nil {
			return nil, err
		}
		made := []string{}
		if err := app.DB().NewQuery(`
			SELECT [[id]] FROM {{leafen_pages}} WHERE [[id]] IN (SELECT [[value]] FROM json_each({:pages}))
				AND [[notion_import_staging]] = FALSE AND [[duplication_target_job_id]] = ''
		`).Bind(dbx.Params{"pages": string(encoded)}).Column(&made); err != nil {
			return nil, err
		}
		for _, page := range made {
			if life := lives[page]; life.gone() || life.TrashRootID != "" {
				continue
			}
			if places[page], err = commentPlaceOf(app, page); err != nil {
				return nil, err
			}
		}
	}
	return places, nil
}

// validateLeftCommentsBroughtHome is its check: the tables it reads and writes
// are there.
func validateLeftCommentsBroughtHome(app core.App) error {
	for _, table := range []string{"leafen_comments", "leafen_blocks", "leafen_pages", "leafen_notifications", "leafen_notification_events"} {
		if !app.HasTable(table) {
			return fmt.Errorf("comments brought home: the table %s is missing", table)
		}
	}
	return nil
}
