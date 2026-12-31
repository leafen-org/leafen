package app

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// notion-get-users given a page reads the people its "@" offers there: the
// page's workspace's members and the guests the page is shared with —
// directly or through a page above it whose sharing it follows. A
// workspace's own list, and a search of it, stays its members', as Notion's
// API lists users; a guest is found by the page they were let into, so an
// agent can find and mention whom its person can mention on that page
// (2026-12-02: a page's guest showed in the page's "@" menu, and the agent
// found no one by that name).

// getMCPUsersOnPage is notion-get-users with page_id.
func getMCPUsersOnPage(
	ctx context.Context, app core.App, authority mcpAuthority, input notionMCPGetUsersInput,
) (*mcp.CallToolResult, notionMCPGetUsersOutput, error) {
	written := strings.TrimSpace(input.PageID)
	pageID := mcpLocalID(app, written)
	if containerID, found := resolveMCPDatabaseID(app, pageID); found {
		// A full-page database is found by its page, as notion-fetch reads it.
		if location, err := loadMCPDatabaseContainerLocation(app, containerID); err == nil && mcpFullPageDatabaseContainer(app, location.PageID) == containerID { // dropped read: reads an address only; unread, the id is read as a page's
			pageID = location.PageID
		}
	}
	_, page, readable := mcpListedPage(app, authority, pageID)
	if !readable {
		return nil, notionMCPGetUsersOutput{}, mcpNotFound("page", written)
	}
	workspaceID := page.GetString("workspace")
	sharedFrom := pageID
	if isDatabaseRowPageRecord(page) {
		row, err := authorizeDatabaseRowPage(app, authority.PrincipalID, pageID, permissionWorkspaceRead)
		if err != nil {
			return nil, notionMCPGetUsersOutput{}, mcpNotFound("page", written)
		}
		workspaceID, sharedFrom = row.WorkspaceID, row.ContainerPageID
	}
	if named := strings.TrimSpace(input.TeamspaceID); named != "" {
		workspace, err := selectMCPWorkspace(app, authority, mcpWorkspaceInput{TeamspaceID: named, PageChecked: true}, permissionWorkspaceRead)
		if err != nil {
			return nil, notionMCPGetUsersOutput{}, err
		}
		if workspace.WorkspaceID != workspaceID {
			return nil, notionMCPGetUsersOutput{}, mcpInvalid("page_id's page is in another workspace than the one named: give page_id alone")
		}
	}
	// One person by user_id is read in the page's workspace, as without a page.
	one := input
	one.PageID, one.TeamspaceID = "", workspaceID
	if strings.TrimSpace(input.UserID) != "" {
		return getMCPUsers(ctx, app, one)
	}
	query := strings.ToLower(strings.TrimSpace(input.Query))
	if utf8.RuneCountInString(query) > mcpDirectoryQueryMaxRunes {
		return nil, notionMCPGetUsersOutput{}, mcpInvalid("query is at most %d characters", mcpDirectoryQueryMaxRunes)
	}
	limit := input.PageSize
	if limit == 0 {
		limit = mcpUserDirectoryDefaultPageSize
	}
	if limit < 1 || limit > mcpUserDirectoryMaximumPageSize {
		return nil, notionMCPGetUsersOutput{}, mcpInvalid("page_size is from 1 to %d", mcpUserDirectoryMaximumPageSize)
	}
	if _, err := selectMCPWorkspace(app, authority, mcpWorkspaceInput{WorkspaceID: workspaceID}, permissionWorkspaceRead); err != nil {
		// A guest's agent given a name finds whom the guest's "@" finds by it
		// (mcp_tool_directory_page_guest.go); with none it is told so,
		// whatever else the connection reaches.
		if query != "" && input.StartCursor == "" {
			if found, guest, guestErr := mcpGuestPeopleOnPage(ctx, app, authority, workspaceID, query, limit); guestErr != nil {
				return nil, notionMCPGetUsersOutput{}, failedBecause(errMCPToolFailed, guestErr)
			} else if guest {
				return nil, found, nil
			}
		}
		within := authority
		within.WorkspaceIDs = []string{workspaceID}
		return nil, notionMCPGetUsersOutput{}, mcpGuestPeopleListRefusal(app, within, err, true)
	}
	// The page's own list continues only its own reading.
	queryHash := mcpDirectoryQueryHash(query + "\x00page:" + pageID)
	cursor, err := decodeMCPUserDirectoryCursor(app, input.StartCursor, authority, workspaceID, queryHash, limit)
	if err != nil {
		return nil, notionMCPGetUsersOutput{}, mcpInvalid("start_cursor is the next_cursor this tool gave for the same query")
	}
	var failed error
	emailed := readerEmails(app, true, authority.PrincipalID, workspaceID, &failed)
	rows, err := loadMCPUserDirectoryMatches(ctx, app, authority.PrincipalID, workspaceID, cursor.AfterUserID, limit+1, query, emailed)
	if err = cmp.Or(err, failed); err != nil || len(rows) == 0 {
		return nil, notionMCPGetUsersOutput{}, failedBecause(errMCPToolFailed, err)
	}
	permissionCursor := rows[0].PermissionCursor
	if cursor.Version != 0 && cursor.PermissionCursor != permissionCursor {
		return nil, notionMCPGetUsersOutput{}, mcpInvalid("the workspace's people changed since start_cursor: ask again without it")
	}
	people := map[string]storedNotionDirectoryUser{}
	for _, row := range rows {
		if row.ID.Valid && row.Email.Valid && row.EmailVerified.Valid {
			people[row.ID.String] = storedNotionDirectoryUser{ID: row.ID.String, Name: row.Name.String, Avatar: row.Avatar.String, Email: row.Email.String, EmailVerified: row.EmailVerified.Bool}
		}
	}
	guests, err := loadMCPPageGuests(app, workspaceID, sharedFrom)
	if err != nil {
		return nil, notionMCPGetUsersOutput{}, failedBecause(errMCPToolFailed, err)
	}
	for _, guest := range guests {
		if !emailed(guest.ID) {
			guest.Email, guest.EmailVerified = "", false
		}
		if guest.ID > cursor.AfterUserID && mcpDirectoryUserMatches(guest, query) {
			people[guest.ID] = guest
		}
	}
	ids := make([]string, 0, len(people))
	for id := range people {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	results := make([]map[string]any, 0, min(limit, len(ids)))
	for _, id := range ids[:min(limit, len(ids))] {
		person := people[id]
		if !emailed(id) {
			person.Email, person.EmailVerified = "", false
		}
		if failed != nil {
			return nil, notionMCPGetUsersOutput{}, failedBecause(errMCPToolFailed, failed)
		}
		user, err := notionUserObjectFromFields(id, person.Name, person.Avatar, person.Email, person.EmailVerified, requestOriginFromContext(ctx))
		if err != nil {
			return nil, notionMCPGetUsersOutput{}, failedBecause(errMCPToolFailed, err)
		}
		results = append(results, user)
	}
	output := notionMCPGetUsersOutput{Object: "list", Results: results, HasMore: len(ids) > limit, Type: "user", User: map[string]any{}}
	if output.HasMore {
		encoded, err := encodeMCPUserDirectoryCursor(app, mcpUserDirectoryCursor{
			Version: mcpUserDirectoryCursorVersion, ConnectionID: authority.ConnectionID, PrincipalID: authority.PrincipalID,
			WorkspaceID: workspaceID, PermissionCursor: permissionCursor, QueryHash: queryHash, AfterUserID: ids[limit-1], Limit: limit,
		})
		if err != nil {
			return nil, notionMCPGetUsersOutput{}, failedBecause(errMCPToolFailed, err)
		}
		output.NextCursor = &encoded
	}
	return nil, output, nil
}

// loadMCPPageGuests reads the guests a page is shared with, on it or on a
// page above it whose sharing it follows (loadPageAccessAncestorIDs), each
// with an account — by the one rule a workspace's guests are read by
// (guestSharesSQL).
func loadMCPPageGuests(app core.App, workspaceID, pageID string) ([]storedNotionDirectoryUser, error) {
	pageIDs, err := loadPageAccessAncestorIDs(app, workspaceID, pageID)
	if err != nil {
		if isPermissionDenied(err) {
			return nil, nil
		}
		return nil, err
	}
	encoded, err := json.Marshal(pageIDs)
	if err != nil {
		return nil, err
	}
	accountIDs := []string{}
	if err := app.DB().NewQuery(guestSharesSQL(`[[permission]].[[workspace_id]] = {:workspaceId} AND [[permission]].[[page_id]] IN (SELECT [[value]] FROM json_each({:pageIds}))`) + `
		SELECT DISTINCT [[account_id]] FROM [[guest_share]] WHERE [[account_id]] IS NOT NULL`).
		Bind(dbx.Params{"workspaceId": workspaceID, "pageIds": string(encoded)}).Column(&accountIDs); err != nil {
		return nil, err
	}
	if len(accountIDs) == 0 {
		return nil, nil
	}
	found, err := notionPeopleInWorkspace(app, workspaceID, accountIDs)
	if err != nil {
		return nil, err
	}
	guests := make([]storedNotionDirectoryUser, 0, len(found))
	for _, person := range found {
		guests = append(guests, person)
	}
	return guests, nil
}
