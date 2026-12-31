package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const workspaceMemberListCursorVersion = 1

var (
	errWorkspaceMemberListInvalid         = errors.New(errorCodeWorkspaceMemberListInvalid)
	errWorkspaceMemberListCursorInvalid   = errors.New(errorCodeWorkspaceMemberListCursorInvalid)
	errWorkspaceMemberListRevisionChanged = errors.New(errorCodeWorkspaceMemberListRevisionChanged)
)

type workspaceMemberListCursor struct {
	Version           int    `json:"v"`
	PrincipalID       string `json:"p"`
	WorkspaceID       string `json:"w"`
	AuthorityRevision int    `json:"r"`
	AfterUserID       string `json:"u"`
	Limit             int    `json:"l"`
}

type workspaceMemberListQuery struct {
	Limit             int
	AuthorityRevision *int
	// Order is the order and words of a windowed read (workspace_member_directory_order.go).
	Order workspaceMemberDirectoryOrder
	// App is an installed app's read, which is told no one's address.
	App bool
}

type storedWorkspaceMemberDirectoryRow struct {
	ID          string  `db:"id"`
	WorkspaceID string  `db:"workspace_id"`
	UserID      string  `db:"user_id"`
	DisplayName string  `db:"display_name"`
	Email       string  `db:"email"`
	Avatar      *string `db:"avatar"`
	Role        string  `db:"role"`
	CreatedAt   int64   `db:"created_at"`
	UpdatedAt   int64   `db:"updated_at"`
}

func readWorkspaceMemberDirectory(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	query, err := parseWorkspaceMemberListQuery(event.Request)
	if storageFailure(err) {
		return err
	}
	if err == nil && (workspaceID == "" || len(workspaceID) > maxWorkspacePermissionIdentifierLength) {
		err = refuse(errWorkspaceMemberListInvalid, "the path's workspace ID has from 1 to %d characters", maxWorkspacePermissionIdentifierLength)
	}
	if err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceMemberListInvalid, refusalMessage("Check the member query.", refusalReason(err)))
	}
	response, err := loadWorkspaceMemberDirectoryPage(
		event.App, user.Id, workspaceID, event.Request.URL.Query().Get("cursor"), query,
	)
	switch {
	case isPermissionDenied(err):
		return apiError(event, http.StatusNotFound, errorCodeWorkspaceNotFound, "Workspace not found.")
	case errors.Is(err, errWorkspaceMemberListCursorInvalid):
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceMemberListCursorInvalid, refusalMessage("Check the member query.", refusalReason(err)))
	case errors.Is(err, errWorkspaceMemberListRevisionChanged):
		return apiError(event, http.StatusConflict, errorCodeWorkspaceMemberListRevisionChanged, "The workspace members changed. Load them again from the start.")
	case err != nil:
		return apiErrorWithCause(
			event, http.StatusInternalServerError, errorCodeWorkspaceMemberListFailed,
			"Couldn't load the workspace members.", "workspace_member_directory", "read",
			errorCodeWorkspaceMemberListFailed, err,
		)
	default:
		event.Response.Header().Set("Cache-Control", "no-store")
		event.Response.Header().Set("Pragma", "no-cache")
		withWorkspaceInvitationLinks(event, response.Invitations) // invitation_links.go
		return event.JSON(http.StatusOK, response)
	}
}

// workspaceMemberListParameters are what the member list's query takes.
var workspaceMemberListParameters = []string{"cursor", "limit", "authorityRevision", "sort", "order", "locale", "q", "roles"}

// parseWorkspaceMemberListQuery reads the member list's query; a refusal says
// which value is wrong and what it takes.
func parseWorkspaceMemberListQuery(request *http.Request) (workspaceMemberListQuery, error) {
	query := request.URL.Query()
	for _, key := range slices.Sorted(maps.Keys(query)) {
		if !slices.Contains(workspaceMemberListParameters, key) {
			return workspaceMemberListQuery{}, refuse(errWorkspaceMemberListInvalid, "%q isn't a parameter of this list, which takes %s",
				key, strings.Join(workspaceMemberListParameters, ", "))
		}
		if times := len(query[key]); times != 1 {
			return workspaceMemberListQuery{}, refuse(errWorkspaceMemberListInvalid, "%s is given %d times: give it once", key, times)
		}
	}
	order, err := parseWorkspaceMemberDirectoryOrder(query)
	if err != nil {
		return workspaceMemberListQuery{}, err
	}
	limit, err := workspaceMemberListPageLimit(query.Get("limit"), order.ordered())
	if err != nil {
		return workspaceMemberListQuery{}, err
	}
	result := workspaceMemberListQuery{Limit: limit, Order: order, App: appCalls(request.Context())}
	if raw := strings.TrimSpace(query.Get("authorityRevision")); raw != "" {
		revision, err := strconv.Atoi(raw)
		if err != nil || revision < 0 {
			return workspaceMemberListQuery{}, refuse(errWorkspaceMemberListInvalid, "authorityRevision is the number this list's last answer gave, not %q", raw)
		}
		result.AuthorityRevision = &revision
	}
	// A window in order goes on from its place however the members changed;
	// a read by account, page after page, holds to the revision it began at.
	if query.Get("cursor") != "" && result.AuthorityRevision == nil && !order.ordered() {
		return workspaceMemberListQuery{}, refuse(errWorkspaceMemberListInvalid, "cursor without sort goes with authorityRevision, the one the answer that gave the cursor has")
	}
	return result, nil
}

// workspaceMemberListPageLimit is how many a page holds, up to
// workspaceMemberListMaximumPageSize: in order, a window's unless asked — a
// list scrolled down reads again in one request what it had read window
// after window — and by account, the usual page's.
func workspaceMemberListPageLimit(raw string, ordered bool) (int, error) {
	usual := workspaceMemberListDefaultPageSize
	if ordered {
		usual = workspaceMemberListWindowSize
	}
	if value := strings.TrimSpace(raw); value != "" {
		limit, err := strconv.Atoi(value)
		if err != nil || limit < 1 || limit > workspaceMemberListMaximumPageSize {
			return 0, refuse(errWorkspaceMemberListInvalid, "%s", queryCountProblem("limit", workspaceMemberListMaximumPageSize, raw))
		}
		return limit, nil
	}
	return usual, nil
}

func loadWorkspaceMemberDirectoryPage(
	app core.App,
	principalID string,
	workspaceID string,
	rawCursor string,
	query workspaceMemberListQuery,
) (workspaceMemberDirectoryResponse, error) {
	response := workspaceMemberDirectoryResponse{
		Members: []workspaceMemberDirectoryItem{}, Invitations: []workspaceMemberInvitation{},
	}
	err := runReadSnapshot(context.Background(), app, func(txApp core.App) error {
		var cursor workspaceMemberListCursor
		var place *organizationSettingsMemberPlace
		var err error
		if query.Order.ordered() {
			place, err = decodeWorkspaceMemberWindowCursor(rawCursor, principalID, workspaceID, query)
		} else {
			cursor, err = decodeWorkspaceMemberListCursor(rawCursor, principalID, workspaceID, query.Limit)
		}
		if err != nil {
			return err
		}
		authorization, err := authorizeWorkspace(txApp, principalID, workspaceID, permissionWorkspaceRead)
		if err != nil {
			return err
		}
		response.AuthorityRevision, err = currentWorkspacePermissionCursor(txApp, workspaceID)
		if err != nil {
			return err
		}
		response.MemberAddPolicy, response.MemberAddPolicyRevision, err = loadWorkspaceMemberDirectoryAddPolicy(txApp)
		if err != nil {
			return err
		}
		policy, err := workspaceSharingPolicy(txApp, workspaceID)
		if err != nil {
			return err
		}
		response.MemberRequests = authorization.Role == workspaceRoleMember && policy.MemberAdds == sharingSecurityMemberAddsApproval && response.MemberAddPolicy == administratorMemberAddPolicyEnabled
		if query.AuthorityRevision != nil && *query.AuthorityRevision != response.AuthorityRevision {
			return errWorkspaceMemberListRevisionChanged
		}
		if cursor.Version != 0 && cursor.AuthorityRevision != response.AuthorityRevision {
			return errWorkspaceMemberListRevisionChanged
		}
		response.CurrentMember, err = loadWorkspaceMemberDirectoryCurrentMember(
			txApp, workspaceID, principalID,
		)
		if err != nil {
			return err
		}
		response.CurrentMember.Restricted = authorization.Restricted
		// Whether the organization's identity provider keeps them here, so
		// leaving is the administrator's to do: said before they ask (2026-11-06).
		if response.CurrentMember.IdentityManaged, err = workspaceMemberProvisionedBySCIM(txApp, workspaceID, principalID); err != nil {
			return err
		}
		// The first of the waiting invitations come with the first page
		// (workspace_member_invitation_list.go).
		if rawCursor == "" && authorization.Role == workspaceRoleOwner {
			window, err := loadWorkspaceMemberInvitationWindow(txApp, workspaceID, "", workspaceMemberInvitationWindowSize)
			if err != nil {
				return err
			}
			response.Invitations, response.InvitationsNext, response.InvitationCount = window.Invitations, window.Next, &window.Count
		}
		var rows []storedWorkspaceMemberDirectoryRow
		hasMore := false
		if query.Order.ordered() {
			rows, err = workspaceMemberDirectoryWindow(txApp, workspaceID, principalID, authorization.Restricted, query, place, &response)
		} else {
			rows, err = loadWorkspaceMemberDirectoryRows(
				txApp, workspaceID, principalID, authorization.Restricted, cursor.AfterUserID, query.Limit,
			)
			if hasMore = len(rows) > query.Limit; hasMore {
				rows = rows[:query.Limit]
			}
		}
		if err != nil {
			return err
		}
		ids := make([]string, 0, len(rows))
		for _, row := range rows {
			ids = append(ids, row.UserID)
		}
		// An app's account is listed, marked as the app it is — the owner of
		// an app's own workspace, a member where an app is installed — and
		// counted with no one (workspaceMemberCountSQL): the screen names it
		// "〈app〉 (app)" and manages it with the workspace's connections.
		apps, err := integrationAccountUsers(txApp, ids)
		if err != nil {
			return err
		}
		stopped, err := accountsStopped(txApp, ids)
		if err != nil {
			return err
		}
		restricted, err := workspaceRestrictedMembers(txApp, workspaceID)
		if err != nil {
			return err
		}
		for _, row := range rows {
			item := workspaceMemberDirectoryWireItem(row)
			item.App, item.Restricted = apps[row.UserID], restricted[row.UserID]
			item.Suspended = stopped[row.UserID] && !item.App
			item.Email = peopleEmailShown(authorization.Restricted, principalID, row.UserID, item.Email)
			// An app's account has no address of its own to show.
			if item.App {
				item.Email = ""
			}
			item.DisplayName = firstNonEmptyString(item.DisplayName, visibleAccountEmail(item.Email))
			response.Members = append(response.Members, item)
		}
		if err := withWorkspaceMemberDirectoryMemberships(
			txApp, workspaceID, principalID, authorization.Role == workspaceRoleOwner, response.Members,
		); err != nil {
			return err
		}
		if hasMore {
			last := rows[len(rows)-1]
			next, err := encodeWorkspaceMemberListCursor(workspaceMemberListCursor{
				Version: workspaceMemberListCursorVersion, PrincipalID: principalID,
				WorkspaceID: workspaceID, AuthorityRevision: response.AuthorityRevision,
				AfterUserID: last.UserID, Limit: query.Limit,
			})
			if err != nil {
				return err
			}
			response.NextCursor = &next
		}
		return nil
	})
	return response, err
}

func loadWorkspaceMemberDirectoryAddPolicy(app core.App) (string, int, error) {
	state, err := loadWorkspaceMemberAddPolicyState(app)
	if err != nil {
		return "", 0, err
	}
	return state.Policy, state.Revision, nil
}

func loadWorkspaceMemberDirectoryCurrentMember(
	app core.App,
	workspaceID string,
	principalID string,
) (workspaceMemberDirectoryItem, error) {
	row := storedWorkspaceMemberDirectoryRow{}
	err := app.DB().NewQuery(`SELECT * FROM (
		SELECT [[user]].[[id]] AS [[id]], [[workspace]].[[id]] AS [[workspace_id]], [[user]].[[id]] AS [[user_id]],
		` + accountNameOrEmailSQL("user") + ` AS [[display_name]], [[user]].[[email]],
		NULLIF([[user]].[[profile_avatar]],'') AS [[avatar]], 'owner' AS [[role]],
		CAST(unixepoch([[user]].[[created]])*1000 AS INTEGER) AS [[created_at]], CAST(unixepoch([[user]].[[updated]])*1000 AS INTEGER) AS [[updated_at]]
		FROM {{leafen_workspaces}} [[workspace]] JOIN {{users}} [[user]] ON [[user]].[[id]]=[[workspace]].[[workspace_owner]] WHERE [[workspace]].[[id]]={:workspaceId}
		UNION ALL
		SELECT [[user]].[[id]], [[membership]].[[workspace_id]], [[membership]].[[user_id]],
		` + accountNameOrEmailSQL("user") + `, [[user]].[[email]],
		NULLIF([[user]].[[profile_avatar]],''), ` + workspaceMemberRoleSQL + `, [[membership]].[[created]], [[membership]].[[updated]]
		FROM {{leafen_workspace_memberships}} [[membership]] JOIN {{users}} [[user]] ON [[user]].[[id]]=[[membership]].[[user_id]]
		JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]]=[[membership]].[[workspace_id]]
		WHERE [[membership]].[[workspace_id]]={:workspaceId} AND [[membership]].[[user_id]] != [[workspace]].[[workspace_owner]]
	) WHERE [[user_id]]={:principalId}`).Bind(dbx.Params{"workspaceId": workspaceID, "principalId": principalID}).One(&row)
	return workspaceMemberDirectoryWireItem(row), err
}

// workspaceMemberRoleSQL is a membership's role as the directory says it:
// owner for a member who owns the workspace (workspace_owner_members.go).
var workspaceMemberRoleSQL = `CASE WHEN ` + workspaceOwnerMemberSQL("[[membership]].[[workspace_id]]", "[[membership]].[[user_id]]") +
	` THEN 'owner' ELSE [[membership]].[[role]] END`

// A restricted reader lists the people they share a place with
// (restricted_member_people.go).
func loadWorkspaceMemberDirectoryRows(
	app core.App,
	workspaceID string,
	readerID string,
	restricted bool,
	afterUserID string,
	limit int,
) ([]storedWorkspaceMemberDirectoryRow, error) {
	rows := []storedWorkspaceMemberDirectoryRow{}
	params := dbx.Params{"workspaceId": workspaceID, "readerId": readerID, "afterUserId": afterUserID, "limit": limit + 1}
	visible, err := restrictedPeopleFilter(app, params, restricted)
	if err != nil {
		return nil, err
	}
	err = app.DB().NewQuery(`
		SELECT [[user]].[[id]] AS [[id]],[[workspace]].[[id]] AS [[workspace_id]],
			[[user]].[[id]] AS [[user_id]],
			` + accountNameSQL("user") + ` AS [[display_name]],
			[[user]].[[email]],NULLIF([[user]].[[profile_avatar]],'') AS [[avatar]],
			'owner' AS [[role]],
			CAST(unixepoch([[user]].[[created]])*1000 AS INTEGER) AS [[created_at]],
			CAST(unixepoch([[user]].[[updated]])*1000 AS INTEGER) AS [[updated_at]]
		FROM {{leafen_workspaces}} [[workspace]]
		JOIN {{users}} [[user]] ON [[user]].[[id]]=[[workspace]].[[workspace_owner]]
		WHERE [[workspace]].[[id]]={:workspaceId} AND [[user]].[[id]]>{:afterUserId}
		UNION ALL
		SELECT [[user]].[[id]],[[membership]].[[workspace_id]],[[user]].[[id]],
			` + accountNameSQL("user") + `,
			[[user]].[[email]],NULLIF([[user]].[[profile_avatar]],''),
			` + workspaceMemberRoleSQL + `,[[membership]].[[created]],[[membership]].[[updated]]
		FROM {{leafen_workspace_memberships}} [[membership]]
			INDEXED BY [[sqlite_autoindex_leafen_workspace_memberships_1]]
		JOIN {{users}} [[user]] ON [[user]].[[id]]=[[membership]].[[user_id]]
		WHERE [[membership]].[[workspace_id]]={:workspaceId}
			AND [[membership]].[[user_id]]>{:afterUserId}` + visible + `
		ORDER BY [[user_id]]
		LIMIT {:limit}
	`).Bind(params).All(&rows)
	return rows, err
}

func workspaceMemberDirectoryWireItem(
	row storedWorkspaceMemberDirectoryRow,
) workspaceMemberDirectoryItem {
	return workspaceMemberDirectoryItem{
		ID: row.ID, WorkspaceID: row.WorkspaceID, UserID: row.UserID,
		DisplayName: row.DisplayName, Email: row.Email, Avatar: row.Avatar,
		Role: row.Role, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

func encodeWorkspaceMemberListCursor(cursor workspaceMemberListCursor) (string, error) {
	encoded, err := json.Marshal(cursor)
	if err != nil {
		return "", err
	}
	result := base64.RawURLEncoding.EncodeToString(encoded)
	if len(result) > workspaceMemberListCursorBytes {
		return "", errWorkspaceMemberListCursorInvalid
	}
	return result, nil
}

// refuseWorkspaceMemberListCursor refuses a cursor that isn't this person's
// list's.
func refuseWorkspaceMemberListCursor() error {
	return refuse(errWorkspaceMemberListCursorInvalid, queryCursorProblem)
}

func decodeWorkspaceMemberListCursor(
	raw string,
	principalID string,
	workspaceID string,
	limit int,
) (workspaceMemberListCursor, error) {
	if raw == "" {
		return workspaceMemberListCursor{}, nil
	}
	if len(raw) > workspaceMemberListCursorBytes {
		return workspaceMemberListCursor{}, refuseWorkspaceMemberListCursor()
	}
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return workspaceMemberListCursor{}, refuseWorkspaceMemberListCursor()
	}
	decoder := json.NewDecoder(bytes.NewReader(decoded))
	decoder.DisallowUnknownFields()
	cursor := workspaceMemberListCursor{}
	if err := decoder.Decode(&cursor); err != nil {
		return workspaceMemberListCursor{}, refuseWorkspaceMemberListCursor()
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return workspaceMemberListCursor{}, refuseWorkspaceMemberListCursor()
	}
	canonical, err := encodeWorkspaceMemberListCursor(cursor)
	if err != nil || canonical != raw || cursor.Version != workspaceMemberListCursorVersion ||
		cursor.PrincipalID != principalID || cursor.WorkspaceID != workspaceID ||
		cursor.AuthorityRevision < 0 || cursor.AfterUserID == "" {
		return workspaceMemberListCursor{}, refuseWorkspaceMemberListCursor()
	}
	if cursor.Limit != limit {
		return workspaceMemberListCursor{}, refuse(errWorkspaceMemberListCursorInvalid, "%s", queryCursorLimitProblem(cursor.Limit, limit))
	}
	return cursor, nil
}
