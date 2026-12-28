package app

import (
	"database/sql"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// authorizeMCPReplyTarget is where a reply goes: the discussion of the
// comment or discussion it names, on whatever page that is, as Notion's MCP
// finds it by that ID alone (seen 2026-11-11: page_id, and a discussion://
// address's page and block, aren't looked at). One the connection can't
// reach is answered as one that isn't there, named as the agent wrote it
// (named) — a discussion's address or an ID without its dashes is looked
// for by the ID it stands for, and the refusal names what was sent, as
// every not-found answer does.
func authorizeMCPReplyTarget(
	app core.App, authority mcpAuthority, id, named, kind string,
) (mcpCommentTargetAuthorization, error) {
	if !validCommentIdentifier(id) {
		return mcpCommentTargetAuthorization{}, mcpReplyTargetMissing(named, kind)
	}
	// A comment is named by the ID the MCP or the public API gives it
	// (mcpCommentInternalID).
	commentID := mcpCommentInternalID(app, id)
	row := storedComment{}
	err := app.DB().NewQuery(`
		SELECT [[page_id]],[[target_kind]],[[target_id]] FROM {{leafen_comments}}
		WHERE [[id]]={:id} LIMIT 1
	`).Bind(dbx.Params{"id": commentID}).One(&row)
	if errors.Is(err, sql.ErrNoRows) {
		return mcpCommentTargetAuthorization{}, mcpReplyTargetMissing(named, kind)
	}
	if err != nil {
		return mcpCommentTargetAuthorization{}, failedBecause(errMCPToolFailed, err)
	}
	target := nativePageCommentTarget(row.PageID)
	if row.TargetKind == commentTargetDatabaseRow {
		target = nativeCommentTarget{Kind: commentTargetDatabaseRow, ID: row.TargetID, StoragePageID: row.PageID}
	} else if row.TargetID != "" {
		target = nativePageCommentTarget(row.TargetID)
	}
	if err := refuseClosedComment(app, authority.PrincipalID, commentID); errors.Is(err, errCommentNotFound) {
		return mcpCommentTargetAuthorization{}, mcpReplyTargetMissing(named, kind)
	} else if err != nil {
		return mcpCommentTargetAuthorization{}, failedBecause(errMCPToolFailed, err)
	}
	if _, err := authorizeMCPCommentTargetCurrent(app, authority, target, permissionWorkspaceRead); err != nil {
		if errors.Is(err, errMCPScopeDenied) {
			return mcpCommentTargetAuthorization{}, mcpReplyTargetMissing(named, kind)
		}
		return mcpCommentTargetAuthorization{}, err
	}
	// Reading it, the account may still not comment there, or it is in Trash.
	authorization, err := authorizeMCPCommentTargetCurrent(app, authority, target, permissionWorkspaceWrite)
	if err != nil {
		return mcpCommentTargetAuthorization{}, err
	}
	return mcpCommentTargetAuthorization{Authorization: authorization, PageID: target.ID, CommentID: commentID}, nil
}

// mcpReplyTargetMissing is Notion's refusal of a reply to a comment or a
// discussion it can't find (seen 2026-11-11). One named by an ID's first
// characters alone is told to give the whole ID: told only there was no
// such comment "that you can reach here", under a refusal of reach, an
// agent that sent a comment's first eight characters took it for a
// permission it lacked (2026-12-03). A whole ID that names none is answered
// under the comment's not-found code, as every ID a tool finds nothing by
// is (mcpFoundNone); one it can't reach is still answered as one that isn't
// there.
func mcpReplyTargetMissing(id, kind string) error {
	if mcpIDCutShort(id) {
		return mcpInvalid("%q is the start of a %s's ID, not all of it: give its whole ID, 36 characters with the dashes, "+
			"as notion-get-comments lists it", id, kind)
	}
	return mcpFoundNone(errorCodeCommentNotFound, "There's no %s with ID: %s that you can reach here; check that you can open it and that this is its workspace: notion-get-comments lists a page's discussions.", kind, id)
}

// mcpIDCutShort says whether what was written is the start of an ID cut
// short: hexadecimal digits and dashes only, fewer digits than a UUID's 32,
// and not a fifteen-character Leafen ID.
func mcpIDCutShort(written string) bool {
	digits := 0
	for _, character := range written {
		switch {
		case strings.ContainsRune("0123456789abcdefABCDEF", character):
			digits++
		case character != '-':
			return false
		}
	}
	return digits > 0 && digits < 32 && len(written) != 15
}
