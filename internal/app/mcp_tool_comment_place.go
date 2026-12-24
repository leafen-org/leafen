package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Where create-comment puts a comment is read for that comment alone, not
// from the page's every comment, so a page takes an agent's comment however
// many it holds, as it takes a person's (2026-11-24: refused past 25,000):
// a reply's discussion from the comment it names up its parents. A comment
// given to the page alone starts a discussion of its own, as the page's
// comment box and the API's page comments do: Notion's screen draws each of
// its API's page comments as a thread of its own (seen 2026-12-01 in two
// tabs, after the box's own comments and a reply too).

// mcpCommentReadAuthorizer is how the comment tools read a target's
// comments: as the agent may read them now.
func mcpCommentReadAuthorizer(authority mcpAuthority, target nativeCommentTarget) func(core.App) (commentAuthorization, error) {
	return func(txApp core.App) (commentAuthorization, error) {
		return authorizeMCPCommentTargetCurrent(txApp, authority, target, permissionWorkspaceRead)
	}
}

// mcpCommentReplyRoot is the first comment of the discussion the comment id
// names is in, on the target; false for one not there.
func mcpCommentReplyRoot(app core.App, authority mcpAuthority, target nativeCommentTarget, id string) (commentRecord, bool, error) {
	root, found := commentRecord{}, false
	err := readCommentTargetSnapshot(app, target, mcpCommentReadAuthorizer(authority, target), func(txApp core.App, workspaceID string) error {
		seen := map[string]bool{}
		for at := id; ; {
			if seen[at] {
				return errMCPToolFailed
			}
			seen[at] = true
			records, err := readCommentTargetWindow(txApp, workspaceID, target, `AND [[id]]={:commentId}`, dbx.Params{"commentId": at}, 1)
			if err != nil {
				return err
			}
			switch {
			case len(records) == 0 && at == id:
				return nil
			case len(records) == 0:
				// A reply whose parent is gone.
				return errMCPToolFailed
			case records[0].ParentID == "":
				root, found = records[0], true
				return nil
			}
			at = records[0].ParentID
		}
	})
	return root, found, err
}

// mcpSubPageLineTarget is the sub-page an agent's comment on a block of a page
// goes to, where the block is its line (subPageLineSaysOnPage) and the agent
// may comment on it; nil for a comment that stays on the block.
func mcpSubPageLineTarget(
	app core.App, authority mcpAuthority, target mcpCommentTargetAuthorization, blockID, parentID string,
) (*mcpCommentTargetAuthorization, error) {
	if blockID == "" || parentID != "" {
		return nil, nil
	}
	if onPage, err := subPageLineSaysOnPage(app, target.Authorization.Target.ID, blockID); err != nil || !onPage {
		return nil, err
	}
	authorization, err := authorizeMCPCommentTargetCurrent(app, authority, nativePageCommentTarget(blockID), permissionWorkspaceWrite)
	if errors.Is(err, errMCPScopeDenied) || errors.Is(err, errMCPOutsideConnection) {
		return nil, nil
	}
	return &mcpCommentTargetAuthorization{Authorization: authorization}, err
}
