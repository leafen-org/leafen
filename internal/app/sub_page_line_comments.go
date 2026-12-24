package app

import (
	"encoding/json"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What is said on a sub-page's line is said on the page: a line made a page
// takes its discussions to the page itself (moveConvertedPageComments), and a
// comment put on the line of one goes there too (subPageLineSaysOnPage), so
// that they are with the page wherever it goes. The line keeps its own where
// the page opens to someone the page holding the line doesn't: they were said
// before fewer people (comment_page_audience.go).
//
// Those go where the line goes, as a moved block's do. A page's line leaves
// one body and comes to another with nothing moved between them, and is away
// meanwhile — at the top of the sidebar, in a database, in the trash — so the
// discussions wait for it (leafen_comments_waiting) on the page it left, and
// come to it where it stands next, the page it left or another.

// ensureNativeCommentsWaitingSchema makes the list of comments kept where the
// block they stand on isn't, that go to it once it can be read: those of a
// sub-page's line that is away, and those settleLeftComments left as one of
// the two pages was in the trash. One that stands on the line its page was
// turned into waits for the page instead (pagesOwnMark).
func ensureNativeCommentsWaitingSchema(app core.App) error {
	for _, statement := range []string{
		`CREATE TABLE IF NOT EXISTS {{leafen_comments_waiting}} (
			[[comment_id]] TEXT PRIMARY KEY NOT NULL,
			[[block_id]] TEXT NOT NULL CHECK ([[block_id]] != ''),
			FOREIGN KEY ([[comment_id]]) REFERENCES {{leafen_comments}} ([[id]]) ON DELETE CASCADE
		)`,
		`CREATE INDEX IF NOT EXISTS [[idx_leafen_comments_waiting_block]] ON {{leafen_comments_waiting}} ([[block_id]])`,
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// keepLineCommentsWithPage keeps the discussions on a sub-page's line with it
// once the page record changed and its line followed
// (keepChildPageBlockWithPage).
func keepLineCommentsWithPage(app core.App, page *core.Record, oldParentID string, wasTrashed bool) error {
	trashed, parentID := page.GetBool("in_trash"), page.GetString("parent_id")
	switch {
	case wasTrashed && !trashed:
		return settleWaitingComments(app)
	case trashed && !wasTrashed:
		return leaveLineComments(app, oldParentID, page.Id)
	case trashed || parentID == oldParentID, childPagesMovedTogether(app).holds(page.Id):
		// Its line stays, or moves with those of the pages moved with it.
		return nil
	}
	if err := leaveLineComments(app, oldParentID, page.Id); err != nil {
		return err
	}
	return bringLineComments(app, parentID, page.Id)
}

// leaveLineComments has the discussions on a sub-page's line, which leaves
// the page holding it, wait there for the line.
func leaveLineComments(app core.App, holderID, pageID string) error {
	if holderID == "" {
		return nil
	}
	holder, err := commentPlaceOf(app, holderID)
	if err != nil {
		return ignoreNoRows(err)
	}
	_, err = app.DB().NewQuery(`
		INSERT OR IGNORE INTO {{leafen_comments_waiting}} ([[comment_id]], [[block_id]])
		SELECT [[id]], [[block_id]] FROM {{leafen_comments}}
		WHERE [[workspace_id]] = {:workspaceId} AND [[target_kind]] = {:kind} AND [[target_id]] = {:targetId}
			AND [[block_id]] = {:blockId}
	`).Bind(dbx.Params{
		"workspaceId": holder.WorkspaceID, "kind": holder.Kind, "targetId": holder.TargetID, "blockId": pageID,
	}).Execute()
	return err
}

// bringLineComments has the discussions waiting for the lines of sub-pages
// that stand on a page now stand on them there. Those whose line is in no
// body, the page having gone to the top or into a database, are the page's own
// if it opens to no one new, and wait on otherwise.
func bringLineComments(app core.App, holderID string, pageIDs ...string) error {
	encoded, err := json.Marshal(pageIDs)
	if err != nil || len(pageIDs) == 0 {
		return err
	}
	waiting, err := loadWaitingComments(app, `[[waiting]].[[block_id]] IN (SELECT [[value]] FROM json_each({:lines}))`, dbx.Params{"lines": string(encoded)})
	if err != nil || len(waiting) == 0 {
		return err
	}
	goings, came := commentGoings{}, []string{}
	for _, comment := range waiting {
		if holderID == "" || comment.BlockPageID != holderID {
			continue
		}
		came = append(came, comment.ID)
		if comment.TargetID != holderID {
			holder, err := commentPlaceOf(app, holderID)
			if err != nil {
				return err
			}
			goings.add(comment, holder, &comment.BlockID)
		}
	}
	if err := moveComments(app, goings.list); err != nil {
		return err
	}
	if err := endCommentsWaiting(app, came); err != nil || len(came) == len(waiting) {
		return err
	}
	return settleWaitingComments(app, pageIDs...)
}

// bringWikiPageLineComments takes what was said on the lines of pages that
// became a wiki's, their lines links there now, off the wiki's page.
func bringWikiPageLineComments(app core.App, pageIDs []string) error {
	for _, pageID := range pageIDs {
		place, err := commentPlaceOf(app, pageID)
		if err != nil {
			return err
		}
		if err := leaveLineComments(app, place.PageID, pageID); err != nil {
			return err
		}
	}
	return bringLineComments(app, "", pageIDs...)
}

// takeLineCommentsWithPage has the discussions on the line of a page that
// moves to another workspace go there on the page itself: the move cuts its
// sharing, so it opens to those who open the page's new place, and its old
// line stays behind. They are marked as the line's until the move is done
// (endLineCommentsWithPage), so that one taken back puts them on it again
// (bringLineComments).
func takeLineCommentsWithPage(app core.App, holderID, pageID string) error {
	if err := leaveLineComments(app, holderID, pageID); err != nil || holderID == "" {
		return err
	}
	return moveBlockDiscussions(app, holderID, pageID, pageID, "")
}

// endLineCommentsWithPage ends the marks takeLineCommentsWithPage made: the
// discussions are the page's own.
func endLineCommentsWithPage(app core.App, pageID string) error {
	_, err := app.DB().NewQuery(`
		DELETE FROM {{leafen_comments_waiting}} WHERE [[block_id]] = {:pageId}
			AND [[comment_id]] IN (SELECT [[id]] FROM {{leafen_comments}} WHERE [[target_id]] = {:pageId} AND [[block_id]] = '')
	`).Bind(dbx.Params{"pageId": pageID}).Execute()
	return err
}

// loadWaitingComments reads the comments waiting for their blocks that a
// condition on {{leafen_comments_waiting}}, named waiting, holds for: where
// each is kept and the block it waits for.
func loadWaitingComments(app core.App, where string, params dbx.Params) ([]leftComment, error) {
	waiting := []leftComment{}
	err := app.DB().NewQuery(`
		SELECT [[comment]].[[id]], [[comment]].[[workspace_id]], [[comment]].[[page_id]], [[comment]].[[target_kind]], [[comment]].[[target_id]],
			` + commentBlockNowSQL("[[waiting]].[[block_id]]") + `
		FROM {{leafen_comments_waiting}} AS [[waiting]]
		CROSS JOIN {{leafen_comments}} AS [[comment]] ON [[comment]].[[id]] = [[waiting]].[[comment_id]]
		` + commentBlockNowJoinsSQL("[[waiting]].[[block_id]]", "[[comment]].[[workspace_id]]") + `
		WHERE ` + where + `
		ORDER BY [[comment]].[[page_id]], [[comment]].[[target_id]], [[waiting]].[[block_id]], [[comment]].[[created_at]], [[comment]].[[id]]
	`).Bind(params).All(&waiting)
	return waiting, err
}

// endCommentsWaiting takes comments off the list.
func endCommentsWaiting(app core.App, comments []string) error {
	encoded, err := json.Marshal(comments)
	if err != nil || len(comments) == 0 {
		return err
	}
	_, err = app.DB().NewQuery(`
		DELETE FROM {{leafen_comments_waiting}} WHERE [[comment_id]] IN (SELECT [[value]] FROM json_each({:comments}))
	`).Bind(dbx.Params{"comments": string(encoded)}).Execute()
	return err
}

// newCommentSubPage is the sub-page a new comment sent to the page holding its
// line goes to, where the person may comment on it: one put on the line, and a
// reply to a discussion that is on the sub-page itself, as the line's was when
// it was made a page while the reply was written; "" for any other comment.
func newCommentSubPage(app core.App, actorID, holderID string, input commentCreateInput) (string, error) {
	blockID, parentID := strings.TrimSpace(input.BlockID), strings.TrimSpace(input.ParentID)
	if parentID != "" {
		if err := app.DB().NewQuery(`
			SELECT [[comment]].[[target_id]] FROM {{leafen_comments}} AS [[comment]]
			JOIN {{leafen_blocks}} AS [[line]] ON [[line]].[[id]] = [[comment]].[[target_id]]
			WHERE [[comment]].[[id]] = {:id} AND [[comment]].[[target_kind]] = 'page' AND [[comment]].[[block_id]] = ''
				AND [[line]].[[page_id]] = {:holderId} AND [[line]].[[type]] = 'child_page'
		`).Bind(dbx.Params{"id": parentID, "holderId": holderID}).Row(&blockID); err != nil {
			return "", ignoreNoRows(err)
		}
	} else if onPage, err := subPageLineSaysOnPage(app, holderID, blockID); err != nil || !onPage {
		return "", err
	}
	if _, err := authorizeCommentPage(app, actorID, blockID, permissionWorkspaceWrite, ""); isPermissionDenied(err) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	return blockID, nil
}

// subPageLineSaysOnPage says whether a comment put on a block of a page is
// said on another page itself: the block is a sub-page's line, and the
// sub-page opens to no one the page holding its line doesn't.
func subPageLineSaysOnPage(app core.App, holderID, blockID string) (bool, error) {
	if blockID == "" || blockID == holderID {
		return false, nil
	}
	line := struct {
		PageID  string `db:"page_id"`
		Type    string `db:"type"`
		Content string `db:"content"`
	}{}
	err := app.DB().NewQuery(`SELECT [[page_id]], [[type]], [[content]] FROM {{leafen_blocks}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": blockID}).One(&line)
	if err != nil {
		return false, ignoreNoRows(err)
	}
	if line.PageID != holderID || !isStoredChildPageBlock(blockID, line.Type, line.Content) {
		return false, nil
	}
	return pageReadersWithin(app, blockID, holderID)
}
