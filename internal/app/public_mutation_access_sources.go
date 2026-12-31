package app

import (
	"context"
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	publicMutationOtherAccessTeamspace = "teamspace"
	publicMutationOtherAccessPage      = "page"
	publicMutationOtherAccessWorkspace = "workspace"
)

// publicMutationRoleFor names a page access role as a share's role.
func publicMutationRoleFor(role pageAccessRole) string {
	switch role {
	case pageAccessRoleFullAccess:
		return publicMutationRoleFullAccess
	case pageAccessRoleEdit:
		return publicMutationRoleEdit
	case pageAccessRoleContentEdit:
		return publicMutationRoleContentEdit
	case pageAccessRoleComment:
		return publicMutationRoleComment
	case pageAccessRoleView:
		return publicMutationRoleView
	default:
		return ""
	}
}

// populatePublicMutationAccessSources adds what the share list shows beside
// its own shares: the teamspace a page belongs to, with
// how many people it holds and the role it gives them, for each person
// shared with whether they would still open the page without that share,
// and for whoever manages the window what gives them the page besides a
// share of their own — their own line's menu names it.
func populatePublicMutationAccessSources(
	ctx context.Context,
	app core.App,
	authorization pageAuthorization,
	state *publicMutationState,
) error {
	if authorization.Workspace.Workspace != nil {
		state.WorkspaceName = authorization.Workspace.Workspace.GetString("name")
	}
	var teamspace *storedTeamspace
	if teamspaceID := authorization.Page.GetString("teamspace_id"); teamspaceID != "" {
		stored := storedTeamspace{}
		err := app.DB().NewQuery(`
			SELECT [[id]],[[workspace_id]],[[name]],[[icon]],[[description]],[[access]],
				[[member_page_role]],[[open_page_role]],[[outside_access]],[[disable_publishing]],[[disable_guests]],[[disable_export]],[[members_can_invite]],
				[[members_can_edit_sidebar]],[[archived_at]],[[archived_outside]],[[revision]],[[created_by]],
				[[updated_by]],[[created_at]],[[updated_at]]
			FROM {{leafen_teamspaces}}
			WHERE [[id]]={:id} AND [[workspace_id]]={:workspaceId} AND [[deleted_at]]=0
		`).WithContext(ctx).Bind(dbx.Params{"id": teamspaceID, "workspaceId": state.WorkspaceID}).One(&stored)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		// An archived one's groups keep their roles here, and show them, unless it is shut by that.
		if err == nil && !stored.shutByArchive() {
			// Named, with its icon, to who sees it in the workspace.
			if named, err := teamspaceNamedTo(app, authorization.Workspace.PrincipalID, state.WorkspaceID, stored.ID); err != nil {
				return err
			} else if !named {
				stored.Name, stored.Icon = closedNameAbove, ""
			}
			teamspace = &stored
			summaries, err := readTeamspaceSummaries(ctx, app, state.WorkspaceID, authorization.Workspace.PrincipalID, []string{stored.ID})
			if err != nil {
				return err
			}
			count, owners := 0, 0
			if len(summaries) > 0 {
				count, owners = summaries[0].MemberCount, summaries[0].OwnerCount
			}
			openRole := ""
			if role, err := pageTeamspaceOutsideRole(app, state.WorkspaceID, stored, authorization.Page.Id); err != nil {
				return err
			} else if role != teamspacePageRoleNone {
				openRole = role
			}
			ownerRole, memberRole, err := pageTeamspaceGroupRoles(app, state.WorkspaceID, stored, authorization.Page.Id)
			if err != nil {
				return err
			}
			unlinks, _, err := pageTeamspaceChangeUnlinks(app, state.WorkspaceID, authorization.Page)
			if err != nil {
				return err
			}
			state.Teamspace = &publicMutationTeamspace{
				ID: stored.ID, Name: stored.Name, Icon: stored.Icon, MemberCount: count, OwnerCount: owners,
				Role: memberRole, OwnerRole: ownerRole, OpenRole: openRole, ChangeUnlinks: unlinks,
				ViewerGroup: pageTeamspaceViewerGroup(app, authorization.Workspace.PrincipalID, state.WorkspaceID, stored.ID),
			}
		}
	}
	parentID, parentTitle, parentDatabase, err := publicMutationPageParent(ctx, app, authorization.Workspace.PrincipalID, state.WorkspaceID, authorization.Page.Id)
	if err != nil {
		return err
	}
	// A page whose sharing is cut from the page above's takes nothing from it:
	// a share there gives no other access here, so taking a person's own share
	// away asks nothing (a guest lowered on a sub-page, then removed — no
	// question; they can no longer open it).
	if unlinked, err := unlinkedPageIDs(app, []string{authorization.Page.Id}); err != nil {
		return err
	} else if unlinked[authorization.Page.Id] {
		parentID = ""
	}
	chain, err := loadPageAccessAncestorIDs(app, state.WorkspaceID, authorization.Page.Id)
	if err != nil {
		return err
	}
	place := publicMutationAccessPlace{
		Teamspace: teamspace, WorkspaceName: state.WorkspaceName,
		Parent: publicMutationParent{ID: parentID, Title: parentTitle, Database: parentDatabase},
	}
	if state.Teamspace != nil {
		place.OpenRole = state.Teamspace.OpenRole
	}
	for index, permission := range state.Permissions {
		// The account a share names, or its address opens to.
		if permission.PrincipalUserID == "" {
			continue
		}
		other, err := publicMutationOtherAccessFor(app, state.WorkspaceID, authorization.Page.Id, place, permission.PrincipalUserID)
		if err != nil {
			return err
		}
		state.Permissions[index].OtherAccess = other
	}
	if authorization.AccessRole >= pageAccessRoleFullAccess {
		viewer, err := publicMutationOtherAccessFor(app, state.WorkspaceID, authorization.Page.Id, place, authorization.Workspace.PrincipalID)
		if err != nil {
			return err
		}
		state.ViewerAccess = viewer
	}
	return populatePublicMutationWorkspaceAccess(ctx, app, authorization, chain, state)
}

// publicMutationParent is the page above a page, as publicMutationPageParent
// names it.
type publicMutationParent struct {
	ID, Title string
	Database  bool
}

// publicMutationAccessPlace is where a page stands, for what gives a person
// access to it besides a share of their own: its teamspace and the role that
// teamspace gives everyone in the workspace (OpenRole), the workspace's
// name, and the page above it.
type publicMutationAccessPlace struct {
	Teamspace     *storedTeamspace
	OpenRole      string
	WorkspaceName string
	Parent        publicMutationParent
}

// publicMutationOtherAccessFor is the widest access a person has to a page
// besides its own shares: their teamspace's, or a share on a page above it.
// That page says whether it is a database, which an untitled one is called
// by ("새 데이터베이스"). What an open teamspace gives everyone in the
// workspace is named as everyone's, also where the person's own group in it
// gives no more, the person menus naming "<workspace>의 모든 사용자" over
// the teamspace then (on a closed teamspace's pages "<teamspace> 팀스페이스").
func publicMutationOtherAccessFor(
	app core.App,
	workspaceID string,
	pageID string,
	place publicMutationAccessPlace,
	principalID string,
) (*publicMutationOtherAccess, error) {
	var other *publicMutationOtherAccess
	best := pageAccessRoleNone
	if teamspace := place.Teamspace; teamspace != nil {
		_, role, err := effectiveTeamspaceRoleOnPage(app, principalID, workspaceID, teamspace.ID, pageID)
		if err != nil && !isPermissionDenied(err) {
			return nil, err
		}
		if role > best {
			best = role
			other = &publicMutationOtherAccess{
				Source: publicMutationOtherAccessTeamspace, Label: teamspace.Name, Role: publicMutationRoleFor(role),
			}
			if place.OpenRole != "" && pageAccessRoleFromTeamspaceRole(place.OpenRole) >= role {
				other.Source, other.Label = publicMutationOtherAccessWorkspace, place.WorkspaceName
			}
		}
	}
	if parent := place.Parent; parent.ID != "" {
		role, err := effectiveUserPageAccessRole(app, workspaceID, parent.ID, principalID)
		if err != nil && !isPermissionDenied(err) {
			return nil, err
		}
		if role > best {
			other = &publicMutationOtherAccess{
				Source: publicMutationOtherAccessPage, Label: parent.Title, Role: publicMutationRoleFor(role),
				Database: parent.Database,
			}
		}
	}
	return other, nil
}

// publicMutationPageParent names the page above a page: its ID, its title,
// as readerID reads it — one closed to them by the closed mark alone
// (nameClosedAbove) — and whether it is a database, which an untitled one is
// called by.
func publicMutationPageParent(ctx context.Context, app core.App, readerID, workspaceID, pageID string) (string, string, bool, error) {
	row := struct {
		ParentID       string `db:"parent_id"`
		ParentTitle    string `db:"parent_title"`
		ParentDatabase bool   `db:"parent_database"`
	}{}
	err := app.DB().NewQuery(`
		SELECT [[parent]].[[id]] AS [[parent_id]],[[parent]].[[title]] AS [[parent_title]],
			[[parent]].[[kind]] = '` + pageKindDatabase + `' AS [[parent_database]]
		FROM {{leafen_pages}} [[page]]
		JOIN {{leafen_pages}} [[parent]] ON [[parent]].[[id]]=` + pageAncestryParentSQL("[[page]]") + `
			AND [[parent]].[[workspace]]={:workspaceId}
		WHERE [[page]].[[id]]={:pageId} AND [[page]].[[workspace]]={:workspaceId}
	`).WithContext(ctx).Bind(dbx.Params{"pageId": pageID, "workspaceId": workspaceID}).One(&row)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	title := map[string]string{row.ParentID: rowTitleAsRead(app, readerID, row.ParentID, row.ParentTitle)}
	if err := nameClosedAbove(app, readerID, title); err != nil {
		return "", "", false, err
	}
	return row.ParentID, title[row.ParentID], row.ParentDatabase, nil
}
