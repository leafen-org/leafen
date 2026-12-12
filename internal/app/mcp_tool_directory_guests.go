package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// notion-get-users' list is a workspace's members; its guests are in it only
// given page_id, a page shared with them, as that page's "@" offers them
// (mcp_tool_directory_page.go). Four agents of people looking for a guest to
// mention read the list without page_id, found no guest and no word of where
// one was, and went to a comment's author, a share's principal or the
// person's own screen (2026-12-05). So a list without page_id, of a
// workspace some page of which is shared with a guest, says where they are,
// and that the IDs a comment's author and a share give name them too; one of
// a workspace with no guests says nothing more.

const mcpDirectoryGuestsNote = "This list holds the workspace's members. Its guests are listed by the page they are shared: " +
	"notion-get-users with page_id gives that page's guests beside its members, with the IDs a mention takes " +
	"(<mention url=\"user://…\" />); a comment's author ID (its user-url) and a share's principalUserId " +
	"(GET /pages/{pageId}/public-mutations) name them too."

// mcpDirectoryGuestsNoted is the note a list of these workspaces' people
// carries, or "" for workspaces with no guest — a guest by the rule of the
// workspace's guests (workspaceHasGuestSQL), so the note speaks of guests
// where the guests' list holds one.
func mcpDirectoryGuestsNoted(app core.App, workspaceIDs ...string) (string, error) {
	for _, workspaceID := range workspaceIDs {
		guests := false
		if err := app.DB().NewQuery(workspaceHasGuestSQL).Bind(dbx.Params{"workspaceId": workspaceID}).Row(&guests); err != nil {
			return "", err
		}
		if guests {
			return mcpDirectoryGuestsNote, nil
		}
	}
	return "", nil
}
