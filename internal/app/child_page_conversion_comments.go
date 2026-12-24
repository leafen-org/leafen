package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A line made a page takes its discussions to the page itself: they go with it
// wherever it moves, and stand under its title (left on the line, they stayed
// behind on the page it moved out of). A sub-page turned back into its block
// takes the page's own discussions to
// that block (the page comment becomes the new line's); otherwise they
// would go with the page to the trash and,
// with it, for good. Restoring the page takes the block's back. The block
// keeps the page's ID, so the discussions name it there.
//
// The page that comes back may open to someone the page holding its line
// doesn't, shared so while it was a page: what was said on the line meanwhile
// was said before fewer people and stays on it. The page's own discussions,
// said before those who open it, go back to it: they are marked as its own
// while they stand on the line (pagesOwnMark).

// pagesOwnMark starts what a comment waits for in {{leafen_comments_waiting}}
// when it stands on the line its page was turned into: the page, by its ID.
// No block's ID holds a colon.
const pagesOwnMark = "page:"

// takeNewPageLineComments takes the discussions on a line to the page it was
// just made, which opens to those who open the page holding the line.
func takeNewPageLineComments(app core.App, pageID, parentID string) error {
	return moveBlockDiscussions(app, parentID, pageID, pageID, "")
}

func moveConvertedPageComments(app core.App, pageID, parentID string, toBlock bool) error {
	if parentID == "" {
		return nil
	}
	if toBlock {
		if err := markPagesOwnComments(app, pageID, parentID); err != nil {
			return err
		}
		return moveBlockDiscussions(app, pageID, "", parentID, pageID)
	}
	within, err := pageReadersWithin(app, pageID, parentID)
	if err != nil {
		return err
	}
	if within {
		err = moveBlockDiscussions(app, parentID, pageID, pageID, "")
	} else {
		err = returnPagesOwnComments(app, pageID, parentID)
	}
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`DELETE FROM {{leafen_comments_waiting}} WHERE [[block_id]] = {:page}`).
		Bind(dbx.Params{"page": pagesOwnMark + pageID}).Execute()
	return err
}

// markPagesOwnComments marks the page's own comments, which go to the line it
// is turned into. Those on its line in that body, its page block until now,
// wait for no line: it is there.
func markPagesOwnComments(app core.App, pageID, parentID string) error {
	params := dbx.Params{"page": pageID, "parent": parentID, "mark": pagesOwnMark + pageID}
	for _, statement := range []string{
		`DELETE FROM {{leafen_comments_waiting}} WHERE [[block_id]] = {:page}
			AND [[comment_id]] IN (SELECT [[id]] FROM {{leafen_comments}} WHERE [[target_id]] = {:parent} AND [[block_id]] = {:page})`,
		`INSERT OR REPLACE INTO {{leafen_comments_waiting}} ([[comment_id]], [[block_id]])
			SELECT [[comment]].[[id]], {:mark} FROM {{leafen_pages}} AS [[page]]
			CROSS JOIN {{leafen_comments}} AS [[comment]] ON [[comment]].[[workspace_id]] = [[page]].[[workspace]]
				AND [[comment]].[[target_kind]] = '` + commentTargetPage + `' AND [[comment]].[[target_id]] = [[page]].[[id]]
			WHERE [[page]].[[id]] = {:page} AND [[comment]].[[block_id]] = ''`,
	} {
		if _, err := app.DB().NewQuery(statement).Bind(params).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// returnPagesOwnComments takes back to a page the discussions on its line that
// were its own: whole ones, for a reply written on the line since was written
// before those who read it there.
func returnPagesOwnComments(app core.App, pageID, parentID string) error {
	from, err := commentPlaceOf(app, parentID)
	if err != nil {
		return err
	}
	to, err := commentPlaceOf(app, pageID)
	if err != nil {
		return err
	}
	comments := []string{}
	discussion := func(comment string) string {
		return `COALESCE(NULLIF(` + comment + `.[[parent_id]], ''), ` + comment + `.[[id]])`
	}
	onLine := func(comment string) string {
		return comment + `.[[workspace_id]] = {:workspace} AND ` + comment + `.[[target_kind]] = {:kind} AND ` +
			comment + `.[[target_id]] = {:target} AND ` + comment + `.[[block_id]] = {:page}`
	}
	if err := app.DB().NewQuery(`
		WITH [[said]] AS (
			SELECT ` + discussion("[[other]]") + ` AS [[discussion]] FROM {{leafen_comments}} AS [[other]]
			WHERE ` + onLine("[[other]]") + ` AND NOT EXISTS (SELECT 1 FROM {{leafen_comments_waiting}} AS [[own]]
				WHERE [[own]].[[comment_id]] = [[other]].[[id]] AND [[own]].[[block_id]] = {:mark}))
		SELECT [[comment]].[[id]] FROM {{leafen_comments}} AS [[comment]]
		WHERE ` + onLine("[[comment]]") + ` AND ` + discussion("[[comment]]") + ` NOT IN (SELECT [[discussion]] FROM [[said]])
	`).Bind(dbx.Params{
		"workspace": from.WorkspaceID, "kind": from.Kind, "target": from.TargetID, "page": pageID, "mark": pagesOwnMark + pageID,
	}).Column(&comments); err != nil || len(comments) == 0 {
		return err
	}
	itself := ""
	return moveComments(app, []commentsGoing{{WorkspaceID: from.WorkspaceID, FromPageID: from.PageID, To: to, BlockID: &itself, Comments: comments}})
}
