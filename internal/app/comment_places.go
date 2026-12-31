package app

import (
	"encoding/json"
	"net/url"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page's comments are kept on the page; a database page's, and a
// template's, on the page holding its database, under their own ID
// (nativeCommentTarget). A discussion on a block goes where its block goes,
// from either kind of page to either: it was left behind on the database page
// a block was moved out of, where the block was no more, and the page the
// block was on now showed none (2026-12-22); the workspace holding one then
// couldn't be brought into another server, whose import refused the whole.

// commentPlace is where a page's comments are kept.
type commentPlace struct {
	Kind        string `db:"-"`
	TargetID    string `db:"id"`
	WorkspaceID string `db:"workspace"`
	// PageID is the page itself, or the one holding a database page's
	// database.
	PageID string `db:"page_id"`
	Title  string `db:"title"`
}

// commentPlaceOf is where the comments of a page are kept, a database page's
// or a template's by the page holding its database.
func commentPlaceOf(app core.App, pageID string) (commentPlace, error) {
	place := commentPlace{}
	err := app.DB().NewQuery(`
		SELECT [[page]].[[id]], [[page]].[[workspace]], [[page]].[[title]],
			COALESCE(` + databaseReadPageSQL("[[row_page]].[[data_source_id]]", "[[row_page]].[[container_page_id]]") + `,
				` + databaseReadPageSQL("[[template]].[[data_source_id]]", "[[template]].[[page_id]]") + `, ` + databaseReadPageSQL("[[source]].[[id]]", "[[source]].[[page_id]]") + `, '') AS [[page_id]]
		FROM {{leafen_pages}} AS [[page]]
		LEFT JOIN {{leafen_database_row_pages}} AS [[row_page]] ON [[row_page]].[[row_id]] = [[page]].[[id]] AND [[page]].[[data_source_id]] != ''
		LEFT JOIN {{leafen_database_templates}} AS [[template]] ON [[template]].[[id]] = [[page]].[[id]] AND [[page]].[[data_source_id]] != ''
		LEFT JOIN {{leafen_data_sources}} AS [[source]] ON [[source]].[[id]] = [[page]].[[data_source_id]] AND [[page]].[[data_source_id]] != ''
		WHERE [[page]].[[id]] = {:id}
	`).Bind(dbx.Params{"id": pageID}).One(&place)
	if err != nil {
		return commentPlace{}, err
	}
	place.Kind = commentTargetDatabaseRow
	if place.PageID == "" {
		place.Kind, place.PageID = commentTargetPage, place.TargetID
	}
	return place, nil
}

// moveBlockDiscussions takes the discussions on a block of one page to a
// block of another, and has both pages' comments read again.
func moveBlockDiscussions(app core.App, fromPageID, fromBlockID, toPageID, toBlockID string) error {
	if !tableKnown(app, "leafen_comments") {
		return nil
	}
	from, err := commentPlaceOf(app, fromPageID)
	if err != nil {
		return err
	}
	comments := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[id]] FROM {{leafen_comments}}
		WHERE [[workspace_id]] = {:workspaceId} AND [[page_id]] = {:pageId} AND [[block_id]] = {:blockId}
			AND [[target_kind]] = {:kind} AND [[target_id]] = {:targetId}
	`).Bind(dbx.Params{
		"workspaceId": from.WorkspaceID, "pageId": from.PageID, "blockId": fromBlockID,
		"kind": from.Kind, "targetId": from.TargetID,
	}).Column(&comments); err != nil || len(comments) == 0 {
		return err
	}
	to, err := commentPlaceOf(app, toPageID)
	if err != nil {
		return err
	}
	return moveComments(app, []commentsGoing{{WorkspaceID: from.WorkspaceID, FromPageID: from.PageID, To: to, BlockID: &toBlockID, Comments: comments}})
}

// commentsGoing are comments of a workspace kept on one page that go to a
// place on another.
type commentsGoing struct {
	WorkspaceID string
	// FromPageID is the page they are kept on now (commentPlace.PageID).
	FromPageID string
	To         commentPlace
	// BlockID is the block they stand on there, "" for the page itself; nil
	// has each stand on the block it stands on already.
	BlockID  *string
	Comments []string
}

// commentGoings gathers comments that go, those of one road together.
type commentGoings struct {
	list []commentsGoing
	at   map[commentRoad]int
}

type commentRoad struct{ workspaceID, fromPageID, fromID, toID, blockID string }

// add has a comment go to a place, onto the block given; nil has it stand on
// the one it stands on already.
func (goings *commentGoings) add(comment leftComment, to commentPlace, blockID *string) {
	road := commentRoad{comment.WorkspaceID, comment.PageID, comment.TargetID, to.TargetID, "\x00"}
	if blockID != nil {
		road.blockID = *blockID
	}
	index, going := goings.at[road]
	if !going {
		if goings.at == nil {
			goings.at = map[commentRoad]int{}
		}
		index = len(goings.list)
		goings.at[road] = index
		goings.list = append(goings.list, commentsGoing{WorkspaceID: comment.WorkspaceID, FromPageID: comment.PageID, To: to, BlockID: blockID})
	}
	goings.list[index].Comments = append(goings.list[index].Comments, comment.ID)
}

// moveComments keeps comments where they go: each comment, its attachments,
// and the notices that open it, which name the page it is on. Its reactions,
// settings and resolved mark are the comment's own. The pages they leave and
// come to have their comments read again.
func moveComments(app core.App, moves []commentsGoing) error {
	notices, err := noticesOfComments(app, moves)
	if err != nil {
		return err
	}
	pages, told := []string{}, map[string]bool{}
	for _, move := range moves {
		encoded, err := json.Marshal(move.Comments)
		if err != nil {
			return err
		}
		params := dbx.Params{
			"workspaceId": move.WorkspaceID, "comments": string(encoded), "fromPageId": move.FromPageID,
			"toPageId": move.To.PageID, "kind": move.To.Kind, "targetId": move.To.TargetID,
		}
		if tableKnown(app, "leafen_file_references") {
			if _, err := app.DB().NewQuery(`
				UPDATE {{leafen_file_references}} SET [[page_id]] = {:toPageId}
				WHERE [[workspace_id]] = {:workspaceId} AND [[page_id]] = {:fromPageId}
					AND [[owner_kind]] = 'comment' AND [[owner_id]] IN (SELECT [[value]] FROM json_each({:comments}))
			`).Bind(params).Execute(); err != nil {
				return err
			}
		}
		if _, err := app.DB().NewQuery(`
			UPDATE {{leafen_comments}} SET [[page_id]] = {:toPageId}, [[target_kind]] = {:kind}, [[target_id]] = {:targetId}` + setCommentBlockSQL(params, move.BlockID) + `
			WHERE [[id]] IN (SELECT [[value]] FROM json_each({:comments}))
		`).Bind(params).Execute(); err != nil {
			return err
		}
		opening := []string{}
		for _, comment := range move.Comments {
			opening = append(opening, notices[comment]...)
		}
		if err := openNoticesAt(app, move.WorkspaceID, move.To, move.BlockID, move.Comments, opening); err != nil {
			return err
		}
		for _, page := range []string{move.FromPageID, move.To.PageID} {
			if !told[page] {
				told[page] = true
				pages = append(pages, page)
			}
		}
	}
	for _, page := range pages {
		if err := advanceCommentPageRevision(app, page); err != nil {
			return err
		}
	}
	return nil
}

// setCommentBlockSQL sets the block comments, or what tells of them, stand on,
// after another column set; with none, each keeps its own.
func setCommentBlockSQL(params dbx.Params, blockID *string) string {
	if blockID == nil {
		return ""
	}
	params["blockId"] = *blockID
	return `, [[block_id]] = {:blockId}`
}

// openNoticesAt has what tells of comments open them where they are kept: the
// events of the comments, by the comments, and the notices given.
func openNoticesAt(app core.App, workspaceID string, place commentPlace, blockID *string, comments, notices []string) error {
	title := strings.TrimSpace(place.Title)
	if place.Kind == commentTargetDatabaseRow {
		title = databaseRowPageTitle(app, place.TargetID)
	}
	for _, told := range []struct {
		table, which string
		ids          []string
	}{
		{"leafen_notification_events", `[[workspace_id]] = {:workspaceId} AND [[source_kind]] = 'comment' AND [[source_id]]`, comments},
		{"leafen_notifications", `[[id]]`, notices},
	} {
		if len(told.ids) == 0 || !tableKnown(app, told.table) {
			continue
		}
		encoded, err := json.Marshal(told.ids)
		if err != nil {
			return err
		}
		// Each opens its comment at the page's address, #comment- and its ID.
		params := dbx.Params{
			"workspaceId": workspaceID, "ids": string(encoded), "pageId": place.PageID,
			"title": notificationEventTitle(title), "path": pagePathPrefix + url.PathEscape(place.TargetID),
		}
		if _, err := app.DB().NewQuery(`
			UPDATE {{` + told.table + `}} SET [[page_id]] = {:pageId}` + setCommentBlockSQL(params, blockID) + `, [[title]] = {:title},
				[[target]] = CASE WHEN instr([[target]], '#') > 0 THEN {:path} || substr([[target]], instr([[target]], '#')) ELSE [[target]] END
			WHERE ` + told.which + ` IN (SELECT [[value]] FROM json_each({:ids}))
		`).Bind(params).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// noticesOfComments are the notices that open each comment going, by the
// comment: a page's notices are read once for all that leave it, as none is
// found by its comment alone.
func noticesOfComments(app core.App, moves []commentsGoing) (map[string][]string, error) {
	notices := map[string][]string{}
	if !tableKnown(app, "leafen_notifications") {
		return notices, nil
	}
	type kept struct{ workspaceID, pageID string }
	leaving := map[kept][]string{}
	for _, move := range moves {
		on := kept{move.WorkspaceID, move.FromPageID}
		leaving[on] = append(leaving[on], move.Comments...)
	}
	for on, comments := range leaving {
		encoded, err := json.Marshal(comments)
		if err != nil {
			return nil, err
		}
		rows := []struct {
			ID        string `db:"id"`
			CommentID string `db:"comment_id"`
		}{}
		if err := app.DB().NewQuery(`
			SELECT [[id]], [[comment_id]] FROM {{leafen_notifications}} INDEXED BY [[idx_leafen_notifications_page_cleanup]]
			WHERE [[page_id]] = {:pageId} AND [[workspace_id]] = {:workspaceId}
				AND [[comment_id]] IN (SELECT [[value]] FROM json_each({:comments}))
		`).Bind(dbx.Params{"pageId": on.pageID, "workspaceId": on.workspaceID, "comments": string(encoded)}).All(&rows); err != nil {
			return nil, err
		}
		for _, row := range rows {
			notices[row.CommentID] = append(notices[row.CommentID], row.ID)
		}
	}
	return notices, nil
}
