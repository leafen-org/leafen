package app

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database row's page is shared by two routes: its share window's, as any
// page's (POST /pages/{pageId}/public-mutations), and the row's own (POST
// /database-rows/{rowId}/page/permissions), which an agent finds first and
// the row's link menu and a sent item use. The second reads its own words —
// whom by id or email, a share by its permissionId — and refuses in them,
// and then makes the same change as the first (executePublicMutationTransaction):
// its checks, the lines its person and whoever made it read of it, the
// share of its own dropped once it gives what the pages above give, its
// audit line, webhook and revision. Before, it wrote the shares itself, and
// a role changed or taken away there was told no one and left a share that
// outlived its database's (2026-12-14).

// changeDatabaseRowPagePermission grants, changes or removes one share of a
// row page for someone with full access to it.
func changeDatabaseRowPagePermission(
	app core.App, principalID, rowID string, input databaseRowPagePermissionInput, now time.Time,
) error {
	return changeDatabaseRowPagePermissionNotifying(app, principalID, rowID, input, now, true)
}

// changeDatabaseRowPagePermissionNotifying is changeDatabaseRowPagePermission
// telling the person a new share is theirs, or not, for a change that tells
// them of the page itself (database_row_send.go).
func changeDatabaseRowPagePermissionNotifying(
	app core.App, principalID, rowID string, input databaseRowPagePermissionInput, now time.Time, invite bool,
) error {
	release, err := lockDatabaseRowPageShares(app, rowID)
	if err != nil {
		return err
	}
	defer release()
	return app.RunInTransaction(databaseRowPagePermissionChange(principalID, rowID, input, now, invite))
}

// lockDatabaseRowPageShares holds a row page's sharing lock, as the share
// window's change does (lockPublicMutation), until release; nothing for a
// row that isn't there, whose change is refused.
func lockDatabaseRowPageShares(app core.App, rowID string) (func(), error) {
	page, err := app.FindRecordById(pagesCollection, strings.TrimSpace(rowID))
	if errors.Is(err, sql.ErrNoRows) {
		return func() {}, nil
	}
	if err != nil {
		return nil, err
	}
	return acquireProductOperationLock(publicMutationLockNamespace, page.GetString("workspace")+"\x00"+page.Id), nil
}

type shareToldOtherwiseKey struct{}

// sharesToldOtherwise is whether a change of a page's shares goes with word
// of the page to whom it is shared with, so a new share sends no invitation.
func sharesToldOtherwise(ctx context.Context) bool {
	told, _ := ctx.Value(shareToldOtherwiseKey{}).(bool)
	return told
}

// databaseRowPagePermissionChange is the change of who a row's page is
// shared with, made in one transaction, its caller holding the page's
// sharing lock (lockDatabaseRowPageShares).
func databaseRowPagePermissionChange(
	principalID, rowID string, input databaseRowPagePermissionInput, now time.Time, invite bool,
) func(txApp core.App) error {
	ctx := context.Background()
	if !invite {
		ctx = sharesKeepLastEdit(context.WithValue(ctx, shareToldOtherwiseKey{}, true))
	}
	return func(txApp core.App) error {
		authority, err := authorizeDatabaseRowPage(txApp, principalID, rowID, permissionWorkspaceOwner)
		if err == nil {
			// Under a page in the trash it shares as it is, as a page in the trash does (refusePublicMutationInTrash).
			err = refuseItemUnderTrash(txApp, authority)
		}
		if err != nil {
			return err
		}
		change, err := databaseRowPageShareChange(txApp, authority, input)
		if err != nil {
			return err
		}
		stored, err := loadStoredPublicMutationState(txApp, authority.RowID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		change.RequestID, change.ExpectedRevision = "database-row-share:"+newDiagnosticReference(), stored.Revision
		_, _, err = executePublicMutationTransactionAt(ctx, txApp, principalID, authority.RowID, change, now)
		return databaseRowPageShareRefusal(err)
	}
}

// databaseRowPageShareChange reads a row route's change as a page's sharing
// change, or says in the route's words what it left out.
func databaseRowPageShareChange(
	app core.App, authority databaseRowPageAuthority, input databaseRowPagePermissionInput,
) (publicMutationInput, error) {
	change := publicMutationInput{Role: input.Role, PermissionID: strings.TrimSpace(input.PermissionID)}
	switch input.Action {
	case "grant":
		grantee, err := databaseRowPageGrantee(app, authority.WorkspaceID, input.PrincipalID)
		if err != nil {
			return change, err
		}
		if grantee == "" {
			return change, rowShareRefused("principalId is empty: it names whom the row's page is shared with, by id or email")
		}
		change.Action, change.PermissionID = publicMutationActionGrantPermission, ""
		change.PrincipalType, change.PrincipalID = publicMutationPrincipalUser, grantee
	case "update":
		if change.PermissionID == "" {
			return change, rowShareRefused("permissionId is empty: it names the share to change")
		}
		change.Action = publicMutationActionUpdatePermission
	case "remove":
		if change.PermissionID == "" {
			return change, rowShareRefused("permissionId is empty: it names the share to remove")
		}
		change.Action, change.Role = publicMutationActionRemovePermission, ""
		return change, nil
	default:
		return change, rowShareRefused("action is grant, update or remove, not %q", input.Action)
	}
	if !validPublicMutationRole(change.Role) || change.Role == publicMutationRoleContentEdit {
		return change, rowShareRefused("role is view, comment, edit or full_access, not %q", change.Role)
	}
	if change.Action != publicMutationActionGrantPermission {
		return change, nil
	}
	// The row's own route shares with the organization's people alone; anyone else comes in by another way, which the
	// refusal names (database_row_page_share_next.go).
	workspace, err := app.FindRecordById(workspacesCollection, authority.WorkspaceID)
	if err != nil {
		return change, err
	}
	_, err = authorizeOrganization(app, change.PrincipalID, workspace.GetString("organization"), permissionOrganizationActive)
	if isPermissionDenied(err) {
		return change, rowShareOutsideRefused(false, "principalId names no person of this workspace's organization")
	}
	return change, err
}

// databaseRowPageShareRefusal is a page's refusal of a sharing change in the
// row route's words, or the error as it is.
func databaseRowPageShareRefusal(err error) error {
	switch {
	case errors.Is(err, errPublicMutationNoSuchShare):
		return rowShareRefused("permissionId names no share of this row's page; GET its shares for their ids")
	case errors.Is(err, errPersonPageRestrictedInvite):
		return rowShareRefused("principalId names a restricted member of the workspace, with whom a person's page isn't shared")
	case errors.Is(err, errPublicMutationInvalid):
		return rowShareRefused("%s", refusalReason(err))
	}
	return err
}
