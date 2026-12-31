package app

import (
	"cmp"
	"context"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

type storedPublicMutationAccessOwner struct {
	PrincipalID string `db:"principal_id"`
	Label       string `db:"label"`
	Email       string `db:"email"`
}

func populatePublicMutationPrincipalDirectory(
	ctx context.Context,
	app core.App,
	authorization pageAuthorization,
	read shareWindowRead,
	includePrincipals bool,
	state *publicMutationState,
) error {
	ancestorIDs, err := loadPageAccessAncestorIDs(app, state.WorkspaceID, state.PageID)
	if err != nil {
		return err
	}
	holderID, private, err := publicMutationFullAccessHolder(ctx, app, authorization, ancestorIDs)
	if err != nil {
		return err
	}
	// A private page's owner's row says the role the page's sharing gives
	// them, and goes where it gives none (page_private_owner_role.go). The
	// page is said to be of someone's private pages with no one named too, or
	// moving it among one's own asked nothing.
	ownerRole := ""
	if private && holderID != "" {
		role, _, err := privatePageOwnerRole(app, state.WorkspaceID, state.PageID, holderID)
		if err != nil {
			return err
		}
		if role == pageAccessRoleNone {
			holderID = ""
		} else if role < pageAccessRoleFullAccess {
			ownerRole = publicMutationRoleFor(role)
		}
	}
	owner, err := loadPublicMutationAccessOwner(ctx, app, holderID)
	if err != nil {
		return err
	}
	state.AccessOwner = publicMutationAccessOwner{
		PrincipalID: owner.PrincipalID, Label: owner.Label, Email: owner.Email,
		IsCurrent: owner.PrincipalID == authorization.Workspace.PrincipalID, PrivatePage: private, Role: ownerRole,
	}
	if !includePrincipals {
		return nil
	}
	authority, err := readWorkspacePrincipalDirectoryAuthority(ctx, app, state.WorkspaceID)
	if err != nil {
		return err
	}
	cursor, err := decodePublicMutationPrincipalCursor(
		read.Principal, authorization.Workspace.PrincipalID, state.WorkspaceID, state.PageID,
		state.Revision, authority,
	)
	if err != nil {
		return err
	}
	// A guest who manages a page is offered no one of the workspace's, and
	// reaches others by their address, or by name whom they find on the server
	// itself, which finds a guest of the server no one.
	seesPeople, guest, err := publicMutationReaderSeesPeople(app, authorization)
	if err != nil || guest && read.Server == nil {
		return err
	}
	var options []storedWorkspacePrincipalOption
	if read.Words != "" {
		if !guest {
			// The window shows whoever reads it others' addresses.
			options, err = searchWorkspacePrincipals(
				ctx, app, state.WorkspaceID, authorization.Workspace.PrincipalID, read.Words, publicMutationPrincipalWindow, true, true,
			)
		}
		// Those of the server's people found besides; a restricted member finds
		// the people of the places they are in alone.
		if err == nil && read.Server != nil && (seesPeople || guest) {
			options, err = withServerPeopleOffered(ctx, app, state.WorkspaceID, authorization.Workspace.PrincipalID, guest, options, *read.Server)
		}
	} else {
		options, err = loadWorkspacePrincipalDirectory(
			ctx, app, state.WorkspaceID, authorization.Workspace.PrincipalID, cursor.ID, publicMutationPrincipalWindow+1, true,
		)
	}
	if err != nil {
		if errors.Is(err, errWorkspacePrincipalDirectoryInvalid) {
			return errPublicMutationCursor
		}
		return err
	}
	hasMore := len(options) > publicMutationPrincipalWindow
	if hasMore {
		options = options[:publicMutationPrincipalWindow]
	}
	restricted, err := workspaceRestrictedMembers(app, state.WorkspaceID)
	if err != nil {
		return err
	}
	groupIDs := []string{}
	for _, option := range options {
		if option.PrincipalType == publicMutationPrincipalGroup {
			groupIDs = append(groupIDs, option.PrincipalID)
		}
	}
	groups, err := showWorkspaceGroups(ctx, app, state.WorkspaceID, groupIDs)
	if err != nil {
		return err
	}
	for _, option := range options {
		state.PrincipalOptions = append(state.PrincipalOptions, publicMutationPrincipalOption{
			PrincipalType: option.PrincipalType, PrincipalID: option.PrincipalID, Label: option.Label,
			Email: option.Email, Guest: option.Guest, WorkspaceOwner: option.WorkspaceOwner, Colleague: option.Colleague,
			Restricted: option.PrincipalType == publicMutationPrincipalUser && restricted[option.PrincipalID],
			Members:    groups[option.PrincipalID].Members, Company: groups[option.PrincipalID].Source == workspaceGroupSourceCompany,
		})
	}
	if !hasMore {
		return nil
	}
	last := options[len(options)-1]
	next, err := encodePublicMutationPrincipalCursor(publicMutationPrincipalCursor{
		Version:     publicMutationPrincipalCursorVersion,
		PrincipalID: authorization.Workspace.PrincipalID,
		WorkspaceID: state.WorkspaceID, PageID: state.PageID,
		MutationRevision: state.Revision, PermissionRevision: authority.PermissionRevision,
		PersonRevision: authority.PersonRevision, GroupRevision: authority.GroupRevision,
		ID: last.PrincipalType + ":" + last.PrincipalID,
	})
	if err != nil {
		return err
	}
	state.PrincipalOptionsNextCursor = &next
	return nil
}

// publicMutationFullAccessHolder is who holds a page's full access, shown
// first in its share and left out of the people it lists: a private page's
// owner while they hold it (privatePageOwnerHolds) and no one once they
// don't — the row said "full access" for someone taken out of the
// workspace, who was refused the page (2026-12-30) — else the workspace's
// owner. The workspace's owner can't open a member's private page, so they
// are offered there like anyone (2026-10-29: the row named the workspace's
// owner, who then couldn't be shared with).
// People's pages, private to the server's own author (people_database.go),
// are no person's: the workspace's owner holds them, a person page naming
// "<workspace>의 소유자 — 전체 허용" — named the server's author, the share
// of a person's page read no one and was
// refused, so their profile's share button said "shared with people".
// A teamspace's page names the workspace's owner only while the page's own
// decision gives them full access — they are in the teamspace — and no one
// otherwise: the row said "full access" for an owner outside a private
// teamspace, who was refused the page (2026-12-02, three people in the v9
// simulation could neither open it nor take the row away).
func publicMutationFullAccessHolder(
	ctx context.Context, app core.App, authorization pageAuthorization, ancestorIDs []string,
) (holderID string, private bool, err error) {
	owner, teamspace, err := publicMutationPagePlace(ctx, app, authorization, authorization.Workspace.WorkspaceID, ancestorIDs)
	if err != nil {
		return "", false, err
	}
	if teamspace == "" && owner != "" && owner != leafenSystemAuthorID {
		holds, err := privatePageOwnerHolds(app, owner, authorization.Workspace.Workspace)
		if err != nil || !holds {
			return "", true, err
		}
		return owner, true, nil
	}
	holder := authorization.Workspace.WorkspaceOwnerID
	if teamspace == "" || holder == "" {
		return cmp.Or(holder, authorization.Workspace.OwnerID), false, nil
	}
	if _, err := authorizePageAccessRole(app, holder, authorization.Page.Id, pageAccessRoleFullAccess); isPermissionDenied(err) {
		return "", false, nil
	} else if err != nil {
		return "", false, err
	}
	return holder, false, nil
}

func loadPublicMutationAccessOwner(
	ctx context.Context, app core.App, ownerID string,
) (storedPublicMutationAccessOwner, error) {
	owner := storedPublicMutationAccessOwner{}
	if ownerID == "" {
		return owner, nil
	}
	err := app.DB().NewQuery(`
		SELECT [[id]] AS [[principal_id]],
			` + accountNameOrEmailSQL("users") + ` AS [[label]],
			` + accountEmailSQL("users") + ` AS [[email]] FROM {{users}} WHERE [[id]]={:ownerId}
	`).WithContext(ctx).Bind(dbx.Params{"ownerId": ownerID}).One(&owner)
	return owner, err
}
