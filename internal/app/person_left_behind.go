package app

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What someone leaves behind, in numbers, for the window that asks before
// they are taken out of a workspace or an organization, or their account is
// turned off
// (2026-12-31: it said neither that they had pages nobody else opened, which
// then lay unseen, nor how many pages went on opening for them as a guest,
// so whoever took them out thought it all closed). Which pages those are is
// not answered: a private page stays its person's while they are in, and is
// named to the workspace's owner once they are out
// (administrator_workspace_content_takeover.go).

// readWorkspaceMemberLeftBehind answers it of a member (GET
// .../members/{userId}/left-behind), to whoever may take them out: the
// workspace's owners.
func readWorkspaceMemberLeftBehind(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	personID := strings.TrimSpace(event.Request.PathValue("userId"))
	if workspaceID == "" || personID == "" ||
		len(workspaceID) > maxWorkspacePermissionIdentifierLength || len(personID) > maxWorkspacePermissionIdentifierLength {
		return apiError(event, http.StatusBadRequest, errorCodeWorkspaceMemberListInvalid, refusalMessage("Check the member query.", queryPathProblem))
	}
	failed := func(part string, err error) error {
		return apiErrorWithCause(event, http.StatusInternalServerError, errorCodeWorkspaceMemberListFailed,
			"Couldn't load what the member leaves behind.", "workspace_member_left_behind", part, errorCodeWorkspaceMemberListFailed, err)
	}
	authorization, err := authorizeWorkspace(event.App, user.Id, workspaceID, permissionWorkspaceOwner)
	if isPermissionDenied(err) {
		return workspaceOwnersOnly(event, user.Id, workspaceID, "Only the workspace's owners see what a member leaves behind.", workspaceNotFound(event))
	} else if err != nil {
		return failed("authorize", err)
	}
	if listed, err := workspaceMemberDirectoryListsPerson(event.App, authorization, personID); err != nil {
		return failed("member", err)
	} else if !listed {
		return apiError(event, http.StatusNotFound, errorCodeWorkspaceMemberNotFound, "This person isn't a member of the workspace.")
	}
	response := workspaceMemberLeftBehindResponse{UserID: personID}
	if response.PrivatePages, err = pagesOnlyTheyOpen(event.App, personID, leftBehindPlace{Workspace: workspaceID}); err != nil {
		return failed("private", err)
	}
	if response.GuestPages, err = pagesKeptAsGuest(event.App, personID, workspaceID); err != nil {
		return failed("guest", err)
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, response)
}

// readOrganizationMemberLeftBehind answers it of an organization's member,
// in all its workspaces (GET .../settings-members/{membershipId}/left-behind), to
// whoever may take them out of it. The pages shared with them close as they
// go (clearOrganizationPlaces), so they keep none as a guest.
func readOrganizationMemberLeftBehind(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	organizationID := strings.TrimSpace(event.Request.PathValue("organizationId"))
	membershipID := strings.TrimSpace(event.Request.PathValue("membershipId"))
	if utf8.RuneCountInString(organizationID) > organizationIdentifierMaxRunes || utf8.RuneCountInString(membershipID) > organizationIdentifierMaxRunes {
		return organizationSettingsError(event, organizationSettingsRefused("the address names the organization and a member by the ID its settings list"), "left-behind-validate")
	}
	response := organizationMemberLeftBehindResponse{}
	err := runReadSnapshot(event.Request.Context(), event.App, func(txApp core.App) error {
		authorization, err := authorizeOrganization(txApp, user.Id, organizationID, permissionOrganizationPeopleAdmin)
		if err != nil {
			return err
		}
		members, err := loadOrganizationSettingsMembersByIDs(txApp, authorization, []string{membershipID})
		if err != nil {
			return err
		}
		if len(members) == 0 {
			return organizationSettingsRefused("the address names no member of this organization; its settings list the members")
		}
		if !members[0].CanManageLifecycle {
			return organizationSettingsRefused("it is counted of someone you may take out of the organization; its settings say canManageLifecycle of them")
		}
		response.PrivatePages, err = pagesOnlyTheyOpen(txApp, members[0].UserID, leftBehindPlace{Organization: organizationID})
		return err
	})
	if err != nil {
		return organizationSettingsError(event, err, "left-behind")
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, response)
}

// readAdministratorAccountLeftBehind answers it of an account, wherever it
// is (GET /admin/accounts/{accountId}/left-behind): the pages nobody opens
// while it is off. Nothing is shared with it as a guest then.
func readAdministratorAccountLeftBehind(event *core.RequestEvent) error {
	if !authorizeAdministratorRequest(event) {
		return nil
	}
	accountID := strings.TrimSpace(event.Request.PathValue("accountId"))
	if _, err := event.App.FindRecordById("users", accountID); err != nil {
		return refusalUnlessStorage(err, func() error {
			return apiError(event, http.StatusNotFound, errorCodeAdministratorAccountNotFound, "Account not found.")
		})
	}
	pages, err := pagesOnlyTheyOpen(event.App, accountID, leftBehindPlace{})
	if err != nil {
		return administratorAccountMutationError(event, err, "left-behind")
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, administratorAccountLeftBehind{PrivatePages: pages})
}

// personsPrivatePage is a private page of someone's as pagesOnlyTheyOpen
// reads it: the page above it (pageAncestryParentSQL, a database's page being
// above its items), whether it was unlinked from that one's sharing, whether
// something set on it opens it to others, and whether it is in the trash or
// being deleted itself.
type personsPrivatePage struct {
	ID     string `db:"id"`
	Above  string `db:"above"`
	Apart  bool   `db:"apart"`
	Opened bool   `db:"opened"`
	Gone   bool   `db:"gone"`
}

// leftBehindPlace is where a person's pages are counted: one workspace, an
// organization's, or with neither named all they are in.
type leftBehindPlace struct{ Workspace, Organization string }

// pagesOnlyTheyOpen counts the private pages of a person that nobody else
// opens, in the workspaces of the place that they are in: each where
// such pages start, the ones under it going with it, as the workspace's owner
// finds them once the person is out. A page opens for someone else by what is
// set on it or on a page above it, up to one unlinked from the sharing above;
// one that lies under a page that isn't the person's opens as that does. The
// pages are read once and followed here: asked of each in SQL, what is above
// it was read again for every page of a person who has many.
func pagesOnlyTheyOpen(app core.App, personID string, in leftBehindPlace) (int, error) {
	rows := []personsPrivatePage{}
	if err := app.DB().NewQuery(`
		SELECT [[page]].[[id]], ` + pageAncestryParentSQL("[[page]]") + ` AS [[above]],
			EXISTS (SELECT 1 FROM {{leafen_page_share_unlinks}} [[unlink]] WHERE [[unlink]].[[page_id]] = [[page]].[[id]]) AS [[apart]],
			` + pageOpenedToOthersSQL("[[page]].[[id]]", "[[page]].[[workspace]]") + ` AS [[opened]],
			([[page]].[[deletion_job_id]] != '' OR ` + pageInTrashSQL("[[page]]") + `) AS [[gone]]
		FROM {{leafen_workspaces}} [[place]]
		CROSS JOIN {{leafen_pages}} [[page]] INDEXED BY [[idx_leafen_pages_bootstrap_private]]
		WHERE ({:workspaceId} = '' OR [[place]].[[id]] = {:workspaceId})
			AND ({:organizationId} = '' OR [[place]].[[organization]] = {:organizationId}) AND [[place]].[[deletion_job_id]] = ''
			AND ` + workspacePersonSQL("[[place]].[[id]]", "{:personId}") + `
			AND [[page]].[[workspace]] = [[place]].[[id]] AND [[page]].[[private_owner_id]] = {:personId}
			AND [[page]].[[teamspace_id]] = '' AND [[page]].[[notion_import_staging]] = FALSE`).
		Bind(dbx.Params{"personId": personID, "workspaceId": in.Workspace, "organizationId": in.Organization}).All(&rows); err != nil {
		return 0, err
	}
	return countPagesOnlyTheyOpen(rows, func(pageID string) (bool, error) { return pageInTrashPath(app, pageID) })
}

// countPagesOnlyTheyOpen follows a person's private pages up from each.
// inTrash asks it of a page above theirs that isn't theirs.
func countPagesOnlyTheyOpen(rows []personsPrivatePage, inTrash func(pageID string) (bool, error)) (int, error) {
	own := make(map[string]*personsPrivatePage, len(rows))
	for index := range rows {
		own[rows[index].ID] = &rows[index]
	}
	settled := make(map[string]bool, len(rows))
	// What a page has from above is settled from the top down, along the
	// pages between it and the first settled one.
	settle := func(page *personsPrivatePage) error {
		path := []*personsPrivatePage{}
		for page != nil && !settled[page.ID] {
			settled[page.ID] = true
			path = append(path, page)
			page = own[page.Above]
		}
		for index := len(path) - 1; index >= 0; index-- {
			page := path[index]
			switch above := own[page.Above]; {
			case above != nil:
				page.Opened, page.Gone = page.Opened || !page.Apart && above.Opened, page.Gone || above.Gone
			case page.Above != "" && !page.Apart:
				page.Opened = true
			case page.Above != "" && !page.Opened && !page.Gone:
				trashed, err := inTrash(page.Above)
				if err != nil {
					return err
				}
				page.Gone = trashed
			}
		}
		return nil
	}
	count := 0
	for index := range rows {
		page := &rows[index]
		if err := settle(page); err != nil {
			return 0, err
		}
		if above := own[page.Above]; !page.Opened && !page.Gone && (above == nil || above.Opened) {
			count++
		}
	}
	return count, nil
}

// pageOpenedToOthersSQL is whether a page is opened to someone but the person
// bound as personId by what is set on the page itself: a share naming a
// group, the workspace, another person who is in its organization, or an
// address that isn't theirs, or a web link or site on it.
func pageOpenedToOthersSQL(page, workspace string) string {
	return `(EXISTS (SELECT 1 FROM {{leafen_page_permissions}} [[others]] WHERE [[others]].[[page_id]] = ` + page + ` AND (
				[[others]].[[principal_type]] IN ('group', 'workspace')
				OR ([[others]].[[principal_type]] = 'user' AND [[others]].[[principal_id]] != {:personId}
					AND EXISTS (SELECT 1 FROM {{leafen_workspaces}} [[others_place]]
						JOIN {{leafen_organization_memberships}} [[others_standing]] ON [[others_standing]].[[organization]] = [[others_place]].[[organization]]
						WHERE [[others_place]].[[id]] = ` + workspace + ` AND [[others_standing]].[[user]] = [[others]].[[principal_id]]
							AND [[others_standing]].[[status]] = 'active'))
				OR ([[others]].[[principal_type]] = 'email' AND lower(trim([[others]].[[principal_id]])) NOT IN (
					SELECT [[address]].[[email]] FROM {{leafen_account_emails}} [[address]] WHERE [[address]].[[user_id]] = {:personId}))))
			OR EXISTS (SELECT 1 FROM {{leafen_public_share_links}} [[link]] WHERE [[link]].[[root_page_id]] = ` + page + ` AND [[link]].[[enabled]] = 1)
			OR EXISTS (SELECT 1 FROM {{leafen_public_sites}} [[site]] WHERE [[site]].[[root_page_id]] = ` + page + ` AND [[site]].[[published]] = 1))`
}

// pagesKeptAsGuest counts the workspace's pages that go on opening for a
// member once they are out of it, as the guests' list then counts them
// (guestSharesSQL): those shared with them by name or at an address of
// theirs. What a database's page rules gave them closes as they are taken
// out (page_rule_closings.go), so it isn't among them.
func pagesKeptAsGuest(app core.App, personID, workspaceID string) (int, error) {
	count := 0
	err := app.DB().NewQuery(`
		SELECT COUNT(DISTINCT [[permission]].[[page_id]])
		FROM {{leafen_page_permissions}} [[permission]]
		JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[permission]].[[page_id]]
		WHERE [[permission]].[[workspace_id]] = {:workspaceId} AND [[permission]].[[rule_id]] = ''
			AND (([[permission]].[[principal_type]] = 'user' AND [[permission]].[[principal_id]] = {:personId})
				OR ([[permission]].[[principal_type]] = 'email' AND lower(trim([[permission]].[[principal_id]])) IN (
					SELECT [[address]].[[email]] FROM {{leafen_account_emails}} [[address]]
					WHERE [[address]].[[user_id]] = {:personId} AND ` + provenAccountEmailInSQL("[[address]].", "{:workspaceId}") + `)))
			AND ` + guestSharePageStandsSQL("[[page]]")).
		Bind(dbx.Params{"personId": personID, "workspaceId": workspaceID}).Row(&count)
	return count, err
}
