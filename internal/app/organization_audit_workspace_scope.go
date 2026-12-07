package app

import (
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A workspace's owner reads the organization audit log's lines of that
// workspace, as Notion's workspace owners read their workspace's audit log:
// a workspace passed to someone stays in the organization it was made in,
// whose log only the organization's owner and its compliance admins read,
// so its new owner had no way to see who joined it or who passed it on. The
// lines are the same records the organization's log reads, narrowed to the
// one workspace by ?workspace=; the organization's own lines and other
// workspaces' stay with the organization's owner and compliance admins, who
// may narrow their log to a workspace the same way.
//
// A workspace owner's reading leaves out reads and edits of pages: the
// page's read log and the workspace's updates show them page by page to
// those the page lets read them — a member's private page to no workspace
// owner, a read log a compliance admin kept to compliance admins to no one
// else. The lines of a page's 30 days after a deletion for good, which name
// it as the updates' line of its deletion does, are left out with them
// (page_deletion_hold_audit.go).

// organizationAuditWorkspaceQuery names the workspace a reading is narrowed to.
const organizationAuditWorkspaceQuery = "workspace"

// organizationAuditScope is what one reading of the audit log reads.
type organizationAuditScope struct {
	OrganizationID string
	// WorkspaceID narrows the log to one workspace's lines.
	WorkspaceID string
	// WorkspaceOwner reads as that workspace's owner, without the
	// organization's audit role: its page reads and edits are left out.
	WorkspaceOwner bool
}

// authorizeOrganizationAuditRead decides what the person reads of the
// organization's audit log: all of it, or a workspace's lines, with the
// audit role; a workspace's lines, without it, when they own the workspace.
// Anyone else is refused as the audit role refuses them.
func authorizeOrganizationAuditRead(event *core.RequestEvent) (organizationAuditScope, bool) {
	user, ok := authenticatedUser(event)
	if !ok {
		_ = apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
		return organizationAuditScope{}, false
	}
	organizationID := strings.TrimSpace(event.Request.PathValue("organizationId"))
	workspaceID := strings.TrimSpace(event.Request.URL.Query().Get(organizationAuditWorkspaceQuery))
	authorization, err := authorizeOrganization(event.App, user.Id, organizationID, permissionOrganizationAuditLog)
	if err == nil {
		return organizationAuditScope{OrganizationID: authorization.OrganizationID, WorkspaceID: workspaceID}, true
	}
	if isPermissionDenied(err) && workspaceID != "" {
		owned, ownErr := organizationWorkspaceOwnedBy(event.App, user.Id, organizationID, workspaceID)
		if ownErr != nil {
			err = ownErr
		} else if owned {
			return organizationAuditScope{OrganizationID: organizationID, WorkspaceID: workspaceID, WorkspaceOwner: true}, true
		}
	}
	organizationAuditAuthorizationFailed(event, err)
	return organizationAuditScope{}, false
}

// organizationWorkspaceOwnedBy is whether the person owns the workspace and
// it is the organization's.
func organizationWorkspaceOwnedBy(app core.App, userID, organizationID, workspaceID string) (bool, error) {
	authorization, err := authorizeWorkspace(app, userID, workspaceID, permissionWorkspaceOwner)
	if isPermissionDenied(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return authorization.Workspace.GetString("organization") == organizationID, nil
}

// organizationAuditAuthorizationFailed answers a reading of the audit log
// the person may not make, or one whose permission couldn't be checked.
func organizationAuditAuthorizationFailed(event *core.RequestEvent, err error) {
	if isPermissionDenied(err) {
		_ = organizationRefused(event, err)
		return
	}
	_ = apiErrorWithCause(
		event, http.StatusInternalServerError, errorCodeOrganizationAuthorityInvalid,
		"Couldn't check organization permission.", "organization_audit", "authorization",
		errorCodeOrganizationAuthorityInvalid, err,
	)
}

// organizationAuditScopeConditions are a reading's conditions beyond its
// organization: the workspace it is narrowed to, and for a workspace's
// owner no page reads or edits.
func organizationAuditScopeConditions(filter organizationAuditFilter, params dbx.Params) []string {
	conditions := []string{}
	if filter.Workspace != "" {
		params["workspaceId"] = filter.Workspace
		conditions = append(conditions, "[[workspace_id]] = {:workspaceId}")
	}
	if filter.WorkspaceOwner {
		// The read log's own lines (content.read_log.*) go with the reads.
		// Written as the order migration 911 keeps these lines in
		// (organization_audit_workspace_order_schema.go), for the reading to
		// go through that workspace's lines alone.
		conditions = append(conditions,
			"[[action]] NOT GLOB '"+readLogAction+"*'",
			"[[action]] NOT GLOB '"+workspaceActivityPrefix+"*'",
			"[[action]] NOT IN ('"+strings.Join(pageDeletionHoldAuditActions, "', '")+"')")
	}
	return conditions
}
