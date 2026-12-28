package app

import (
	"context"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// pageSharePrincipal is whom a page of a workspace is shared with to give an
// account access, as an approved access request gives it and a link put in
// another service does: the account, when they belong to the workspace's
// organization; else their address, where it names them in that workspace
// (pageShareEmailAccount — proven, or trusted there), which brings them in as
// a guest; else the account itself. A share by an address nobody proved
// opens to no one until someone proves it (account_email_workspace_trust.go),
// so one by it left the person who asked, or the one a link was shared with,
// a waiting invitation they never got (2026-12-16: a page shared from a link
// in a direct message, said to be shared, stayed closed to the other
// person); and an account with no address has none to share by. Here the
// account is named by its ID, as the server knows it — the person who asked,
// someone in a conversation with whoever shares —, not by an address typed in
// a share box, so the share is given to that account (withSharedAccount),
// which it brings in as a guest by the organization's sharing rules as it is
// given (admitAccountShareGuest).
func pageSharePrincipal(app core.App, workspaceID, userID string) (string, string, error) {
	workspace, err := app.FindRecordById(workspacesCollection, workspaceID)
	if err != nil {
		return "", "", err
	}
	if organizationID := workspace.GetString("organization"); organizationID != "" {
		_, err := authorizeOrganization(app, userID, organizationID, permissionOrganizationActive)
		if err == nil {
			return publicMutationPrincipalUser, userID, nil
		}
		if !isPermissionDenied(err) {
			return "", "", err
		}
	}
	person, err := app.FindRecordById("users", userID)
	if err != nil {
		return "", "", err
	}
	if email := normalizePageShareEmail(person.GetString("email")); email != "" {
		named, err := pageShareEmailAccount(app, workspaceID, email)
		if err != nil {
			return "", "", err
		}
		if named == userID {
			return publicMutationPrincipalEmail, email, nil
		}
	}
	return publicMutationPrincipalUser, userID, nil
}

type sharedAccountKey struct{}

// withSharedAccount marks a share as given to an account the server named by
// its ID (pageSharePrincipal), or the sharer finds among the server's people
// (withServerPersonFound): a share with it brings it in as a guest, as a
// share with someone the sharer works with does (admitAccountShareGuest). An
// address typed in a share box names no account this way.
func withSharedAccount(ctx context.Context, userID string) context.Context {
	return context.WithValue(ctx, sharedAccountKey{}, userID)
}

// sharedAccount says whether a share is given to that account so.
func sharedAccount(ctx context.Context, userID string) bool {
	named, _ := ctx.Value(sharedAccountKey{}).(string)
	return userID != "" && named == userID
}
