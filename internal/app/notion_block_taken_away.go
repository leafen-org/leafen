package app

import (
	"database/sql"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A block its page's editor took away — a line joined into the one above it
// with Backspace at its start, a block deleted on the screen — reads through
// Notion's public API as Notion's does, not as one never there (seen
// 2026-12-02 through the API, a synthetic page's second line joined into the
// first in two tabs at two times): GET /v1/blocks/{id} answers it in the
// trash, in_trash and archived true, its type with no words (they went with
// the join), its parent as it stood, no children, last edited when it went;
// GET /v1/comments?block_id= lists none of its discussions (a joined line's
// stand under the line above, notion_comment_joined_away.go); its children
// aren't found, and a change to it is refused as to a block in the trash. A
// connection had read a joined discussion's block, named by the discussion,
// as not found.
//
// Leafen keeps no row of such a block, only its page history's: the span of
// it that ended when it went (leafen_page_history_block_spans), found by the
// block's own index (page_history_block_spans_block_index.go) in its
// workspace, and the version that ended it, whose time and
// person are its last edit. One still standing, or whose page the connection
// doesn't read, isn't answered here.

// notionTakenAwaySpan is the last span of a block a version ended.
type notionTakenAwaySpan struct {
	PageID       string        `db:"page_id"`
	ParentID     string        `db:"parent_id"`
	Type         string        `db:"type"`
	Content      string        `db:"content"`
	CreatedAt    int64         `db:"created_at"`
	ValidFrom    int64         `db:"valid_from"`
	ValidThrough sql.NullInt64 `db:"valid_through"`
}

// loadNotionTakenAwayBlockRead reads a block the editor took away as one in
// the trash (notionTrashedBlockRead), found where its page history keeps it.
func loadNotionTakenAwayBlockRead(
	app core.App, identity notionOAuthBearerIdentity, blockID string,
) (notionTrashedBlockRead, bool, error) {
	spans := []notionTakenAwaySpan{}
	if err := app.DB().NewQuery(`
		SELECT [[page_id]],[[parent_id]],[[type]],[[content]],[[created_at]],[[valid_from]],[[valid_through]]
		FROM {{` + pageHistoryBlockSpansTable + `}} INDEXED BY [[` + pageHistoryBlockSpansBlockIndex + `]]
		WHERE [[block_id]]={:id} AND [[workspace_id]]={:workspaceId}
		ORDER BY [[valid_from]] DESC LIMIT 1
	`).Bind(dbx.Params{"workspaceId": identity.WorkspaceID, "id": blockID}).All(&spans); err != nil {
		return notionTrashedBlockRead{}, false, err
	}
	if len(spans) == 0 || !spans[0].ValidThrough.Valid {
		return notionTrashedBlockRead{}, false, nil
	}
	span := spans[0]
	standing := 0
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_blocks}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": blockID}).Row(&standing); err != nil || standing > 0 {
		return notionTrashedBlockRead{}, false, err
	}
	page, err := authorizePageBody(app, identity.PrincipalID, span.PageID, permissionWorkspaceRead)
	if isPermissionDenied(err) || errors.Is(err, sql.ErrNoRows) || err == nil && (page.Workspace.WorkspaceID != identity.WorkspaceID ||
		!notionOAuthIdentityAllowsPage(app, identity, page)) {
		return notionTrashedBlockRead{}, false, nil
	}
	if err != nil {
		return notionTrashedBlockRead{}, false, err
	}
	// Who made it is who made its first version of the page; who took it
	// away and when, the version that ended it.
	made, err := notionPageHistoryVersionOf(app, span.PageID, `(SELECT MIN([[valid_from]]) FROM {{`+pageHistoryBlockSpansTable+`}}
		WHERE [[page_id]]={:pageId} AND [[block_id]]={:id})`, dbx.Params{"id": blockID})
	if err != nil {
		return notionTrashedBlockRead{}, false, err
	}
	went, err := notionPageHistoryVersionOf(app, span.PageID, "{:cursor}", dbx.Params{"cursor": span.ValidThrough.Int64 + 1})
	if err != nil {
		return notionTrashedBlockRead{}, false, err
	}
	if went.CreatedAt == 0 {
		return notionTrashedBlockRead{}, false, nil
	}
	content := json.RawMessage(span.Content)
	if !json.Valid(content) {
		content = json.RawMessage(`{}`)
	}
	return notionTrashedBlockRead{
		Authorization: notionBlockAuthorization{Identity: identity, Page: page},
		Tombstone: storedRecoverableBlockTrash{
			RootBlockID: blockID, OwnerID: page.Workspace.OwnerID, WorkspaceID: identity.WorkspaceID, PageID: span.PageID,
			ParentID: span.ParentID, DeletedBy: went.ActorID, DeletedAt: went.CreatedAt,
		},
		Snapshot: recoverableBlockTrashSnapshot{RootID: blockID, Blocks: []recoverableBlockTrashBlock{{
			ID: blockID, ParentID: span.ParentID, Type: span.Type, Content: content,
			CreatedBy: made.ActorID, Created: span.CreatedAt,
		}}},
	}, true, nil
}

// notionPageHistoryVersion is who made a page's version and when.
type notionPageHistoryVersion struct {
	ActorID   string `db:"actor_id"`
	CreatedAt int64  `db:"created_at"`
}

// notionPageHistoryVersionOf reads the page's version whose cursor the
// expression names; none read as zero.
func notionPageHistoryVersionOf(app core.App, pageID, cursor string, params dbx.Params) (notionPageHistoryVersion, error) {
	params["pageId"] = pageID
	versions := []notionPageHistoryVersion{}
	err := app.DB().NewQuery(`
		SELECT [[actor_id]],[[created_at]] FROM {{leafen_page_history_versions}}
		WHERE [[page_id]]={:pageId} AND [[version_cursor]]=` + cursor + ` LIMIT 1
	`).Bind(params).All(&versions)
	if err != nil || len(versions) == 0 {
		return notionPageHistoryVersion{}, err
	}
	return versions[0], nil
}
