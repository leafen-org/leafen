package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A private page's owner has it by the page at the top of their private
// pages, and their role on a page under it changes as anyone's from a page
// above does: on a page under a member's private page the owner's own row,
// and the same row seen by another person with full access, offers every
// role and removal under a line that changing it sets aside what the page
// above gives; the change unlinks the page, the owner keeping the new role
// or none, and "설정 복원" gives them full access again. On the private
// page itself the row changes too, with no page above to leave.
//
// The page that holds a page's sharing (page_access_ancestors.go) sets the
// owner's role on its row of place roles (page_teamspace_roles.go): a
// private page's row names the owner it holds for, so it holds nothing for
// whoever has the page next (page_private_owner_role_schema.go). With no
// row the owner has full access. Unlinking copies the row as it copies the
// shares, so nobody's access changes by it; linking again drops it, and
// the owner has what the page above gives once more. In the share window
// the owner lowers or takes off their own role only while someone else
// keeps full access to the page — it is refused otherwise, asking for full
// access to be given to someone else first — or nobody could share the page
// again, nor, with no other share, open it. Their "나가기" on such a page
// heading their shared pages takes their own access off under the same
// rule (ownerKeepsSomeoneWithFullAccess, page_share_leave_owner.go).

const pageShareInheritancePrivateOwner = "private_owner"

// errPublicMutationLastFullAccess is a change of a private page's owner's
// own access that would leave nobody with full access to the page; a
// refused change of its sharing as any other, with its own code so a screen
// can say what to do first.
var errPublicMutationLastFullAccess = fmt.Errorf("%s: %w", errorCodePublicMutationLastFullAccess, errPublicMutationInvalid)

var errPrivateOwnerKeepsFullAccess = refuse(errPublicMutationLastFullAccess,
	"you are the only one with full access to the page: give someone else full access first, then lower your own")

// privatePageAccessRole is what a page outside every teamspace gives by
// itself: its owner the role the page holding its sharing sets them, full
// access where it sets none, and nobody else anything, workspace owners and
// admins included; others need a share.
func privatePageAccessRole(app core.App, page *core.Record, principalID string) (pageAccessRole, error) {
	owner := page.GetString(privatePageOwnerField)
	if owner == "" || owner != principalID {
		return pageAccessRoleNone, nil
	}
	if page.GetString("teamspace_id") != "" {
		return pageAccessRoleFullAccess, nil
	}
	role, _, err := privatePageOwnerRole(app, page.GetString("workspace"), page.Id, owner)
	return role, err
}

// privateOwnerAccessOffSQL says some page of a person's private pages in a
// workspace, both given by SQL expressions, takes their own access off: the
// page holding its sharing sets them none. Until one does, every page of
// theirs opens to them, as a list may take without asking the rule of each.
func privateOwnerAccessOffSQL(workspace, person string) string {
	return `EXISTS (SELECT 1 FROM {{leafen_page_teamspace_roles}} [[access_off]]
		WHERE [[access_off]].[[workspace_id]] = ` + workspace + ` AND [[access_off]].[[teamspace_id]] = ''
			AND [[access_off]].[[private_owner_id]] = ` + person + ` AND [[access_off]].[[owner_role]] = 'none')`
}

type privateOwnerRolesMemoKey struct{ workspaceID, ownerID string }

// privatePageOwnerRole is the owner's role on a page of their private pages
// and whether the page holding its sharing sets it. Whether any page of
// theirs sets one is asked once a read scope, so a person who never changed
// it reads nothing more.
func privatePageOwnerRole(app core.App, workspaceID, pageID, ownerID string) (pageAccessRole, bool, error) {
	any, err := remembered(app, privateOwnerRolesMemoKey{workspaceID, ownerID}, func() (bool, error) {
		var any bool
		err := app.DB().NewQuery(`
			SELECT EXISTS (SELECT 1 FROM {{leafen_page_teamspace_roles}}
				WHERE [[workspace_id]]={:workspaceId} AND [[teamspace_id]]='' AND [[private_owner_id]]={:ownerId})
		`).Bind(dbx.Params{"workspaceId": workspaceID, "ownerId": ownerID}).Row(&any)
		return any, err
	})
	if err != nil || !any {
		return pageAccessRoleFullAccess, false, err
	}
	ids, err := loadPageAccessAncestorIDs(app, workspaceID, pageID)
	if err != nil {
		return pageAccessRoleNone, false, err
	}
	var stored string
	err = app.DB().NewQuery(`
		SELECT [[owner_role]] FROM {{leafen_page_teamspace_roles}}
		WHERE [[page_id]]={:holderId} AND [[workspace_id]]={:workspaceId} AND [[teamspace_id]]='' AND [[private_owner_id]]={:ownerId}
	`).Bind(dbx.Params{"holderId": ids[len(ids)-1], "workspaceId": workspaceID, "ownerId": ownerID}).Row(&stored)
	if errors.Is(err, sql.ErrNoRows) {
		return pageAccessRoleFullAccess, false, nil
	}
	if err != nil {
		return pageAccessRoleNone, false, err
	}
	role := pageAccessRoleFromTeamspaceRole(stored)
	if holder := ids[len(ids)-1]; holder != pageID {
		role, err = roleGivenBelow(app, role, holder)
	}
	return role, true, err
}

// privatePageOwnerHolds is whether a private page's owner holds it by owning
// it, as opening it decides (decidePersonPageRole): while they are a member of
// its workspace, or ask to be one and keep private pages meanwhile. Taken out
// of the workspace, they open it only by a share, as anyone, though it stays
// named theirs for when they come back.
func privatePageOwnerHolds(app core.App, ownerID string, workspace *core.Record) (bool, error) {
	if workspace == nil {
		return false, nil
	}
	role, err := workspaceRoleOf(app, ownerID, workspace.Id)
	if err != nil || role != "" {
		return err == nil, err
	}
	return pendingGuestPrivatePages(app, ownerID, workspace)
}

// setPagePrivateOwnerRole changes the owner's role on a page of their
// private pages: on a page following the page above it, its sharing is
// unlinked first, keeping everyone's access as it was, and the role is set
// on the page; full access drops the page's setting, as the owner has it
// where nothing is set.
func setPagePrivateOwnerRole(
	app core.App, authorization pageAuthorization, input publicMutationShareInheritanceInput, now time.Time,
) error {
	page := authorization.Page
	workspaceID, owner := authorization.Workspace.WorkspaceID, page.GetString(privatePageOwnerField)
	if page.GetString("teamspace_id") != "" || owner == "" || owner == leafenSystemAuthorID {
		return publicMutationRefused("the page isn't in someone's private pages, so it has no owner's role to change")
	}
	// Named as the share window names them: a user, the owner.
	if owner != "" && (input.PrincipalID != owner || input.PrincipalType != "" && input.PrincipalType != publicMutationPrincipalUser) {
		return publicMutationRefused("principalId is the owner of the private pages this page is in, a user, whose role here changes")
	}
	if input.Role != "" && !validPublicMutationRole(input.Role) {
		return publicMutationRefused("role is left out (no access) or %s", publicMutationRoles)
	}
	current, _, err := privatePageOwnerRole(app, workspaceID, page.Id, owner)
	if err != nil {
		return err
	}
	next := pageAccessRoleFromTeamspaceRole(input.Role)
	// The role they have, on a page that follows the one above, unlinks it
	// alone, as anyone's from above does; elsewhere it changes nothing.
	if next == current {
		ids, err := loadPageAccessAncestorIDs(app, workspaceID, page.Id)
		if err != nil {
			return err
		}
		if len(ids) < 2 {
			return publicMutationRefused("role is the owner's role on the page already")
		}
		return cutPageShareInheritance(app, authorization, now)
	}
	if owner == authorization.Workspace.PrincipalID && next < pageAccessRoleFullAccess {
		if err := ownerKeepsSomeoneWithFullAccess(app, workspaceID, page.Id, owner, errPrivateOwnerKeepsFullAccess); err != nil {
			return err
		}
	}
	return writePagePrivateOwnerRole(app, authorization, next, now)
}

// ownerKeepsSomeoneWithFullAccess refuses, with the refusal given, a private
// page's owner lowering or taking off their own access while nobody else has
// full access to the page: the share window's change of their own row and
// their "나가기" alike.
func ownerKeepsSomeoneWithFullAccess(app core.App, workspaceID, pageID, owner string, refusal error) error {
	kept, err := pageFullAccessBesides(app, workspaceID, pageID, owner)
	if err != nil {
		return err
	}
	if !kept {
		return refusal
	}
	return nil
}

// writePagePrivateOwnerRole sets the owner's role on a page of their private
// pages, unlinking the page from the one above first where it follows it.
// Who else keeps the page is the caller's to have asked: the share window
// and the owner's own "나가기" both keep someone with full access
// (ownerKeepsSomeoneWithFullAccess).
func writePagePrivateOwnerRole(app core.App, authorization pageAuthorization, next pageAccessRole, now time.Time) error {
	page := authorization.Page
	workspaceID, owner := authorization.Workspace.WorkspaceID, page.GetString(privatePageOwnerField)
	ids, err := loadPageAccessAncestorIDs(app, workspaceID, page.Id)
	if err != nil {
		return err
	}
	if len(ids) > 1 {
		if err := cutPageShareInheritance(app, authorization, now); err != nil {
			return err
		}
	}
	if next == pageAccessRoleFullAccess {
		_, err = app.DB().NewQuery(`
			DELETE FROM {{leafen_page_teamspace_roles}}
			WHERE [[page_id]]={:pageId} AND [[workspace_id]]={:workspaceId} AND [[teamspace_id]]=''
		`).Bind(dbx.Params{"pageId": page.Id, "workspaceId": workspaceID}).Execute()
		return err
	}
	_, err = app.DB().NewQuery(`
		INSERT INTO {{leafen_page_teamspace_roles}}
			([[page_id]],[[workspace_id]],[[teamspace_id]],[[owner_role]],[[member_role]],[[open_role]],[[private_owner_id]],[[updated_by]],[[updated_at]])
		VALUES ({:pageId},{:workspaceId},'',{:role},'none','',{:ownerId},{:actorId},{:now})
		ON CONFLICT ([[page_id]]) DO UPDATE SET
			[[teamspace_id]]='',[[owner_role]]=excluded.[[owner_role]],[[member_role]]='none',[[open_role]]='',
			[[private_owner_id]]=excluded.[[private_owner_id]],[[updated_by]]=excluded.[[updated_by]],[[updated_at]]=excluded.[[updated_at]]
	`).Bind(dbx.Params{
		"pageId": page.Id, "workspaceId": workspaceID, "role": publicMutationRoleOrNone(next), "ownerId": owner,
		"actorId": authorization.Workspace.PrincipalID, "now": now.UnixMilli(),
	}).Execute()
	return err
}

// publicMutationRoleOrNone is a role's stored name, none for no access.
func publicMutationRoleOrNone(role pageAccessRole) string {
	if role <= pageAccessRoleNone {
		return teamspacePageRoleNone
	}
	return publicMutationRoleFor(role)
}

// pageFullAccessBesides is whether someone other than the owner — a person,
// a group or everyone in the workspace — has full access to the page by its
// shares or those above it whose sharing reaches it.
func pageFullAccessBesides(app core.App, workspaceID, pageID, ownerID string) (bool, error) {
	ids, err := loadPageAccessAncestorIDs(app, workspaceID, pageID)
	if err != nil {
		return false, err
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return false, err
	}
	var kept bool
	err = app.DB().NewQuery(`
		SELECT EXISTS (SELECT 1 FROM {{leafen_page_permissions}}
			WHERE [[workspace_id]]={:workspaceId} AND [[page_id]] IN (SELECT [[value]] FROM json_each({:pages}))
				AND [[role]]='full_access' AND [[principal_type]] IN ('user','group','workspace')
				AND NOT ([[principal_type]]='user' AND [[principal_id]]={:ownerId}))
	`).Bind(dbx.Params{"workspaceId": workspaceID, "pages": string(encoded), "ownerId": ownerID}).Row(&kept)
	return kept, err
}

// pagePrivateOwnerRelinkChange is how linking an unlinked private page again
// changes its owner's role: to what the page above gives them; nil where it
// stays, or where they hold neither by owning them.
func pagePrivateOwnerRelinkChange(
	ctx context.Context, app core.App, page *core.Record, parentID string,
) (*publicMutationRelinkChange, error) {
	owner, workspaceID := page.GetString(privatePageOwnerField), page.GetString("workspace")
	if page.GetString("teamspace_id") != "" || owner == "" || owner == leafenSystemAuthorID {
		return nil, nil
	}
	workspace, err := findRecordRemembered(app, workspacesCollection, workspaceID)
	if err != nil {
		return nil, err
	}
	if holds, err := privatePageOwnerHolds(app, owner, workspace); err != nil || !holds {
		return nil, err
	}
	here, _, err := privatePageOwnerRole(app, workspaceID, page.Id, owner)
	if err != nil {
		return nil, err
	}
	above, _, err := privatePageOwnerRole(app, workspaceID, parentID, owner)
	if err != nil || here == above {
		return nil, err
	}
	person, err := loadPublicMutationAccessOwner(ctx, app, owner)
	if err != nil {
		return nil, err
	}
	from := ""
	if here > pageAccessRoleNone {
		from = publicMutationRoleFor(here)
	}
	return &publicMutationRelinkChange{
		PrincipalType: publicMutationPrincipalUser, PrincipalID: owner, Label: person.Label,
		FromRole: from, ToRole: publicMutationRoleOrNone(above),
	}, nil
}

// privateOwnerNoAccessPageIDs are, of some pages, those of the person's own
// private pages they can't open, where some page of theirs takes their
// access off; their sidebar leaves them out (the private page above shows
// "하위 페이지 없음").
func privateOwnerNoAccessPageIDs(app core.App, principalID string, pageIDs []string) (map[string]bool, error) {
	hidden := map[string]bool{}
	if len(pageIDs) == 0 || principalID == "" {
		return hidden, nil
	}
	encoded, err := json.Marshal(pageIDs)
	if err != nil {
		return nil, err
	}
	candidates := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[page]].[[id]] FROM {{leafen_pages}} [[page]]
		WHERE [[page]].[[id]] IN (SELECT [[value]] FROM json_each({:ids}))
			AND [[page]].[[teamspace_id]] = '' AND [[page]].[[private_owner_id]] = {:principalId}
			AND ` + privateOwnerAccessOffSQL("[[page]].[[workspace]]", "{:principalId}") + `
	`).Bind(dbx.Params{"ids": string(encoded), "principalId": principalID}).Column(&candidates); err != nil {
		return nil, err
	}
	for _, pageID := range candidates {
		if _, err := authorizePageAccessRole(app, principalID, pageID, pageAccessRoleView); isPermissionDenied(err) {
			hidden[pageID] = true
		} else if err != nil {
			return nil, err
		}
	}
	return hidden, nil
}
