package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page's own comments — those left on the page itself, not on one of its
// blocks, on words or on a database page's property — are one discussion to
// a connection and to an agent: the API gives a page's comments one
// discussion_id, and MCP's get-comments one <discussion> of them all in the
// order they were written, a reply naming the comment it answers in
// reply-to-comment-id. The threads the page shows are that discussion's
// parts: each keeps the notion_discussion_id its comments are joined by, and
// only the name the discussion goes out under is the page's own
// (pageDiscussionName), the same whichever threads come and go. The
// discussion is open while one of its threads is — the lists then give all
// its comments, a resolved thread's too, and none once every thread is
// resolved, MCP the discussion as resolved with include_resolved. A comment
// sent to the discussion by its name starts a thread of its own; one sent by
// an older thread's own ID, as Leafen named threads before, answers in that
// thread.

// pageDiscussionPrefix starts the name a page's own discussion is kept by
// among the public identities (pageDiscussionName).
const pageDiscussionPrefix = "page-discussion:"

// commentOnPageItself says whether a thread's first comment, by its block
// and its body, was left on the page itself (above).
func commentOnPageItself(blockID string, body []byte) bool {
	if blockID != "" {
		return false
	}
	var anchor struct {
		Quote      string `json:"quote"`
		PropertyID string `json:"propertyId"`
	}
	return json.Unmarshal(body, &anchor) == nil && anchor.Quote == "" && anchor.PropertyID == ""
}

// commentOnPageItselfSQL holds for a first comment of {{leafen_comments}},
// named alias, that commentOnPageItself takes for one left on the page itself.
func commentOnPageItselfSQL(alias string) string {
	return fmt.Sprintf(`%[1]s.[[parent_id]]='' AND %[1]s.[[block_id]]=''
		AND COALESCE(json_extract(%[1]s.[[body_json]],'$.quote'),'')=''
		AND COALESCE(json_extract(%[1]s.[[body_json]],'$.propertyId'),'')=''`, alias)
}

// pageDiscussionName is the name a page's — or a database page's — own
// discussion goes out under, made for it once and kept, so that the name
// given out leads back to it (pageDiscussionLead).
func pageDiscussionName(app core.App, workspaceID, targetKind, targetID string) (string, error) {
	return ensureNotionObjectIdentity(app, notionObjectIdentityComment, workspaceID,
		pageDiscussionPrefix+targetKind+":"+targetID)
}

// pageDiscussionNamed reads a name as a page's own discussion, of a
// workspace takes allows: its workspace, and what it is on; false for any
// other name.
func pageDiscussionNamed(app core.App, name string, takes func(workspaceID string) bool) (string, nativeCommentTarget, bool, error) {
	identity, err := resolveNotionObjectIdentity(app, notionObjectIdentityComment, strings.TrimSpace(name))
	if errors.Is(err, errInvalidNotionObjectIdentity) {
		return "", nativeCommentTarget{}, false, nil
	}
	if err != nil {
		return "", nativeCommentTarget{}, false, err
	}
	rest, named := strings.CutPrefix(identity.InternalID, pageDiscussionPrefix)
	kind, targetID, _ := strings.Cut(rest, ":")
	if !named || !takes(identity.Workspace) || targetID == "" ||
		kind != commentTargetPage && kind != commentTargetDatabaseRow {
		return "", nativeCommentTarget{}, false, nil
	}
	return identity.Workspace, nativeCommentTarget{Kind: kind, ID: targetID}, true, nil
}

// pageDiscussionThreads are the first comments of the threads left on a page
// itself, resolved or not, oldest first; limit bounds how many, -1 none.
func pageDiscussionThreads(app core.App, workspaceID string, target nativeCommentTarget, limit int) ([]storedComment, error) {
	rows := []storedComment{}
	err := app.DB().NewQuery(`
		SELECT [[id]],[[workspace_id]],[[page_id]],[[target_kind]],[[target_id]],
			[[block_id]],[[parent_id]],[[author_id]],
			[[body_json]],[[notion_discussion_id]],[[resolved]],[[revision]],
			[[created_at]],[[updated_at]],[[edited_at]]
		FROM {{leafen_comments}} AS [[root]] INDEXED BY [[idx_leafen_comments_target_thread]]
		WHERE [[root]].[[workspace_id]]={:workspaceId} AND [[root]].[[target_kind]]={:targetKind}
			AND [[root]].[[target_id]]={:targetId} AND ` + commentOnPageItselfSQL("[[root]]") + `
		ORDER BY [[root]].[[created_at]],[[root]].[[id]] LIMIT {:limit}
	`).Bind(dbx.Params{
		"workspaceId": workspaceID, "targetKind": target.Kind, "targetId": target.ID, "limit": limit,
	}).All(&rows)
	return rows, err
}

// pageDiscussionLead is the oldest thread of the page discussion a name
// gives (pageDiscussionNamed), which a comment sent to it is authorized by;
// false for a name no page's discussion goes by, or a page without one.
func pageDiscussionLead(app core.App, name string, takes func(workspaceID string) bool) (storedComment, bool, error) {
	workspaceID, target, named, err := pageDiscussionNamed(app, name, takes)
	if err != nil || !named {
		return storedComment{}, false, err
	}
	threads, err := pageDiscussionThreads(app, workspaceID, target, 1)
	if err != nil || len(threads) == 0 {
		return storedComment{}, false, err
	}
	return threads[0], true, nil
}

// commentThreadOnPage says whether a comment's thread was left on the page
// itself, by its first comment, found by the ID the thread's comments keep;
// a comment no thread stands for now (one deleted, read from what stays of
// it) by its own.
func commentThreadOnPage(app core.App, row storedComment) (bool, error) {
	if row.BlockID != "" {
		return false, nil
	}
	body := ""
	err := app.DB().NewQuery(`
		SELECT [[body_json]] FROM {{leafen_comments}} INDEXED BY [[idx_leafen_comments_discussion_lookup]]
		WHERE [[workspace_id]]={:workspaceId} AND [[notion_discussion_id]]={:discussionId}
			AND [[target_kind]]={:targetKind} AND [[target_id]]={:targetId} AND [[parent_id]]=''
		LIMIT 1
	`).Bind(dbx.Params{
		"workspaceId": row.WorkspaceID, "discussionId": row.NotionDiscussionID,
		"targetKind": row.TargetKind, "targetId": row.TargetID,
	}).Row(&body)
	switch {
	case err == nil:
		return commentOnPageItself("", []byte(body)), nil
	case !errors.Is(err, sql.ErrNoRows):
		return false, err
	}
	return row.ParentID == "" && commentOnPageItself("", []byte(row.BodyJSON)), nil
}

// commentDiscussionName is the name a comment's discussion goes out under:
// the page's own discussion's for one left on the page itself, its
// thread's ID otherwise.
func commentDiscussionName(app core.App, row storedComment) (string, error) {
	onPage, err := commentThreadOnPage(app, row)
	if err != nil || !onPage {
		return row.NotionDiscussionID, err
	}
	return pageDiscussionName(app, row.WorkspaceID, row.TargetKind, row.TargetID)
}

// describe fills in what a comment's answer says of its discussion: the name
// it goes out under, each thread's told once for the answer, and whether it
// lost what it was left on.
func (originals *notionCommentOriginals) describe(app core.App, row storedComment, comment *notionComment) error {
	key := row.WorkspaceID + "/" + row.TargetKind + "/" + row.TargetID + "/" + row.NotionDiscussionID
	name, known := originals.names[key]
	if !known || row.NotionDiscussionID == "" {
		var err error
		if name, err = commentDiscussionName(app, row); err != nil {
			return err
		}
		if originals.names == nil {
			originals.names = map[string]string{}
		}
		originals.names[key] = name
	}
	deleted, err := originals.deleted(app, row)
	comment.DiscussionID, comment.OriginalContentDeleted = name, deleted
	return err
}

// commentInPageDiscussionSQL holds for a comment of {{leafen_comments}},
// named alias, whose thread was left on the page itself: its first comment,
// found by the ID the thread's comments keep, is one (commentOnPageItself).
func commentInPageDiscussionSQL(alias string) string {
	return fmt.Sprintf(`EXISTS (
		SELECT 1 FROM {{leafen_comments}} AS [[root]] INDEXED BY [[idx_leafen_comments_discussion_lookup]]
		WHERE [[root]].[[workspace_id]]=%[1]s.[[workspace_id]]
			AND [[root]].[[notion_discussion_id]]=%[1]s.[[notion_discussion_id]]
			AND [[root]].[[target_kind]]=%[1]s.[[target_kind]]
			AND [[root]].[[target_id]]=%[1]s.[[target_id]]
			AND `, alias) + commentOnPageItselfSQL("[[root]]") + `)`
}

// pageDiscussionOpenSQL holds while the page — or database page — a
// workspace's target names (each an expression of the query) has an open
// thread left on the page itself: its own discussion is open. It reads the
// target's threads, so a query asks it once for its target, never once per
// row (pageDiscussionOpen): bound to a row's own columns, a page whose own
// threads were all resolved read every thread of the page again for each
// of its comments.
func pageDiscussionOpenSQL(workspaceID, targetKind, targetID string) string {
	return `EXISTS (
		SELECT 1 FROM {{leafen_comments}} AS [[standing]] INDEXED BY [[idx_leafen_comments_target_thread]]
		WHERE [[standing]].[[workspace_id]]=` + workspaceID + `
			AND [[standing]].[[target_kind]]=` + targetKind + `
			AND [[standing]].[[target_id]]=` + targetID + `
			AND [[standing]].[[resolved]]=0 AND ` + commentOnPageItselfSQL("[[standing]]") + `)`
}

// pageDiscussionOpen says whether a page's own discussion is open
// (pageDiscussionOpenSQL).
func pageDiscussionOpen(app core.App, workspaceID, targetKind, targetID string) (bool, error) {
	open := false
	err := app.DB().NewQuery(`SELECT ` + pageDiscussionOpenSQL("{:workspaceId}", "{:targetKind}", "{:targetId}")).
		Bind(dbx.Params{"workspaceId": workspaceID, "targetKind": targetKind, "targetId": targetID}).Row(&open)
	return open, err
}

// notionCommentListedSQL holds for a comment of {{leafen_comments}} that a
// list gives: one of an open thread, or, in the list of a page itself
// (pageList), one of the page's own discussion while a thread of it is open
// — asked once of the list's own target, which its query binds as
// workspaceId, targetKind and targetId.
func notionCommentListedSQL(pageList bool) string {
	thread := `[[resolved]]=0 AND ` + notionCommentOpenSQL
	if !pageList {
		return thread
	}
	return `(CASE WHEN ` + commentInPageDiscussionSQL("{{leafen_comments}}") +
		` THEN ` + pageDiscussionOpenSQL("{:workspaceId}", "{:targetKind}", "{:targetId}") + ` ELSE (` + thread + `) END)`
}
