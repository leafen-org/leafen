package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An MCP token's "콘텐츠 사용 권한" (PUT /mcp/connections/{id}/pages), chosen
// on its page by its person: what an MCP token reaches. An agent connection has none to choose.

// chooseMCPTokenPages turns its "모든 페이지" on, reaching every page its
// person reads, or narrows it to pages its person reads in its workspaces
// and the pages under them — none chosen, no page. Turned on, the pages
// chosen before stay with it, reaching nothing by themselves
// (connectionNarrowingOf), and turned off with no pageIds it is held to them
// again: let go, they were gone with nothing said, and off again it reached
// no page.
func chooseMCPTokenPages(event *core.RequestEvent, ownerID string, stored storedMCPToken) error {
	input := struct {
		AllPages bool      `json:"allPages"`
		PageIDs  *[]string `json:"pageIds"`
	}{}
	if err := event.BindBody(&input); err != nil {
		return bodyRefusal(errMCPTokenInvalid, "choice of pages", err)
	}
	// An agent connection reaches every page its person reads: it has no
	// pages to choose (connection_person_rights.go).
	if stored.Agent {
		return errAgentConnectionNotNarrowed
	}
	if input.PageIDs != nil && !input.AllPages {
		return holdMCPTokenToPages(event.App, ownerID, stored.ID, uniqueNonemptyStrings(*input.PageIDs))
	}
	_, err := event.App.DB().Update(mcpConnectionsTable, dbx.Params{"all_pages": input.AllPages}, dbx.HashExp{"id": stored.ID}).Execute()
	return err
}

// holdMCPTokenToPages narrows a token to pages its person opens in its workspaces.
func holdMCPTokenToPages(app core.App, ownerID, tokenID string, pageIDs []string) error {
	if len(pageIDs) > mcpTokenMostPages {
		return refuse(errMCPTokenInvalid, "%s, or turn allPages on", mcpTokenTooManyPages(len(pageIDs)))
	}
	workspaces := []string{}
	if err := app.DB().NewQuery(`SELECT [[workspace_id]] FROM {{leafen_mcp_connection_workspaces}} WHERE [[connection_id]] = {:id}`).
		Bind(dbx.Params{"id": tokenID}).Column(&workspaces); err != nil {
		return err
	}
	if err := mcpTokenPagesOpen(app, ownerID, pageIDs, workspaces); err != nil {
		return err
	}
	encoded, err := json.Marshal(pageIDs)
	if err != nil {
		return err
	}
	_, err = app.DB().Update(mcpConnectionsTable, dbx.Params{"all_pages": 0, "page_ids": string(encoded)}, dbx.HashExp{"id": tokenID}).Execute()
	return err
}

// mcpTokenTooManyPages is why a choice of more pages than a token keeps is refused.
func mcpTokenTooManyPages(count int) string {
	return fmt.Sprintf("pageIds lists %d pages, over %d: choose the pages above them", count, mcpTokenMostPages)
}

// mcpTokenPagesOpen refuses pages a token can't be kept to: each is one its
// person opens, in one of its workspaces. A page refused says why, by the
// field: told only to check the token's settings, a person choosing a page
// of another workspace read it as the app failing (2026-11-29).
func mcpTokenPagesOpen(app core.App, ownerID string, pageIDs, workspaces []string) error {
	field := apiErrorField{Name: "pageIds", Problem: "a page of another workspace, or one its person can't open"}
	for _, pageID := range pageIDs {
		page, err := authorizePage(app, ownerID, pageID, permissionWorkspaceRead)
		if isPermissionDenied(err) {
			return refusedFor(http.StatusBadRequest, errorCodeMCPTokenInvalid, "Page "+pageID+" isn't one this token's person can open.", field)
		}
		if err == nil && !slices.Contains(workspaces, page.Workspace.WorkspaceID) {
			return refusedFor(http.StatusBadRequest, errorCodeMCPTokenInvalid, "Page "+pageID+" is in another workspace: an MCP token reaches "+
				"pages of its one workspace. Make a token in that workspace for its pages.", field)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
