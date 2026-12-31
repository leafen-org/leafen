package app

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	mcpUserDirectoryDefaultPageSize = 100
	mcpUserDirectoryMaximumPageSize = 100
	mcpUserDirectoryCursorVersion   = 1
	mcpUserDirectoryCursorPrefix    = "hmuc1"
	mcpUserDirectoryCursorMaxLength = 1024
	mcpDirectoryQueryMaxRunes       = 200
)

var errMCPUserDirectoryCursorInvalid = errors.New("invalid MCP user directory cursor")

type notionMCPGetUsersInput struct {
	TeamspaceID string `json:"teamspace_id,omitempty" jsonschema:"A team from notion-get-teams, or a workspace from its workspaces: the workspace to read"`
	PageID      string `json:"page_id,omitempty" jsonschema:"A page: its workspace's members and the guests it is shared with, whom its @ menu offers"`
	UserID      string `json:"user_id,omitempty" jsonschema:"One user's ID, or self"`
	Query       string `json:"query,omitempty" jsonschema:"Part of a name or email, in any case"`
	StartCursor string `json:"start_cursor,omitempty" jsonschema:"The last answer's next_cursor, to go on from there"`
	PageSize    int    `json:"page_size,omitzero" jsonschema:"Maximum users to return, from 1 to 100"`
}

type notionMCPGetUsersOutput struct {
	Object     string           `json:"object"`
	Results    []map[string]any `json:"results"`
	NextCursor *string          `json:"next_cursor"`
	HasMore    bool             `json:"has_more"`
	Type       string           `json:"type"`
	User       map[string]any   `json:"user"`
	// Guests says where the workspace's guests are listed (mcp_tool_directory_guests.go).
	Guests string `json:"guests,omitempty"`
}

type mcpUserDirectoryCursor struct {
	Version          int    `json:"v"`
	ConnectionID     string `json:"c"`
	PrincipalID      string `json:"p"`
	WorkspaceID      string `json:"w"`
	PermissionCursor int    `json:"r"`
	QueryHash        string `json:"q"`
	AfterUserID      string `json:"a"`
	Limit            int    `json:"l"`
}

func registerMCPDirectoryTools(
	server *mcp.Server,
	app core.App,
	readOnly *mcp.ToolAnnotations,
) {
	mcp.AddTool(server, &mcp.Tool{
		Name: "notion-get-teams", Title: "Get Leafen teams",
		Description: "List the teamspaces of this connection's workspaces, split by whether the person is in them, with the workspaces.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input notionMCPGetTeamsInput) (*mcp.CallToolResult, notionMCPGetTeamsOutput, error) {
		return getMCPTeams(ctx, app, input)
	})
	mcp.AddTool(server, &mcp.Tool{
		Name: "notion-get-users", Title: "Get Leafen users",
		Description: "List the workspace's people — on a connection reaching several, all their people, each once, unless workspace_id or teamspace_id names one — or read one user, a guest too, by user_id: the ID comments, fetch and sharing name them by, or Leafen's own. The list holds members, and given page_id that page's guests, to find and mention there; a list of a workspace with guests says so in its guests field. An agent working as a guest reads people by user_id, or with page_id and a name in query those its own @ on that page finds; as a guest or a restricted member, it reads others without their emails, as its person's screen shows them.",
		Annotations: readOnly,
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input notionMCPGetUsersInput) (*mcp.CallToolResult, notionMCPGetUsersOutput, error) {
		return getMCPUsers(ctx, app, input)
	})
}

func getMCPUsers(
	ctx context.Context,
	app core.App,
	input notionMCPGetUsersInput,
) (*mcp.CallToolResult, notionMCPGetUsersOutput, error) {
	authority, err := mcpAuthorityFromContext(ctx)
	if err != nil {
		return nil, notionMCPGetUsersOutput{}, err
	}
	if strings.TrimSpace(input.PageID) != "" {
		// The people a page's "@" offers, its guests too (mcp_tool_directory_page.go).
		return getMCPUsersOnPage(ctx, app, authority, input)
	}
	if mcpUsersAcrossWorkspaces(authority, input) {
		return getMCPUsersAcrossWorkspaces(ctx, app, authority, input)
	}
	userID := strings.TrimSpace(input.UserID)
	// One person asked for by user_id is read as the connection's person
	// reads them (mcpPersonAsReader), a guest's agent too; the workspace's
	// list stays its members' (mcpGuestPeopleListRefusal).
	workspace, err := selectMCPWorkspace(app, authority, mcpWorkspaceInput{
		TeamspaceID: strings.TrimSpace(input.TeamspaceID), AllowImplicit: true, PageChecked: userID != "",
	}, permissionWorkspaceRead)
	if err != nil {
		return nil, notionMCPGetUsersOutput{}, mcpGuestPeopleListRefusal(app, authority, err, userID == "")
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
	if userID != "" {
		if input.StartCursor != "" {
			return nil, notionMCPGetUsersOutput{}, mcpInvalid("user_id asks for one user: leave start_cursor out")
		}
		internalID := userID
		if userID == "self" {
			internalID = authority.PrincipalID
		} else if kept := notionPersonReferenceID(userID); validImportedPeopleSourceID(kept) {
			// A Notion person an import kept, by their person values' ID (mcp_tool_directory_kept.go).
			return mcpKeptNotionUser(app, workspace.WorkspaceID, kept)
		} else if internalID = leafenPersonReference(userID); !validNotionCompatibleInternalID(internalID) {
			// Its Notion-compatible ID, or its Leafen ID as Leafen's own API names people.
			return nil, notionMCPGetUsersOutput{}, mcpInvalid("user_id is an ID notion-get-users gives, or self")
		}
		user, found, err := mcpPersonAsReader(app, authority, workspace.WorkspaceID, internalID)
		if err == nil && !found {
			// One a copy brought into the workspace reads by the name it kept (workspace_carried_people.go).
			user, found, err = carriedNotionDirectoryUser(app, authority.PrincipalID, workspace.WorkspaceID, internalID)
		}
		if err != nil {
			return nil, notionMCPGetUsersOutput{}, failedBecause(errMCPToolFailed, err)
		}
		results := []map[string]any{}
		// They are read with the email the connection's person is shown alone.
		if found && mcpDirectoryUserMatches(user, query) {
			projected, err := notionUserObjectFromFields(
				user.ID, user.Name, user.Avatar, user.Email, user.EmailVerified, requestOriginFromContext(ctx),
			)
			if err != nil {
				return nil, notionMCPGetUsersOutput{}, failedBecause(errMCPToolFailed, err)
			}
			results = append(results, projected)
		}
		return nil, notionMCPGetUsersOutput{
			Object: "list", Results: results, HasMore: false,
			Type: "user", User: map[string]any{},
		}, nil
	}

	queryHash := mcpDirectoryQueryHash(query)
	cursor, err := decodeMCPUserDirectoryCursor(
		app, input.StartCursor, authority, workspace.WorkspaceID, queryHash, limit,
	)
	if err != nil {
		return nil, notionMCPGetUsersOutput{}, mcpInvalid("start_cursor is the next_cursor this tool gave for the same query")
	}
	// Each with their email as the connection's person is shown it, and found
	// by it only then: a restricted member's agent their own alone (readerEmails).
	var failed error
	emailed := readerEmails(app, true, authority.PrincipalID, workspace.WorkspaceID, &failed)
	rows, err := loadMCPUserDirectoryMatches(
		ctx, app, authority.PrincipalID, workspace.WorkspaceID,
		cursor.AfterUserID, limit+1, query, emailed,
	)
	if err = cmp.Or(err, failed); err != nil || len(rows) == 0 {
		return nil, notionMCPGetUsersOutput{}, failedBecause(errMCPToolFailed, err)
	}
	permissionCursor := rows[0].PermissionCursor
	if cursor.Version != 0 && cursor.PermissionCursor != permissionCursor {
		return nil, notionMCPGetUsersOutput{}, mcpInvalid("the workspace's people changed since start_cursor: ask again without it")
	}
	results := make([]map[string]any, 0, limit)
	internalIDs := make([]string, 0, limit+1)
	for _, row := range rows {
		if !row.ID.Valid || !row.Email.Valid || !row.EmailVerified.Valid {
			continue
		}
		internalIDs = append(internalIDs, row.ID.String)
		if len(results) == limit {
			continue
		}
		email, verified := row.Email.String, row.EmailVerified.Bool
		if !emailed(row.ID.String) {
			email, verified = "", false
		}
		if failed != nil {
			return nil, notionMCPGetUsersOutput{}, failedBecause(errMCPToolFailed, failed)
		}
		user, err := notionUserObjectFromFields(
			row.ID.String, row.Name.String, row.Avatar.String, email, verified,
			requestOriginFromContext(ctx),
		)
		if err != nil {
			return nil, notionMCPGetUsersOutput{}, failedBecause(errMCPToolFailed, err)
		}
		results = append(results, user)
	}
	hasMore := len(internalIDs) > limit
	var nextCursor *string
	if hasMore {
		encoded, err := encodeMCPUserDirectoryCursor(app, mcpUserDirectoryCursor{
			Version: mcpUserDirectoryCursorVersion, ConnectionID: authority.ConnectionID,
			PrincipalID: authority.PrincipalID, WorkspaceID: workspace.WorkspaceID,
			PermissionCursor: permissionCursor, QueryHash: queryHash,
			AfterUserID: internalIDs[limit-1], Limit: limit,
		})
		if err != nil {
			return nil, notionMCPGetUsersOutput{}, failedBecause(errMCPToolFailed, err)
		}
		nextCursor = &encoded
	}
	guests, err := mcpDirectoryGuestsNoted(app, workspace.WorkspaceID)
	if err != nil {
		return nil, notionMCPGetUsersOutput{}, failedBecause(errMCPToolFailed, err)
	}
	return nil, notionMCPGetUsersOutput{
		Object: "list", Results: results, NextCursor: nextCursor, HasMore: hasMore,
		Type: "user", User: map[string]any{}, Guests: guests,
	}, nil
}

// mcpDirectoryUserMatches reports whether a person answers a query: their
// name, email or ID holds it, either side read as search reads it
// (foldSearchText) — "nguyen" finds "Nguyễn", as the "@" menu finds people
// (organizationPersonHolds).
func mcpDirectoryUserMatches(user storedNotionDirectoryUser, query string) bool {
	typed := peopleSearchTyped(query)
	return typed == "" || strings.Contains(foldSearchText(
		user.Name+"\n"+user.Email+"\n"+user.ID,
	), typed)
}

// loadMCPUserDirectoryMatches reads want of the workspace's people past
// afterUserID who answer query (mcpDirectoryUserMatches), by their email only
// where emailed says the reader is shown it (findsByAddress), a window at a
// time of those who may (loadNotionUserDirectoryRows), with the workspace's
// permission cursor: the cursor's row alone when none do.
func loadMCPUserDirectoryMatches(
	ctx context.Context, app core.App, principalID, workspaceID, afterUserID string, want int, query string,
	emailed func(userID string) bool,
) ([]storedNotionDirectoryPageRow, error) {
	if peopleSearchTyped(query) == "" {
		return loadNotionUserDirectoryRows(ctx, app, principalID, workspaceID, afterUserID, want, "")
	}
	kept := []storedNotionDirectoryPageRow{}
	var frontier *storedNotionDirectoryPageRow
	for size := want; ; size = min(size*2, max(want, windowFillLargest)) {
		rows, err := loadNotionUserDirectoryRows(ctx, app, principalID, workspaceID, afterUserID, size, query)
		if err != nil || len(rows) == 0 {
			return rows, err
		}
		if frontier == nil {
			frontier = &storedNotionDirectoryPageRow{PermissionCursor: rows[0].PermissionCursor}
		}
		read := 0
		for _, row := range rows {
			if !row.ID.Valid {
				continue
			}
			read, afterUserID = read+1, row.ID.String
			person := storedNotionDirectoryUser{ID: row.ID.String, Name: row.Name.String}
			if emailed(person.ID) {
				person.Email = row.Email.String
			}
			if len(kept) < want && mcpDirectoryUserMatches(person, query) {
				kept = append(kept, row)
			}
		}
		if len(kept) == want || read < size {
			break
		}
	}
	if len(kept) == 0 {
		return []storedNotionDirectoryPageRow{*frontier}, nil
	}
	return kept, nil
}

func mcpDirectoryQueryHash(query string) string {
	digest := sha256.Sum256([]byte(query))
	return hex.EncodeToString(digest[:])
}

func encodeMCPUserDirectoryCursor(app core.App, cursor mcpUserDirectoryCursor) (string, error) {
	payload, err := json.Marshal(cursor)
	if err != nil {
		return "", err
	}
	secret, err := notionOAuthSecret(app)
	if err != nil {
		return "", err
	}
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	signature := mcpUserDirectoryCursorSignature(secret, encoded)
	return mcpUserDirectoryCursorPrefix + "." + encoded + "." +
		base64.RawURLEncoding.EncodeToString(signature), nil
}

func decodeMCPUserDirectoryCursor(
	app core.App,
	raw string,
	authority mcpAuthority,
	workspaceID string,
	queryHash string,
	limit int,
) (mcpUserDirectoryCursor, error) {
	if raw == "" {
		return mcpUserDirectoryCursor{}, nil
	}
	if len(raw) > mcpUserDirectoryCursorMaxLength {
		return mcpUserDirectoryCursor{}, errMCPUserDirectoryCursorInvalid
	}
	parts := strings.Split(raw, ".")
	if len(parts) != 3 || parts[0] != mcpUserDirectoryCursorPrefix {
		return mcpUserDirectoryCursor{}, errMCPUserDirectoryCursorInvalid
	}
	secret, err := notionOAuthSecret(app)
	if err != nil {
		return mcpUserDirectoryCursor{}, err
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(signature, mcpUserDirectoryCursorSignature(secret, parts[1])) {
		return mcpUserDirectoryCursor{}, errMCPUserDirectoryCursorInvalid
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return mcpUserDirectoryCursor{}, errMCPUserDirectoryCursorInvalid
	}
	cursor := mcpUserDirectoryCursor{}
	if err := json.Unmarshal(payload, &cursor); err != nil {
		return mcpUserDirectoryCursor{}, errMCPUserDirectoryCursorInvalid
	}
	canonical, err := json.Marshal(cursor)
	if err != nil || !hmac.Equal(canonical, payload) ||
		cursor.Version != mcpUserDirectoryCursorVersion ||
		cursor.ConnectionID != authority.ConnectionID || cursor.PrincipalID != authority.PrincipalID ||
		cursor.WorkspaceID != workspaceID || cursor.PermissionCursor < 0 ||
		cursor.QueryHash != queryHash || cursor.Limit != limit ||
		!validNotionCompatibleInternalID(cursor.AfterUserID) {
		return mcpUserDirectoryCursor{}, errMCPUserDirectoryCursorInvalid
	}
	return cursor, nil
}

func mcpUserDirectoryCursorSignature(secret, payload string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte("leafen:mcp-user-directory-cursor:v1\x00" + payload))
	return mac.Sum(nil)
}
