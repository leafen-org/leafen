package app

import (
	"encoding/json"
	"fmt"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Migration 1030 brings what was said on a sub-page's line to the page
// itself, where it is said now (sub_page_line_comments.go): a line made a page
// left its discussions on the page holding it, and a page moved left them
// there on a line no more there, read by nobody who read the page. Each goes
// with its replies, reactions, attachments and notices, as a move takes them.
//
// A page may open to someone the page they were left on doesn't: they stay out
// of those people's sight. Such a discussion stands on the page's line, where
// it is when the line is on the page it was left on, and goes to the line only
// where that opens to no one new either. One page of the two in the trash,
// being deleted, copied or brought in, it stays, and is settled so when the
// page comes back (settleWaitingComments), with those migration 1028 left for
// the same reason. None is lost, and nobody is told anew. Run again it finds
// nothing more to do.

// leftCommentsSettled counts where comments left behind went.
type leftCommentsSettled struct {
	// OnPage went to the sub-page itself, OnLine to its line and OnBlock to
	// an ordinary block, on the page it is on.
	OnPage, OnLine, OnBlock int
	// Kept stay where they were, as the page opens to someone new.
	Kept int
	// Waiting stay until a page is back from the trash, or the line is back.
	Waiting int
}

// settleSubPageLineComments is migration 1030's content.
func settleSubPageLineComments(app core.App) error {
	left := []leftComment{}
	// As bringLeftComments reads them: where the comments are from their
	// index alone, a block and a page by its key.
	if err := app.DB().NewQuery(`
		SELECT [[comment]].[[id]], [[comment]].[[workspace_id]], [[comment]].[[page_id]], [[comment]].[[target_kind]], [[comment]].[[target_id]],
			` + commentBlockNowSQL("[[comment]].[[block_id]]") + `
		FROM {{leafen_comments}} AS [[stands]] INDEXED BY [[idx_leafen_comments_target_order]]
		CROSS JOIN {{leafen_comments}} AS [[comment]] ON [[comment]].[[id]] = [[stands]].[[id]]
		` + commentBlockNowJoinsSQL("[[stands]].[[block_id]]", "[[stands]].[[workspace_id]]") + `
		WHERE [[stands]].[[block_id]] != '' AND [[stands]].[[block_id]] != [[stands]].[[target_id]]
			AND ([[block]].[[id]] IS NOT NULL AND [[block]].[[page_id]] != [[stands]].[[target_id]]
				OR [[sub_page]].[[id]] IS NOT NULL AND ([[block]].[[id]] IS NULL OR [[block]].[[type]] = 'child_page'))
		ORDER BY [[comment]].[[page_id]], [[comment]].[[target_id]], [[comment]].[[block_id]], [[comment]].[[created_at]], [[comment]].[[id]]
	`).All(&left); err != nil {
		return err
	}
	settled, err := settleLeftComments(app, left)
	if err == nil && len(left) > 0 {
		app.Logger().Info("leafen: comments on sub-pages' lines settled", "onPage", settled.OnPage, "onLine", settled.OnLine,
			"onBlock", settled.OnBlock, "kept", settled.Kept, "waiting", settled.Waiting)
	}
	return err
}

// settleWaitingComments settles the comments waiting for their blocks once a
// page, a database or its item is back from the trash: those of the pages that
// can be opened now. Servers have few or none of them. Given sub-pages whose
// lines are gone from every body, it settles what was said on theirs.
func settleWaitingComments(app core.App, pageIDs ...string) error {
	where, params := `[[waiting]].[[block_id]] NOT LIKE '`+pagesOwnMark+`%'`, dbx.Params{}
	if len(pageIDs) > 0 {
		encoded, err := json.Marshal(pageIDs)
		if err != nil {
			return err
		}
		where, params["pages"] = `[[waiting]].[[block_id]] IN (SELECT [[value]] FROM json_each({:pages}))`, string(encoded)
	}
	waiting, err := loadWaitingComments(app, where, params)
	if err != nil || len(waiting) == 0 {
		return err
	}
	_, err = settleLeftComments(app, waiting)
	return err
}

// settleLeftComments puts comments where they are said now, and keeps the list
// of those that wait.
func settleLeftComments(app core.App, left []leftComment) (leftCommentsSettled, error) {
	settled := leftCommentsSettled{}
	pages := []string{}
	for _, comment := range left {
		pages = append(pages, comment.TargetID)
		if comment.BlockPageID != "" {
			pages = append(pages, comment.BlockPageID)
		}
		if comment.OfSubPage {
			pages = append(pages, comment.BlockID)
		}
	}
	places, err := openCommentPlaces(app, pages)
	if err != nil {
		return settled, err
	}
	type pair struct{ pageID, otherID string }
	asked := map[pair]bool{}
	within := func(pageID, otherID string) (bool, error) {
		known, found := asked[pair{pageID, otherID}]
		if found {
			return known, nil
		}
		reads, err := pageReadersWithin(app, pageID, otherID)
		asked[pair{pageID, otherID}] = reads
		return reads, err
	}
	goings, waiting, done, itself := commentGoings{}, []leftComment{}, []string{}, ""
	for _, comment := range left {
		_, open := places[comment.TargetID]
		block, stands := places[comment.BlockPageID]
		wait := !open || comment.BlockPageID != "" && !stands
		if open && comment.OfSubPage {
			page, there := places[comment.BlockID]
			if comment.TargetID == comment.BlockID {
				// On its way with the page to another workspace.
				continue
			}
			if there {
				reads, err := within(comment.BlockID, comment.TargetID)
				if err != nil {
					return settled, err
				}
				if reads {
					goings.add(comment, page, &itself)
					settled.OnPage, done = settled.OnPage+1, append(done, comment.ID)
					continue
				}
			}
			wait = wait || !there || comment.BlockPageID == ""
		}
		switch {
		case wait:
			settled.Waiting, waiting = settled.Waiting+1, append(waiting, comment)
			continue
		case comment.BlockPageID == "" || comment.BlockPageID == comment.TargetID && block.Kind == comment.TargetKind:
			// Its block is deleted, or where the comment is.
			if comment.OfSubPage {
				settled.Kept++
			}
		case block.WorkspaceID != comment.WorkspaceID:
		default:
			reads, err := within(comment.BlockPageID, comment.TargetID)
			switch {
			case err != nil:
				return settled, err
			case !reads:
				settled.Kept++
			case comment.OfSubPage:
				goings.add(comment, block, &comment.BlockID)
				settled.OnLine++
			default:
				goings.add(comment, block, nil)
				settled.OnBlock++
			}
		}
		done = append(done, comment.ID)
	}
	if err := moveComments(app, goings.list); err != nil {
		return settled, err
	}
	if err := endCommentsWaiting(app, done); err != nil {
		return settled, err
	}
	return settled, commentsWait(app, waiting)
}

// commentsWait puts comments on the list of those waiting for their blocks.
func commentsWait(app core.App, waiting []leftComment) error {
	if len(waiting) == 0 {
		return nil
	}
	listed := [][2]string{}
	for _, comment := range waiting {
		listed = append(listed, [2]string{comment.ID, comment.BlockID})
	}
	encoded, err := json.Marshal(listed)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		INSERT OR IGNORE INTO {{leafen_comments_waiting}} ([[comment_id]], [[block_id]])
		SELECT json_extract([[value]], '$[0]'), json_extract([[value]], '$[1]') FROM json_each({:listed})
	`).Bind(dbx.Params{"listed": string(encoded)}).Execute()
	return err
}

// commentBlockNowSQL are a leftComment's columns telling of the block a
// comment was said on, joined by commentBlockNowJoinsSQL.
func commentBlockNowSQL(blockID string) string {
	return blockID + ` AS [[block_id]], COALESCE([[block]].[[page_id]], '') AS [[block_page_id]],
		[[sub_page]].[[id]] IS NOT NULL AND ([[block]].[[id]] IS NULL OR [[block]].[[type]] = 'child_page') AS [[of_sub_page]]`
}

func commentBlockNowJoinsSQL(blockID, workspaceID string) string {
	return `LEFT JOIN {{leafen_blocks}} AS [[block]] ON [[block]].[[id]] = ` + blockID + ` AND +[[block]].[[workspace_id]] = ` + workspaceID + `
		LEFT JOIN {{leafen_pages}} AS [[sub_page]] ON [[sub_page]].[[id]] = ` + blockID + ` AND +[[sub_page]].[[workspace]] = ` + workspaceID
}

// validateSubPageLineCommentsSettled is its check: the list is there.
func validateSubPageLineCommentsSettled(app core.App) error {
	if !app.HasTable("leafen_comments_waiting") {
		return fmt.Errorf("sub-page line comments: the table leafen_comments_waiting is missing")
	}
	return validateLeftCommentsBroughtHome(app)
}
