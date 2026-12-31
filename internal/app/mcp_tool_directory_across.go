package app

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// On a connection reaching several workspaces, notion-get-users given none
// reads the person's people in all of them, as a person is one account on
// the server whichever workspaces they are in (2026-12-02: an agent of three
// workspaces was asked which one with every call, though the person it
// looked for was the same in each). One asked for by user_id is read in the
// first of them that has them, as the connection's person reads them there;
// the list is the directories the person may list — none where they are a
// guest (mcpGuestPeopleListRefusal) — merged by ID, each person once, with
// their email where any of those directories gives it.

// mcpUsersAcrossWorkspaces says whether a get-users call reads every
// workspace the connection reaches.
func mcpUsersAcrossWorkspaces(authority mcpAuthority, input notionMCPGetUsersInput) bool {
	return strings.TrimSpace(input.TeamspaceID) == "" && len(authority.WorkspaceIDs) > 1 &&
		(strings.TrimSpace(input.UserID) != "" || len(authority.ownWorkspaceIDs()) > 1)
}

func getMCPUsersAcrossWorkspaces(
	ctx context.Context, app core.App, authority mcpAuthority, input notionMCPGetUsersInput,
) (*mcp.CallToolResult, notionMCPGetUsersOutput, error) {
	if strings.TrimSpace(input.UserID) != "" {
		var first error
		for _, workspaceID := range authority.WorkspaceIDs {
			one := input
			one.TeamspaceID = workspaceID
			result, output, err := getMCPUsers(ctx, app, one)
			if err == nil && len(output.Results) > 0 {
				return result, output, nil
			}
			if err != nil && first == nil {
				first = err
			}
			if errors.Is(err, errMCPToolInvalid) {
				return nil, notionMCPGetUsersOutput{}, err
			}
		}
		if first != nil && !errors.Is(first, errMCPScopeDenied) {
			return nil, notionMCPGetUsersOutput{}, first
		}
		return nil, notionMCPGetUsersOutput{Object: "list", Results: []map[string]any{}, Type: "user", User: map[string]any{}}, nil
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
	listable := []string{}
	var refused error
	// A page plugin's workspace holds people of these, and its own account.
	own := authority.ownWorkspaceIDs()
	for _, workspaceID := range own {
		if _, err := selectMCPWorkspace(app, authority, mcpWorkspaceInput{WorkspaceID: workspaceID}, permissionWorkspaceRead); err != nil {
			if !errors.Is(err, errMCPScopeDenied) {
				return nil, notionMCPGetUsersOutput{}, err
			}
			refused = err
			continue
		}
		listable = append(listable, workspaceID)
	}
	if len(listable) == 0 {
		return nil, notionMCPGetUsersOutput{}, mcpGuestPeopleListRefusal(app, authority, refused, true)
	}
	queryHash := mcpDirectoryQueryHash(query)
	cursor, err := decodeMCPUserDirectoryCursor(app, input.StartCursor, authority, "", queryHash, limit)
	if err != nil {
		return nil, notionMCPGetUsersOutput{}, mcpInvalid("start_cursor is the next_cursor this tool gave for the same query")
	}
	merged := map[string]storedNotionDirectoryPageRow{}
	emailedIn := map[string]bool{}
	permissionCursor := 0
	for _, workspaceID := range listable {
		var failed error
		emailed := readerEmails(app, true, authority.PrincipalID, workspaceID, &failed)
		rows, err := loadMCPUserDirectoryMatches(ctx, app, authority.PrincipalID, workspaceID, cursor.AfterUserID, limit+1, query, emailed)
		if err = cmp.Or(err, failed); err != nil {
			return nil, notionMCPGetUsersOutput{}, failedBecause(errMCPToolFailed, err)
		}
		if len(rows) > 0 {
			permissionCursor += rows[0].PermissionCursor
		}
		for _, row := range rows {
			if !row.ID.Valid || !row.Email.Valid || !row.EmailVerified.Valid {
				continue
			}
			if emailed(row.ID.String) {
				emailedIn[row.ID.String] = true
			}
			if failed != nil {
				return nil, notionMCPGetUsersOutput{}, failedBecause(errMCPToolFailed, failed)
			}
			merged[row.ID.String] = row
		}
	}
	if cursor.Version != 0 && cursor.PermissionCursor != permissionCursor {
		return nil, notionMCPGetUsersOutput{}, mcpInvalid("the workspaces' people changed since start_cursor: ask again without it")
	}
	ids := make([]string, 0, len(merged))
	for id := range merged {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	results := make([]map[string]any, 0, min(limit, len(ids)))
	for _, id := range ids[:min(limit, len(ids))] {
		row := merged[id]
		email, verified := row.Email.String, row.EmailVerified.Bool
		if !emailedIn[id] {
			email, verified = "", false
		}
		user, err := notionUserObjectFromFields(id, row.Name.String, row.Avatar.String, email, verified, requestOriginFromContext(ctx))
		if err != nil {
			return nil, notionMCPGetUsersOutput{}, failedBecause(errMCPToolFailed, err)
		}
		results = append(results, user)
	}
	output := notionMCPGetUsersOutput{Object: "list", Results: results, HasMore: len(ids) > limit, Type: "user", User: map[string]any{}}
	guests, guestsErr := mcpDirectoryGuestsNoted(app, own...)
	if guestsErr != nil {
		return nil, notionMCPGetUsersOutput{}, failedBecause(errMCPToolFailed, guestsErr)
	}
	output.Guests = guests
	if output.HasMore {
		encoded, err := encodeMCPUserDirectoryCursor(app, mcpUserDirectoryCursor{
			Version: mcpUserDirectoryCursorVersion, ConnectionID: authority.ConnectionID, PrincipalID: authority.PrincipalID,
			PermissionCursor: permissionCursor, QueryHash: queryHash, AfterUserID: ids[limit-1], Limit: limit,
		})
		if err != nil {
			return nil, notionMCPGetUsersOutput{}, failedBecause(errMCPToolFailed, err)
		}
		output.NextCursor = &encoded
	}
	return nil, output, nil
}
