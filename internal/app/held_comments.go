package app

import (
	"encoding/json"
	"reflect"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A legal hold keeps pages from being deleted for good, but not their
// comments: whoever wrote one may still delete it or write over it, and it
// went from the page, its versions, the evidence and the audit log at once.
// Nobody is stopped or told now either. What goes is kept apart instead, in
// the transaction it goes in, so a comment that can't be kept isn't deleted:
// its words, what it was left on, its files and reactions, who wrote it and
// who deleted or changed it, and when each was.
//
// A comment is kept when an active hold covers the page it is on, as a
// deletion for good asks (legalHoldRetainsPageSQL), or is set on whoever
// wrote it, wherever that was. The line names those holds and stays while one
// of them, or one made since, covers it; then it goes when the 30 days of
// what is deleted for good are over (held_comments_retention.go).
//
// Only a content search's file reads these lines
// (organization/organization_discovery_comments.go). No screen, tool,
// search, notice, version or export of pages does, so whoever reads the page
// sees a deleted comment as deleted. A backup has them, being the data itself.

const (
	heldCommentEdited  = "edited"
	heldCommentDeleted = "deleted"
)

// goingComments are those about to be deleted or written over: those
// Where picks, [[comment]] each one's row, and who does it, when; With is the
// page or the database item they go with, "" for one deleted itself.
type goingComments struct {
	What    string
	With    string
	Where   string
	Params  dbx.Params
	ActorID string
	At      time.Time
}

// keepHeldComments keeps, of the workspace's comments going, those a legal
// hold covers. It is asked in the transaction they go in, before they do. A
// line has the name of the page the comment is on, or for a database item
// without one, as while it is being deleted, of the page holding its database.
func keepHeldComments(app core.App, workspaceID string, going goingComments) error {
	if active, err := legalHoldActiveOverWorkspace(app, workspaceID); err != nil || !active {
		return err
	}
	reactions := `'[]'`
	if going.What == heldCommentDeleted {
		reactions = `(SELECT json_group_array(json_object('emoji', [[emoji]], 'userId', [[user_id]], 'createdAt', [[created_at]])) FROM (
				SELECT [[emoji]], [[user_id]], [[created_at]] FROM {{leafen_comment_reactions}}
				WHERE [[comment_id]] = [[gone]].[[id]] ORDER BY [[created_at]], [[user_id]], [[emoji]]))`
	}
	params := dbx.Params{
		"heldWorkspace": workspaceID, "heldWhat": going.What, "heldWith": going.With, "heldBy": going.ActorID,
		"heldThrough": commentConnectionOf(app).Name, "heldAt": going.At.UTC().UnixMilli(),
	}
	for name, value := range going.Params {
		params[name] = value
	}
	// The holds are asked of once for each page and writer, not for each
	// comment: thousands may go with one page.
	kept := []heldCommentKept{}
	if err := app.DB().NewQuery(`
		WITH [[gone]] AS MATERIALIZED (
			SELECT [[comment]].*, CASE WHEN [[comment]].[[target_kind]] = 'database_row' THEN [[comment]].[[target_id]]
				ELSE [[comment]].[[page_id]] END AS [[on_page]]
			FROM {{leafen_comments}} AS [[comment]]
			WHERE [[comment]].[[workspace_id]] = {:heldWorkspace} AND ` + going.Where + `
		),
		[[covered]] AS MATERIALIZED (
			SELECT [[line]].[[on_page]], [[line]].[[author_id]], ` + heldCommentHoldsSQL("[[line]]", "[[line]].[[on_page]]") + ` AS [[holds]]
			FROM (SELECT DISTINCT [[on_page]], [[author_id]], [[workspace_id]] FROM [[gone]]) AS [[line]]
		)
		INSERT INTO {{leafen_held_comments}} ([[comment_id]], [[what]], [[gone_with]], [[workspace_id]], [[page_id]], [[target_kind]], [[target_id]],
			[[page_title]], [[block_id]], [[parent_id]], [[author_id]], [[written_through]], [[body_json]], [[reactions_json]],
			[[created_at]], [[edited_at]], [[changed_by]], [[changed_through]], [[changed_at]], [[holds_json]])
		SELECT [[gone]].[[id]], {:heldWhat}, {:heldWith}, [[gone]].[[workspace_id]], [[gone]].[[page_id]],
			[[gone]].[[target_kind]], [[gone]].[[target_id]],
			COALESCE(NULLIF((SELECT [[title]] FROM {{leafen_pages}} WHERE [[id]] = [[gone]].[[on_page]]), ''),
				(SELECT [[title]] FROM {{leafen_pages}} WHERE [[id]] = [[gone]].[[page_id]]), ''),
			[[gone]].[[block_id]], [[gone]].[[parent_id]], [[gone]].[[author_id]], [[gone]].[[connection_name]],
			[[gone]].[[body_json]], ` + reactions + `, [[gone]].[[created_at]], [[gone]].[[edited_at]],
			{:heldBy}, {:heldThrough}, {:heldAt}, [[covered]].[[holds]]
		FROM [[gone]] JOIN [[covered]] ON [[covered]].[[on_page]] = [[gone]].[[on_page]] AND [[covered]].[[author_id]] = [[gone]].[[author_id]]
		WHERE [[covered]].[[holds]] != '[]'
		RETURNING [[id]], [[comment_id]], [[body_json]]
	`).Bind(params).All(&kept); err != nil || len(kept) == 0 {
		return err
	}
	return keepHeldCommentsParts(app, workspaceID, kept)
}

type heldCommentKept struct {
	ID        int64  `db:"id"`
	CommentID string `db:"comment_id"`
	Body      string `db:"body_json"`
}

// keepHeldCommentsParts keeps what the comments just kept have beside their
// rows: their files, held from their clean-up while the line stays
// (heldCommentNamesFileSQL), and who wrote one an import brought from someone with
// no account here, whose record goes with the comment.
func keepHeldCommentsParts(app core.App, workspaceID string, kept []heldCommentKept) error {
	lines := make([]int64, 0, len(kept))
	for _, one := range kept {
		lines = append(lines, one.ID)
	}
	encoded, err := json.Marshal(lines)
	if err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`
		INSERT OR IGNORE INTO {{leafen_held_comment_files}} ([[file_id]], [[line_id]])
		SELECT [[reference]].[[file_id]], [[line]].[[id]]
		FROM json_each({:lines}) AS [[one]]
		JOIN {{leafen_held_comments}} AS [[line]] ON [[line]].[[id]] = [[one]].[[value]]
		JOIN {{leafen_file_references}} AS [[reference]] ON [[reference]].[[workspace_id]] = [[line]].[[workspace_id]]
			AND [[reference]].[[page_id]] = [[line]].[[page_id]] AND [[reference]].[[owner_kind]] = {:ownerKind}
			AND [[reference]].[[owner_id]] = [[line]].[[comment_id]]
	`).Bind(dbx.Params{"lines": string(encoded), "ownerKind": productFileReferenceOwnerComment}).Execute(); err != nil {
		return err
	}
	bodies := make(map[string]json.RawMessage, len(kept))
	for _, one := range kept {
		bodies[one.CommentID] = json.RawMessage(one.Body)
	}
	writers, err := importedCommentWriters(app, workspaceID, bodies)
	if err != nil {
		return err
	}
	for _, one := range kept {
		writer, brought := writers[one.CommentID]
		if !brought || writer.Name == "" {
			continue
		}
		if _, err := app.DB().NewQuery(`UPDATE {{leafen_held_comments}} SET [[author_name]] = {:name}
			WHERE [[id]] = {:id}`).Bind(dbx.Params{"name": writer.Name, "id": one.ID}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// heldCommentHoldsSQL is, as a JSON array of their IDs in SQL, the active
// legal holds that cover a comment (line, the alias of its row or of the line
// kept of it) on the page (page, an SQL value).
func heldCommentHoldsSQL(line, page string) string {
	return `(SELECT json_group_array([[id]]) FROM (SELECT [[id]] FROM (` +
		legalHoldsRetainingPageSQL(page, line+`.[[workspace_id]]`) + `
		UNION ` + legalHoldsOfPersonSQL(line+`.[[author_id]]`, line+`.[[workspace_id]]`) + `) ORDER BY [[id]]))`
}

// keepHeldComment is keepHeldComments for one comment about to be deleted or
// written over (what) by the person.
func keepHeldComment(app core.App, comment storedComment, what, actorID string) error {
	return keepHeldComments(app, comment.WorkspaceID, goingComments{
		What: what, ActorID: actorID, At: time.Now(),
		Where: `[[comment]].[[id]] = {:goingComment}`, Params: dbx.Params{"goingComment": comment.ID},
	})
}

// sameCommentBody is whether two stored bodies of a comment say the same.
func sameCommentBody(one, other string) bool {
	var left, right any
	return one == other || json.Unmarshal([]byte(one), &left) == nil && json.Unmarshal([]byte(other), &right) == nil && reflect.DeepEqual(left, right)
}

// heldCommentsKeepWorkspaceSQL is true, in SQL, when the workspace (an SQL
// value) has a line the hold of a scope (scope, the alias of a
// leafen_organization_legal_hold_scopes row) keeps: the workspace can't go
// whole then. A line names the holds it was kept for, and one set since on
// whoever wrote the comment covers it as well; one set since on its page
// keeps the workspace by the page.
func heldCommentsKeepWorkspaceSQL(scope, workspaceID string) string {
	return `EXISTS (SELECT 1 FROM {{leafen_held_comments}} AS [[held_line]] WHERE [[held_line]].[[workspace_id]] = ` + workspaceID + `
		AND (` + scope + `.[[kind]] = 'custodian' AND [[held_line]].[[author_id]] = ` + scope + `.[[target_id]]
			OR EXISTS (SELECT 1 FROM json_each([[held_line]].[[holds_json]]) AS [[held_for]] WHERE [[held_for]].[[value]] = ` + scope + `.[[hold_id]])))`
}

// heldCommentNamesFileSQL is true, in SQL, while a line kept of a comment
// names the file (an SQL value): what the comment had goes with the line, no
// sooner, whichever holds were released or made meanwhile.
func heldCommentNamesFileSQL(fileID string) string {
	return `EXISTS (SELECT 1 FROM {{leafen_held_comment_files}} AS [[held_comment_file]]
			WHERE [[held_comment_file]].[[file_id]] = ` + fileID + `)`
}

// heldCommentFileKeptNow says whether a legal hold in force covers a line that
// names the file, one the line was kept for or one made since: nobody deletes
// the file then. A line only its last days keep stops nobody: whoever deletes
// a file nothing else uses is told nothing of a comment that is gone.
func heldCommentFileKeptNow(app core.App, fileID string) (bool, error) {
	var kept bool
	err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_held_comment_files}} AS [[held_comment_file]]
		JOIN {{leafen_held_comments}} AS [[kept]] ON [[kept]].[[id]] = [[held_comment_file]].[[line_id]]
		WHERE [[held_comment_file]].[[file_id]] = {:fileId} AND (` + heldCommentForActiveHoldSQL("[[kept]].[[holds_json]]") + `
			OR ` + heldCommentHoldsSQL("[[kept]]", heldCommentPageSQL) + ` != '[]'))`).Bind(dbx.Params{"fileId": fileID}).Row(&kept)
	return kept, err
}

// heldCommentPageSQL is the page a line kept, [[kept]], is asked of: a
// database item's comment by the item.
const heldCommentPageSQL = `CASE WHEN [[kept]].[[target_kind]] = 'database_row' THEN [[kept]].[[target_id]] ELSE [[kept]].[[page_id]] END`

// heldCommentForActiveHoldSQL is true, in SQL, while one of the holds a line
// names (holds, its holds_json) is active.
func heldCommentForActiveHoldSQL(holds string) string {
	return `EXISTS (SELECT 1 FROM json_each(` + holds + `) AS [[named_hold]]
			JOIN {{leafen_organization_legal_holds}} AS [[line_hold]] ON [[line_hold]].[[id]] = [[named_hold]].[[value]]
			WHERE [[line_hold]].[[status]] = 'active')`
}

// keepHeldCommentsOfRows keeps those of the comments on database items about
// to be deleted for good, which go with them (leafen_database_row_comments_DELETE).
// rows is a SELECT of the items' IDs, or an SQL list of them. Who deleted the
// items isn't said: their end comes 30 days after a person's press, or by
// itself, and the audit log says which.
func keepHeldCommentsOfRows(app core.App, workspaceID, rows string, params dbx.Params) error {
	return keepHeldComments(app, workspaceID, goingComments{
		What: heldCommentDeleted, With: commentTargetDatabaseRow, At: time.Now(), Params: params,
		Where: `[[comment]].[[target_kind]] = 'database_row' AND [[comment]].[[target_id]] IN (` + rows + `)`,
	})
}

// keepHeldCommentsOfPage keeps those of the comments on a page about to be
// deleted for good, which go with it, as keepHeldCommentsOfRows does.
func keepHeldCommentsOfPage(app core.App, workspaceID, pageID string) error {
	return keepHeldComments(app, workspaceID, goingComments{
		What: heldCommentDeleted, With: commentTargetPage, At: time.Now(),
		Where: `[[comment]].[[page_id]] = {:goingPage}`, Params: dbx.Params{"goingPage": pageID},
	})
}
