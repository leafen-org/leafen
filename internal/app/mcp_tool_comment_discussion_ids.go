package app

import (
	"fmt"
	"net/url"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// mcpDiscussionID is a discussion's address, as Notion's names one: its
// page, the block it is on — the page's own ID for one on the page — and
// the discussion's own ID (mcpDiscussionKey).
func mcpDiscussionID(app core.App, workspaceID, pageID, blockID, rootID string) string {
	return mcpDiscussionAddress(pageID, blockID, mcpDiscussionKey(app, workspaceID, rootID))
}

// mcpDiscussionAddress is the address of a discussion by its own ID.
func mcpDiscussionAddress(pageID, blockID, key string) string {
	if blockID == "" {
		blockID = pageID
	}
	return fmt.Sprintf("discussion://%s/%s/%s", pageID, blockID, key)
}

// mcpDiscussionKey is a discussion's own ID, apart from its first comment's,
// as Notion's MCP gives one (seen 2026-11-13: create-comment's id and
// discussion_id differ): the ID Leafen's Notion API names it by — the page's
// own discussion's for a thread left on the page itself
// (comment_page_discussion.go), else the one each of the thread's comments
// keeps, made from its first comment's ID and kept when that comment is
// deleted and a reply takes over (comment_thread_handover.go).
func mcpDiscussionKey(app core.App, workspaceID, rootID string) string {
	root := storedComment{}
	// dropped read: an id for the agent only; unread, the discussion goes by its root's own id
	if err := app.DB().NewQuery(`
		SELECT [[notion_discussion_id]],[[target_kind]],[[target_id]],[[block_id]],[[parent_id]],[[body_json]]
		FROM {{leafen_comments}} WHERE [[id]]={:id} AND [[workspace_id]]={:workspaceId}
	`).Bind(dbx.Params{"id": rootID, "workspaceId": workspaceID}).One(&root); err == nil && root.NotionDiscussionID != "" {
		if root.ParentID == "" && commentOnPageItself(root.BlockID, []byte(root.BodyJSON)) {
			// dropped write: the page's name is kept for the next answer; unmade, the thread goes by its own
			if name, err := pageDiscussionName(app, workspaceID, root.TargetKind, root.TargetID); err == nil {
				return name
			}
		}
		return root.NotionDiscussionID
	}
	key, err := notionRootCommentDiscussionID(workspaceID, rootID)
	if err != nil {
		return rootID
	}
	return key
}

// mcpDiscussionRootID is the first comment of the discussion an ID names
// in the connection's workspaces: a discussion's own ID read back — a page's
// own discussion by its oldest thread (pageDiscussionLead) —, or a comment's
// ID as it is (addresses given before named a discussion by its first
// comment, and a reply may name any of its comments).
func mcpDiscussionRootID(app core.App, authority mcpAuthority, id string) string {
	if len(authority.WorkspaceIDs) == 0 {
		return id
	}
	workspaces := make([]any, 0, len(authority.WorkspaceIDs))
	for _, workspaceID := range authority.WorkspaceIDs {
		workspaces = append(workspaces, workspaceID)
	}
	rootID := ""
	// dropped read: unread, the id is told as no discussion here and the agent may ask again; nothing is changed
	if err := app.DB().Select("id").From("leafen_comments").
		Where(dbx.And(dbx.In("workspace_id", workspaces...), dbx.HashExp{"notion_discussion_id": id, "parent_id": ""})).
		OrderBy("created_at", "id").Limit(1).Row(&rootID); err == nil && rootID != "" {
		return rootID
	}
	// dropped read: unread, the id is told as no discussion here and the agent may ask again; nothing is changed
	if lead, onPage, err := pageDiscussionLead(app, id, authority.reaches); err == nil && onPage {
		return lead.ID
	}
	return id
}

// parseMCPDiscussionID reads a discussion's address, or its bare ID, as its
// page, its block and its first comment (mcpDiscussionRootID).
func parseMCPDiscussionID(app core.App, authority mcpAuthority, raw string) (string, string, string, error) {
	pageID, blockID, id, err := parseMCPDiscussionAddress(raw)
	if err != nil {
		return "", "", "", err
	}
	return pageID, blockID, mcpDiscussionRootID(app, authority, id), nil
}

func parseMCPDiscussionAddress(raw string) (string, string, string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "", "", mcpInvalid("discussion_id is a discussion://… address or ID, as notion-get-comments gives it")
	}
	if !strings.HasPrefix(raw, "discussion://") {
		if !validCommentIdentifier(raw) {
			return "", "", "", mcpInvalid("discussion_id is a discussion://… address or ID, as notion-get-comments gives it")
		}
		return "", "", mcpDiscussionIDDashed(raw), nil
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return "", "", "", mcpInvalid("discussion_id is a discussion://… address or ID, as notion-get-comments gives it")
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	// discussion://<id> alone, as a block's fetch names a discussion on its
	// own words (mcpBlockFetchDiscussions), is that discussion by its ID.
	if len(parts) == 1 && parts[0] == "" && validCommentIdentifier(parsed.Host) {
		return "", "", mcpDiscussionIDDashed(parsed.Host), nil
	}
	if len(parts) != 2 || !validCommentIdentifier(parts[1]) {
		return "", "", "", mcpInvalid("discussion_id is a discussion://… address or ID, as notion-get-comments gives it")
	}
	// "page" named the page's own in addresses given before.
	pageID, blockID := mcpDiscussionIDDashed(parsed.Host), mcpDiscussionIDDashed(parts[0])
	if blockID == "page" || blockID == pageID {
		blockID = ""
	}
	return pageID, blockID, mcpDiscussionIDDashed(parts[1]), nil
}

// mcpDiscussionIDDashed is an ID of a discussion's address with its dashes:
// one of 32 lowercase hexadecimal digits names the same page, block or
// discussion as the dashed UUID it stands for, as every other ID an agent
// gives does (normalizeNotionUUIDRequest), so a discussion found once by its
// ID is found again by it written either way; any other ID stays as it is.
func mcpDiscussionIDDashed(id string) string {
	if dashed, ok := normalizeNotionUUIDRequest(id); ok {
		return dashed
	}
	return id
}

// mcpNamesPageDiscussion says whether a discussion's address, or its bare
// ID, names a page's own discussion (comment_page_discussion.go) in the
// connection's workspaces, which takes a comment sent to it as a thread of
// its own and is resolved as a whole.
func mcpNamesPageDiscussion(app core.App, authority mcpAuthority, raw string) bool {
	_, _, id, err := parseMCPDiscussionAddress(raw)
	if err != nil {
		return false
	}
	// dropped read: unread, the id names the thread it was found by, as before
	_, _, named, err := pageDiscussionNamed(app, id, authority.reaches)
	return err == nil && named
}
