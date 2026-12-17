package app

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A person's whole list of teamspaces and groups, as the member table's menu
// for them lists it once the directory's first few (maxWorkspaceMemberDirectoryMemberships)
// are not all of them: its filter then finds every teamspace they are in, not
// only the first twenty. The same reader sees the same teamspaces as in the
// directory (withWorkspaceMemberMemberships), up to
// maxWorkspaceMemberMembershipsListed of each, with how many in all; a person
// the reader's directory doesn't list (a restricted reader's, someone who is
// not a member) is not found.

var errWorkspaceMemberMembershipsNotListed = errors.New(errorCodeWorkspaceMemberNotFound)

func readWorkspaceMemberMemberships(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	personID := strings.TrimSpace(event.Request.PathValue("userId"))
	problem := ""
	switch {
	case workspaceID == "" || personID == "" ||
		len(workspaceID) > maxWorkspacePermissionIdentifierLength || len(personID) > maxWorkspacePermissionIdentifierLength:
		problem = queryPathProblem
	case len(event.Request.URL.Query()) > 0:
		problem = "this read takes no parameters"
	}
	if problem != "" {
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceMemberListInvalid, refusalMessage("Check the member query.", problem))
	}
	var response workspaceMemberMembershipsResponse
	err := runReadSnapshot(context.Background(), event.App, func(txApp core.App) error {
		authorization, err := authorizeWorkspace(txApp, user.Id, workspaceID, permissionWorkspaceRead)
		if err != nil {
			return err
		}
		if listed, err := workspaceMemberDirectoryListsPerson(txApp, authorization, personID); err != nil {
			return err
		} else if !listed {
			return errWorkspaceMemberMembershipsNotListed
		}
		members := []workspaceMemberDirectoryItem{{UserID: personID}}
		if err := withWorkspaceMemberMemberships(
			txApp, workspaceID, user.Id, authorization.Role == workspaceRoleOwner, members, maxWorkspaceMemberMembershipsListed,
		); err != nil {
			return err
		}
		member := members[0]
		response = workspaceMemberMembershipsResponse{
			UserID: personID, TeamspaceCount: member.TeamspaceCount, Teamspaces: member.Teamspaces,
			GroupCount: member.GroupCount, Groups: member.Groups,
		}
		return nil
	})
	switch {
	case isPermissionDenied(err):
		return apiError(event, http.StatusNotFound, errorCodeWorkspaceNotFound, "Workspace not found.")
	case errors.Is(err, errWorkspaceMemberMembershipsNotListed):
		return apiError(event, http.StatusNotFound, errorCodeWorkspaceMemberNotFound, "This person isn't a member of the workspace.")
	case err != nil:
		return apiErrorWithCause(
			event, http.StatusInternalServerError, errorCodeWorkspaceMemberListFailed,
			"Couldn't load the workspace members.", "workspace_member_memberships", "read",
			errorCodeWorkspaceMemberListFailed, err,
		)
	default:
		event.Response.Header().Set("Cache-Control", "no-store")
		event.Response.Header().Set("Pragma", "no-cache")
		return event.JSON(http.StatusOK, response)
	}
}

// workspaceMemberDirectoryListsPerson is whether the reader's member directory
// lists the person (loadWorkspaceMemberDirectoryRows): the workspace's owner
// always, and a member — to a restricted reader only the people they share a
// place with, and themselves.
func workspaceMemberDirectoryListsPerson(app core.App, authorization workspaceAuthorization, personID string) (bool, error) {
	if personID == authorization.WorkspaceOwnerID {
		return true, nil
	}
	var members int
	if err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_workspace_memberships}}
		WHERE [[workspace_id]]={:workspaceId} AND [[user_id]]={:personId}
	`).Bind(dbx.Params{"workspaceId": authorization.WorkspaceID, "personId": personID}).Row(&members); err != nil || members == 0 {
		return false, err
	}
	if !authorization.Restricted || personID == authorization.PrincipalID {
		return true, nil
	}
	return restrictedReaderSees(app, authorization.PrincipalID, authorization.WorkspaceID, personID)
}
