package app

import (
	"context"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A share only widens what someone has, so one giving no more than they have
// another way — by a page above, their teamspace or everyone in the workspace
// — changes nothing for them, and one a page above covers is not even listed
// among the page's own (ownShareCoveredSQL). The change's answer says so, and
// where what they have comes from, in alreadyHas: the change alone read as
// having given or lowered something.

// publicMutationAlreadyHas is what gives the one a share was made or changed
// for as much as the share does, or more; nil where the share gives them what
// they have here. state is the sharing as the change left it.
func publicMutationAlreadyHas(
	ctx context.Context, app core.App, authorization pageAuthorization, input publicMutationInput,
	changed *storedPublicMutationPermission, state publicMutationState,
) (*publicMutationOtherAccess, error) {
	if input.Action != publicMutationActionGrantPermission && input.Action != publicMutationActionUpdatePermission {
		return nil, nil
	}
	target := sharePrincipalKey{input.PrincipalType, input.PrincipalID}
	if changed != nil {
		target = sharePrincipalKey{changed.PrincipalType, changed.PrincipalID}
	}
	if target.Type == publicMutationPrincipalWorkspace || target.Type == publicMutationPrincipalIntegration {
		return nil, nil
	}
	who, err := loadSharedWith(app, authorization.Workspace.WorkspaceID, target)
	if err != nil {
		return nil, err
	}
	return shareAlreadyHas(who, input.Role, state, func() (*publicMutationOtherAccess, error) {
		chain, err := loadPageAccessAncestorIDs(app, authorization.Workspace.WorkspaceID, authorization.Page.Id)
		if err != nil || len(chain) < 2 {
			return nil, err
		}
		return publicMutationSharedAbove(ctx, app, authorization, who, chain[1:])
	})
}

// databaseShareAlreadyHas is publicMutationAlreadyHas for a database's own
// share: its page and those above it are above it.
func databaseShareAlreadyHas(
	ctx context.Context, app core.App, authorization pageAuthorization, containerID string, input publicMutationInput, state publicMutationState,
) (*publicMutationOtherAccess, error) {
	switch input.Action {
	case publicMutationActionGrantPermission:
	case publicMutationActionUpdatePermission:
		held, err := loadDatabaseShareHeld(app, authorization, containerID, input.PermissionID)
		if errors.Is(err, errPublicMutationNotFound) {
			return nil, nil // Another took it away since.
		}
		if err != nil {
			return nil, err
		}
		input.PrincipalType, input.PrincipalID = held.PrincipalType, held.PrincipalID
	default:
		return nil, nil
	}
	who, err := loadSharedWith(app, authorization.Workspace.WorkspaceID, sharePrincipalKey{input.PrincipalType, input.PrincipalID})
	if err != nil {
		return nil, err
	}
	return shareAlreadyHas(who, input.Role, state, func() (*publicMutationOtherAccess, error) {
		// Someone the page is closed to is told nothing of who has it.
		if authorization.DatabaseOnly != "" {
			return nil, nil
		}
		chain, err := loadPageAccessAncestorIDs(app, authorization.Workspace.WorkspaceID, authorization.Page.Id)
		if err != nil {
			return nil, err
		}
		return publicMutationSharedAbove(ctx, app, authorization, who, chain)
	})
}

// sharedWith is whom a share is for, by every name shares have them: a share
// given to someone by another name changes the one they have
// (storedSharePrincipal), and one above may have them by either.
type sharedWith struct {
	named     sharePrincipalKey
	account   string          // "" for a group, and for an address that names no one here.
	addresses map[string]bool // As shares keep them.
}

func loadSharedWith(app core.App, workspaceID string, named sharePrincipalKey) (sharedWith, error) {
	who := sharedWith{named: named, addresses: map[string]bool{}}
	if named.Type == publicMutationPrincipalEmail {
		who.addresses[normalizePageShareEmail(named.ID)] = true
	}
	var err error
	if who.account, err = sharedPerson(app, workspaceID, named.Type, named.ID); err != nil || who.account == "" {
		return who, err
	}
	addresses, err := accountEmailsIn(app, who.account, workspaceID)
	for _, address := range addresses {
		who.addresses[normalizePageShareEmail(address)] = true
	}
	return who, err
}

func (who sharedWith) is(principalType, principalID string) bool {
	switch principalType {
	case publicMutationPrincipalEmail:
		return who.addresses[normalizePageShareEmail(principalID)]
	case publicMutationPrincipalUser:
		return principalID == who.account
	}
	return who.named == sharePrincipalKey{principalType, principalID}
}

// shareAlreadyHas is what gives who as much as a share at role does: by the
// line of their own the window has, or, with none, by above.
func shareAlreadyHas(
	who sharedWith, role string, state publicMutationState, above func() (*publicMutationOtherAccess, error),
) (*publicMutationOtherAccess, error) {
	enough := func(other *publicMutationOtherAccess) *publicMutationOtherAccess {
		if other == nil || shareRoleRank(other.Role) < shareRoleRank(role) {
			return nil
		}
		return other
	}
	for _, own := range state.Permissions {
		if !who.is(own.PrincipalType, own.PrincipalID) {
			continue
		}
		// Letting them make pages in a database is the share's own to give.
		if own.CreatePages {
			return nil, nil
		}
		return enough(own.OtherAccess), nil
	}
	other, err := above()
	return enough(other), err
}

// publicMutationSharedAbove is the widest share pages, those above a page
// from the nearest, or a database item's database have for one of its
// people, by any of their names, groups or addresses, and which of them has
// it, the nearest of two that give as much. A page closed to the
// reader is named by the closed mark alone (nameClosedAbove).
func publicMutationSharedAbove(
	ctx context.Context, app core.App, authorization pageAuthorization, who sharedWith, pages []string,
) (*publicMutationOtherAccess, error) {
	workspaceID, readerID := authorization.Workspace.WorkspaceID, authorization.Workspace.PrincipalID
	roles, err := pageInheritedShareRoles(app, authorization.Page, workspaceID, pages)
	if err != nil {
		return nil, err
	}
	best, names := pageAccessRoleNone, []sharePrincipalKey{}
	for name, role := range roles {
		if who.is(name.Type, name.ID) {
			best, names = max(best, role), append(names, name)
		}
	}
	if best == pageAccessRoleNone {
		return nil, nil
	}
	encoded, err := json.Marshal(pages)
	if err != nil {
		return nil, err
	}
	encodedNames, err := json.Marshal(names)
	if err != nil {
		return nil, err
	}
	givers := []struct {
		PageID   string `db:"page_id"`
		Database bool   `db:"database"`
	}{}
	// The database's own share of an item is on none of the pages: then the
	// page right above, the database's, is named.
	if err := app.DB().NewQuery(`
		SELECT [[permission]].[[page_id]],[[page]].[[kind]]='` + pageKindDatabase + `' AS [[database]]
		FROM json_each({:pages}) [[above]]
		JOIN {{leafen_page_permissions}} [[permission]] ON [[permission]].[[page_id]]=[[above]].[[value]]
		JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]]=[[permission]].[[page_id]]
		WHERE [[permission]].[[workspace_id]]={:workspaceId}
			AND EXISTS (SELECT 1 FROM json_each({:names}) [[name]] WHERE [[permission]].[[principal_type]]=json_extract([[name]].[[value]],'$.Type')
				AND [[permission]].[[principal_id]]=json_extract([[name]].[[value]],'$.ID'))
			AND ` + inheritedRoleRankSQL + `={:rank}
		ORDER BY [[above]].[[key]] LIMIT 1
	`).WithContext(ctx).Bind(dbx.Params{
		"pages": string(encoded), "names": string(encodedNames), "workspaceId": workspaceID, "rank": int(best),
	}).All(&givers); err != nil {
		return nil, err
	}
	other := &publicMutationOtherAccess{Source: publicMutationOtherAccessPage, Role: publicMutationRoleFor(best)}
	if len(givers) == 0 {
		_, other.Label, other.Database, err = publicMutationPageParent(ctx, app, readerID, workspaceID, authorization.Page.Id)
		return other, err
	}
	titles, err := loadPageTitles(ctx, app, readerID, workspaceID, []string{givers[0].PageID})
	if err != nil {
		return nil, err
	}
	other.Label, other.Database = titles[givers[0].PageID], givers[0].Database
	return other, nil
}
