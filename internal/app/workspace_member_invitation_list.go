package app

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A workspace's waiting invitations, oldest first. The people read carries
// their first window with how many wait (workspace_member_directory.go), and
// the list goes on from there a window at a time, as the members' does: a
// company invited at once waits a thousand at most
// (maxWorkspaceMemberInvitations), and the people opened on all of them.

var errWorkspaceMemberInvitationCursorInvalid = errors.New("the place in the invitations list is invalid")

// workspaceMemberInvitationWindow is a window of them, where the ones after
// it start ("" at the end), and how many wait in all.
type workspaceMemberInvitationWindow struct {
	Invitations []workspaceMemberInvitation
	Next        string
	Count       int
}

type storedWorkspaceMemberInvitation struct {
	ID         string `db:"id"`
	Email      string `db:"email"`
	CreatedAt  int64  `db:"created_at"`
	SignupSeal string `db:"signup_seal"`
	MailStatus string `db:"mail_status"`
	MailError  string `db:"mail_error"`
	MailNextAt int64  `db:"mail_next_at"`
	Restricted bool   `db:"restricted"`
}

// An owner sees each invitation's sign-up token to copy its link where
// the server sends no mail (signup_invitations.go), opened from its seal
// (invitation_codes_at_rest.go).
const storedWorkspaceMemberInvitationSQL = `
	SELECT [[invitation]].[[id]], [[invitation]].[[email]], [[invitation]].[[created_at]],
		COALESCE([[signup]].[[token_cipher]], '') AS [[signup_seal]],
		[[invitation]].[[mail_status]], COALESCE([[invitation]].[[mail_error]], '') AS [[mail_error]],
		[[invitation]].[[mail_next_at]], [[invitation]].[[restricted]]
	FROM {{leafen_workspace_invitations}} [[invitation]]
	LEFT JOIN {{leafen_signup_invitations}} [[signup]]
		ON [[signup]].[[kind]] = 'workspace' AND [[signup]].[[source_id]] = [[invitation]].[[id]]
	WHERE [[invitation]].[[workspace_id]] = {:workspace} AND [[invitation]].[[status]] = 'pending'`

func (row storedWorkspaceMemberInvitation) wireItem(app core.App, workspaceID string) (workspaceMemberInvitation, error) {
	token, err := openInvitationCode(app, row.SignupSeal)
	return workspaceMemberInvitation{
		ID: row.ID, WorkspaceID: workspaceID, Email: row.Email, CreatedAt: row.CreatedAt, SignupToken: token,
		MailFailed:     invitationMailFailed(row.MailStatus, row.MailError),
		MailWaitsUntil: inviteMailWaitsUntil(row.MailStatus, row.MailError, row.MailNextAt), Restricted: row.Restricted,
	}, err
}

// loadWorkspaceMemberInvitationWindow reads a window of at most limit, from
// the place a window before it gave.
func loadWorkspaceMemberInvitationWindow(app core.App, workspaceID, cursor string, limit int) (workspaceMemberInvitationWindow, error) {
	window := workspaceMemberInvitationWindow{Invitations: []workspaceMemberInvitation{}}
	after, afterID, err := readWorkspaceMemberInvitationCursor(cursor)
	if err != nil {
		return window, err
	}
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_workspace_invitations}}
		WHERE [[workspace_id]] = {:workspace} AND [[status]] = 'pending'`).
		Bind(dbx.Params{"workspace": workspaceID}).Row(&window.Count); err != nil {
		return window, err
	}
	rows := []storedWorkspaceMemberInvitation{}
	if err := app.DB().NewQuery(storedWorkspaceMemberInvitationSQL + `
			AND ([[invitation]].[[created_at]], [[invitation]].[[id]]) > ({:after}, {:afterId})
		ORDER BY [[invitation]].[[created_at]], [[invitation]].[[id]] LIMIT {:limit}
	`).Bind(dbx.Params{"workspace": workspaceID, "after": after, "afterId": afterID, "limit": limit + 1}).All(&rows); err != nil {
		return window, err
	}
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[limit-1]
		window.Next = strconv.FormatInt(last.CreatedAt, 10) + "." + last.ID
	}
	for _, row := range rows {
		invitation, err := row.wireItem(app, workspaceID)
		if err != nil {
			return window, err
		}
		window.Invitations = append(window.Invitations, invitation)
	}
	return window, nil
}

func readWorkspaceMemberInvitationCursor(cursor string) (int64, string, error) {
	if cursor == "" {
		return 0, "", nil
	}
	created, id, found := strings.Cut(cursor, ".")
	at, err := strconv.ParseInt(created, 10, 64)
	if err != nil || !found || at < 1 || id == "" || len(id) > maxWorkspacePermissionIdentifierLength {
		return 0, "", errWorkspaceMemberInvitationCursorInvalid
	}
	return at, id, nil
}

// waitingWorkspaceMemberInvitation is the waiting invitation of an email to a
// workspace, and whether there is one.
func waitingWorkspaceMemberInvitation(app core.App, workspaceID, email string) (workspaceMemberInvitation, bool, error) {
	rows := []storedWorkspaceMemberInvitation{}
	if err := app.DB().NewQuery(storedWorkspaceMemberInvitationSQL + ` AND [[invitation]].[[email]] = {:email} LIMIT 1`).
		Bind(dbx.Params{"workspace": workspaceID, "email": email}).All(&rows); err != nil || len(rows) == 0 {
		return workspaceMemberInvitation{}, false, err
	}
	invitation, err := rows[0].wireItem(app, workspaceID)
	return invitation, err == nil, err
}

// listWorkspaceMemberInvitations answers an owner a window of them.
func listWorkspaceMemberInvitations(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	query := event.Request.URL.Query()
	limit := workspaceMemberInvitationWindowSize
	if raw := strings.TrimSpace(query.Get("limit")); raw != "" {
		given, err := strconv.Atoi(raw)
		if err != nil || given < 1 || given > maxWorkspaceMemberInvitations {
			return apiError(event, http.StatusBadRequest, errorCodeWorkspaceMemberListInvalid,
				"Check limit: it is how many invitations to list, 1 to "+strconv.Itoa(maxWorkspaceMemberInvitations)+".")
		}
		limit = given
	}
	if workspaceID == "" || len(workspaceID) > maxWorkspacePermissionIdentifierLength {
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceMemberListInvalid, refusalMessage("Check the workspace.", queryPathProblem))
	}
	window := workspaceMemberInvitationWindow{}
	err := runReadSnapshot(event.Request.Context(), event.App, func(txApp core.App) error {
		if _, err := authorizeWorkspace(txApp, user.Id, workspaceID, permissionWorkspaceOwner); err != nil {
			return err
		}
		var err error
		window, err = loadWorkspaceMemberInvitationWindow(txApp, workspaceID, strings.TrimSpace(query.Get("cursor")), limit)
		return err
	})
	switch {
	case isPermissionDenied(err):
		return workspaceOwnersOnly(event, user.Id, workspaceID, "Only the workspace's owners list its invitations.", workspaceNotFound(event))
	case errors.Is(err, errWorkspaceMemberInvitationCursorInvalid):
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceMemberListCursorInvalid,
			"Check cursor: give the nextCursor of the window before it.")
	case errors.Is(err, context.Canceled):
		return err
	case err != nil:
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeWorkspaceMemberListFailed,
			"Couldn't load the workspace's invitations.", "workspace_member_invitations", "read", errorCodeWorkspaceMemberListFailed, err)
	}
	withWorkspaceInvitationLinks(event, window.Invitations) // invitation_links.go
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, workspaceMemberInvitationListResponse{
		WorkspaceID: workspaceID, Invitations: window.Invitations, Count: window.Count, NextCursor: window.Next,
	})
}
