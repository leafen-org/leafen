package app

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Sharing follows the pages above a page: its share window lists, after the
// page's own shares, the people invited to
// each page above it — "〈page〉에 초대된 사용자", how many and the widest role
// among them — and marks guests. A page whose sharing is unlinked from its
// parent's (page_share_inheritance.go) says so instead, with what linking it
// again would change.

const (
	// Each page above shows this many of its people as it opens; the rest
	// come a window of publicMutationInheritedPeoplePage at a time.
	publicMutationInheritedPeopleWindow = 50
	publicMutationInheritedPeoplePage   = 100
)

// publicMutationPrincipalColumnsSQL names the principal of the share bound as
// [[permission]] as the share window shows it: its label, its email, the
// account it is (a person's, or the one an address names once they are in,
// whose face the window shows), whether
// it is a guest of the workspace (an account or address that is neither its
// owner nor a member) and whether it is one of its restricted members, whom
// the window marks "제한됨".
// publicMutationPrincipalJoinsSQL joins what it reads.
var publicMutationPrincipalColumnsSQL = `
	` + publicMutationPrincipalLabelSQL + ` AS [[principal_label]],
	` + publicMutationPrincipalEmailSQL + ` AS [[principal_email]],
	COALESCE([[user]].[[id]],[[invited]].[[id]],'') AS [[principal_user_id]],
	CASE WHEN [[permission]].[[principal_type]] IN ('user','email') THEN ` + publicMutationPrincipalGuestSQL + ` ELSE 0 END AS [[principal_guest]],
	CASE WHEN [[permission]].[[principal_type]] IN ('user','email') THEN ` +
	workspaceRestrictedMemberSQL("[[permission]].[[workspace_id]]", "COALESCE([[user]].[[id]],[[invited]].[[id]],'')") +
	` ELSE 0 END AS [[principal_restricted]]`

var (
	publicMutationPrincipalLabelSQL = `COALESCE(
		NULLIF(` + accountNameOrEmailSQL("user") + `,''),
		NULLIF(trim([[invited]].[[name]]),''),
		CASE WHEN [[permission]].[[principal_type]]='group' THEN
			NULLIF(trim(` + workspaceGroupNameSQL("[[permission]].[[workspace_id]]", "[[permission]].[[principal_id]]") + `),'') END,
		[[permission]].[[principal_id]]
	)`
	publicMutationPrincipalEmailSQL = `COALESCE(NULLIF(trim(` + accountEmailSQL("user") + `),''),
		CASE WHEN [[invited]].[[id]] IS NOT NULL THEN [[permission]].[[principal_id]] END,'')`
)

const publicMutationPrincipalGuestSQL = `NOT EXISTS (
		SELECT 1 FROM {{leafen_workspaces}} [[guest_workspace]]
		WHERE [[guest_workspace]].[[id]]=[[permission]].[[workspace_id]]
			AND [[guest_workspace]].[[workspace_owner]]=COALESCE([[user]].[[id]],[[invited]].[[id]],'')
		UNION ALL
		SELECT 1 FROM {{leafen_workspace_memberships}} [[guest_member]]
		WHERE [[guest_member]].[[workspace_id]]=[[permission]].[[workspace_id]]
			AND [[guest_member]].[[user_id]]=COALESCE([[user]].[[id]],[[invited]].[[id]],'')
	)`

// A share made to an address names the person once they are in the page's
// organization (a guest admitted by it, or a member) under that verified
// address; an address no one there has yet
// stays the address.
var publicMutationPrincipalJoinsSQL = `
	LEFT JOIN {{users}} [[user]] ON [[permission]].[[principal_type]]='user'
		AND [[user]].[[id]]=[[permission]].[[principal_id]]
	LEFT JOIN {{users}} [[invited]] ON [[permission]].[[principal_type]]='email' AND [[invited]].[[id]]=(
		SELECT [[identity]].[[user_id]] FROM {{leafen_account_emails}} [[identity]]
		JOIN {{leafen_organization_memberships}} [[membership]] ON [[membership]].[[user]]=[[identity]].[[user_id]]
			AND [[membership]].[[status]]='active'
		JOIN {{leafen_workspaces}} [[invited_workspace]] ON [[invited_workspace]].[[id]]=[[permission]].[[workspace_id]]
			AND [[invited_workspace]].[[organization]]!='' AND [[membership]].[[organization]]=[[invited_workspace]].[[organization]]
		WHERE [[identity]].[[email]]=lower(trim([[permission]].[[principal_id]]))
			AND ` + provenAccountEmailInSQL("[[identity]].", "[[permission]].[[workspace_id]]") + `
		LIMIT 1)`

// inheritedShareFilterSQL keeps, of the shares bound as [[permission]] on a
// page above — the pages above bound as {:pages} — those the page's share
// window lists under that page: not the workspace's, not one kept for a
// connection, which opens nothing (page_share_connections.go), not the
// owner's, and not
// one naming whom the page shares of its own — the person an address above
// is, too (sameShareholderSQL) — unless that share gives no more than a page
// above does (ownShareCoveredSQL).
var inheritedShareFilterSQL = `[[permission]].[[principal_type]] NOT IN ('workspace','integration')
	AND NOT ([[permission]].[[principal_type]]='user' AND [[permission]].[[principal_id]]={:ownerId})
	AND NOT ` + pageShareNamingSQL("[[own]]", "[[own]].[[page_id]]={:pageId} AND NOT "+ownShareCoveredSQL("[[own]]"), "[[permission]]")

// inheritedRoleSQL is what a share above gives the page, and
// inheritedRoleRankSQL its rank as pageShareRoleRank's.
var (
	inheritedRoleSQL     = roleGivenBelowSQL("[[permission]].[[role]]", "[[permission]].[[page_id]]")
	inheritedRoleRankSQL = pageShareRoleRankSQL(inheritedRoleSQL)
)

type storedInheritedShare struct {
	PageID         string `db:"page_id"`
	PrincipalType  string `db:"principal_type"`
	PrincipalID    string `db:"principal_id"`
	PrincipalLabel string `db:"principal_label"`
	PrincipalEmail string `db:"principal_email"`
	PrincipalUser  string `db:"principal_user_id"`
	Guest          bool   `db:"principal_guest"`
	Restricted     bool   `db:"principal_restricted"`
	Role           string `db:"role"`
	Total          int    `db:"total"`
	TopRole        int    `db:"top_role"`
	LowRole        int    `db:"low_role"`
}

type sharePrincipalKey struct{ Type, ID string }

// loadInheritedShares reads the shares made on pages above a page, at most a
// window of people per page with each page's count, widest and narrowest
// role. Shares
// the page has of its own, and the workspace's owner, are left to its own
// rows.
func loadInheritedShares(
	ctx context.Context, app core.App, workspaceID, pageID, ownerID string, ancestorIDs []string, window int,
) ([]storedInheritedShare, error) {
	rows := []storedInheritedShare{}
	if len(ancestorIDs) == 0 {
		return rows, nil
	}
	encoded, err := json.Marshal(ancestorIDs)
	if err != nil {
		return nil, err
	}
	params := databaseAbove{}.bind(dbx.Params{"workspaceId": workspaceID, "pageId": pageID, "ownerId": ownerID, "window": window, "pages": string(encoded)})
	err = app.DB().NewQuery(`
		SELECT [[page_id]],[[principal_type]],[[principal_id]],[[principal_label]],[[principal_email]],[[principal_user_id]],
			[[principal_guest]],[[principal_restricted]],[[role]],[[total]],[[top_role]],[[low_role]]
		FROM (
			SELECT [[permission]].[[page_id]],[[permission]].[[principal_type]],[[permission]].[[principal_id]],
				` + publicMutationPrincipalColumnsSQL + `,
				` + inheritedRoleSQL + ` AS [[role]],
				ROW_NUMBER() OVER (PARTITION BY [[permission]].[[page_id]]
					ORDER BY [[permission]].[[created_at]],[[permission]].[[id]]) AS [[position]],
				COUNT(*) OVER (PARTITION BY [[permission]].[[page_id]]) AS [[total]],
				MAX(` + inheritedRoleRankSQL + `) OVER (PARTITION BY [[permission]].[[page_id]]) AS [[top_role]],
				MIN(` + inheritedRoleRankSQL + `) OVER (PARTITION BY [[permission]].[[page_id]]) AS [[low_role]]
			FROM {{leafen_page_permissions}} [[permission]]
			` + publicMutationPrincipalJoinsSQL + `
			WHERE [[permission]].[[workspace_id]]={:workspaceId}
				AND [[permission]].[[page_id]] IN (SELECT [[value]] FROM json_each({:pages}))
				AND ` + inheritedShareFilterSQL + `
		)
		WHERE [[position]] <= {:window}
		ORDER BY [[page_id]],[[position]]
	`).WithContext(ctx).Bind(params).All(&rows)
	return rows, err
}

// populatePublicMutationInheritedAccess lists the people a page inherits:
// from the pages above, then its teamspace's members with roles of their own
// (public_mutation_teamspace_invited.go).
func populatePublicMutationInheritedAccess(
	ctx context.Context, app core.App, authorization pageAuthorization, state *publicMutationState,
) error {
	if err := populatePublicMutationPageInheritedAccess(ctx, app, authorization, state); err != nil {
		return err
	}
	return populatePublicMutationTeamspaceInvited(ctx, app, authorization, state)
}

func populatePublicMutationPageInheritedAccess(
	ctx context.Context, app core.App, authorization pageAuthorization, state *publicMutationState,
) error {
	if isDatabaseRowPageRecord(authorization.Page) {
		return populatePublicMutationRowInheritedAccess(ctx, app, authorization, state)
	}
	unlinked, err := pageShareUnlinked(app, state.PageID)
	if err != nil {
		return err
	}
	if unlinked {
		return populatePublicMutationShareUnlink(ctx, app, authorization, state)
	}
	if atTop, err := populatePublicMutationTeamspaceUnlink(app, authorization, state); err != nil || atTop {
		return err
	}
	ids, err := loadPageAccessAncestorIDs(app, authorization.Page.GetString("workspace"), authorization.Page.Id)
	if err != nil || len(ids) < 2 {
		return err
	}
	ancestors := ids[1:]
	if err := populatePublicMutationShareDiffers(ctx, app, authorization.Workspace.PrincipalID, state, ancestors, databaseAbove{}); err != nil {
		return err
	}
	rows, err := loadInheritedShares(
		ctx, app, state.WorkspaceID, state.PageID, state.AccessOwner.PrincipalID, ancestors, publicMutationInheritedPeopleWindow,
	)
	if err != nil || len(rows) == 0 {
		return err
	}
	titles, err := loadPageTitles(ctx, app, authorization.Workspace.PrincipalID, state.WorkspaceID, ancestors)
	if err != nil {
		return err
	}
	byPage := map[string]*publicMutationInheritedGroup{}
	for _, row := range rows {
		group := byPage[row.PageID]
		if group == nil {
			group = &publicMutationInheritedGroup{
				PageID: row.PageID, PageTitle: titles[row.PageID], Count: row.Total,
				Role: publicMutationRoleFor(pageAccessRole(row.TopRole)), Mixed: row.LowRole != row.TopRole,
				People: []publicMutationInheritedPerson{},
			}
			byPage[row.PageID] = group
		}
		group.People = append(group.People, publicMutationInheritedPerson{
			PrincipalType: row.PrincipalType, PrincipalID: row.PrincipalID, Label: row.PrincipalLabel,
			Email: row.PrincipalEmail, UserID: row.PrincipalUser, Role: row.Role, Guest: row.Guest, Restricted: row.Restricted,
		})
	}
	// The nearest page above comes first.
	for _, id := range ancestors {
		if group := byPage[id]; group != nil {
			state.InheritedGroups = append(state.InheritedGroups, *group)
		}
	}
	return nil
}

// populatePublicMutationShareUnlink says which page an unlinked page's
// sharing left, and what linking it again changes: everyone the pages above
// give more than the page's own share does gets that again, and its
// teamspace's owners and members the roles the parent gives them.
func populatePublicMutationShareUnlink(
	ctx context.Context, app core.App, authorization pageAuthorization, state *publicMutationState,
) error {
	parentID, parentTitle, parentDatabase, err := publicMutationPageParent(ctx, app, authorization.Workspace.PrincipalID, state.WorkspaceID, state.PageID)
	if err != nil || parentID == "" {
		return err
	}
	changes, err := pageShareRelinkChanges(ctx, app, authorization.Page, state.WorkspaceID, parentID, state.AccessOwner.PrincipalID)
	if err != nil {
		return err
	}
	// A private page's owner gets what the page above gives them again.
	if owner, err := pagePrivateOwnerRelinkChange(ctx, app, authorization.Page, parentID); err != nil {
		return err
	} else if owner != nil {
		changes = append([]publicMutationRelinkChange{*owner}, changes...)
	}
	teamspaceChanges, err := pageTeamspaceRelinkChanges(app, authorization, parentID)
	if err != nil {
		return err
	}
	state.ShareUnlink = &publicMutationShareUnlink{
		ParentID: parentID, ParentTitle: parentTitle, ParentDatabase: parentDatabase, Changes: changes, TeamspaceChanges: teamspaceChanges,
	}
	return nil
}

func pageShareRelinkChanges(
	ctx context.Context, app core.App, page *core.Record, workspaceID, parentID, ownerID string,
) ([]publicMutationRelinkChange, error) {
	chain, err := loadPageAccessAncestorIDs(app, workspaceID, parentID)
	if err != nil {
		return nil, err
	}
	// A database item's database's own shares give it what they give the
	// database again, as the pages above do.
	database, err := rowDatabaseOf(app, page)
	if err != nil {
		return nil, err
	}
	// Every share above, own ones included, with the page's own role beside it.
	rows := []struct {
		storedInheritedShare
		OwnRole string `db:"own_role"`
	}{}
	encoded, err := json.Marshal(chain)
	if err != nil {
		return nil, err
	}
	params := database.bind(dbx.Params{"workspaceId": workspaceID, "pageId": page.Id, "ownerId": ownerID, "pages": string(encoded)})
	if err := app.DB().NewQuery(`
		SELECT [[permission]].[[principal_type]],[[permission]].[[principal_id]],
			` + publicMutationPrincipalColumnsSQL + `,
			MAX(` + pageShareRoleRankSQL("[[permission]].[[role]]") + `) AS [[top_role]],
			COALESCE((SELECT [[own]].[[role]] FROM {{leafen_page_permissions}} [[own]]
				WHERE [[own]].[[page_id]]={:pageId} AND [[own]].[[principal_type]]=[[permission]].[[principal_type]]
					AND [[own]].[[principal_id]]=[[permission]].[[principal_id]]), '') AS [[own_role]]
		FROM ` + sharesAboveSQL() + ` [[permission]]
		` + publicMutationPrincipalJoinsSQL + `
		WHERE [[permission]].[[workspace_id]]={:workspaceId} AND [[permission]].[[principal_type]]!='integration'
			AND NOT ([[permission]].[[principal_type]]='user' AND [[permission]].[[principal_id]]={:ownerId})
		GROUP BY [[permission]].[[principal_type]],[[permission]].[[principal_id]]
		ORDER BY MIN([[permission]].[[created_at]])
	`).WithContext(ctx).Bind(params).All(&rows); err != nil {
		return nil, err
	}
	changes := []publicMutationRelinkChange{}
	for _, row := range rows {
		if pageAccessRole(row.TopRole) <= pageAccessRoleFromTeamspaceRole(row.OwnRole) {
			continue
		}
		label := row.PrincipalLabel
		if row.PrincipalType == publicMutationPrincipalWorkspace {
			label = ""
		}
		changes = append(changes, publicMutationRelinkChange{
			PrincipalType: row.PrincipalType, PrincipalID: row.PrincipalID, Label: label,
			FromRole: row.OwnRole, ToRole: publicMutationRoleFor(pageAccessRole(row.TopRole)),
		})
	}
	return changes, nil
}

// pageShareUnlinked is whether a page's shares no longer follow the page
// above it, once a read scope (access_memo.go; primeRelationRowsRemembered).
func pageShareUnlinked(app core.App, pageID string) (bool, error) {
	return remembered(app, pageShareUnlinkedMemoKey{pageID}, func() (bool, error) {
		var unlinked bool
		err := app.DB().NewQuery(`
			SELECT EXISTS (SELECT 1 FROM {{leafen_page_share_unlinks}} WHERE [[page_id]]={:pageId})
		`).Bind(dbx.Params{"pageId": pageID}).Row(&unlinked)
		return unlinked, err
	})
}

type pageShareUnlinkedMemoKey struct{ pageID string }

// loadPageTitles are some pages' titles as readerID reads them, one closed to
// them by the closed mark alone (nameClosedAbove).
func loadPageTitles(ctx context.Context, app core.App, readerID, workspaceID string, pageIDs []string) (map[string]string, error) {
	encoded, err := json.Marshal(pageIDs)
	if err != nil {
		return nil, err
	}
	rows := []struct {
		ID    string `db:"id"`
		Title string `db:"title"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]],[[title]] FROM {{leafen_pages}}
		WHERE [[workspace]]={:workspaceId} AND [[id]] IN (SELECT [[value]] FROM json_each({:pages}))
	`).WithContext(ctx).Bind(dbx.Params{"workspaceId": workspaceID, "pages": string(encoded)}).All(&rows); err != nil {
		return nil, err
	}
	titles := make(map[string]string, len(rows))
	for _, row := range rows {
		titles[row.ID] = row.Title
	}
	named := make(map[string]*string, len(rows))
	for index := range rows {
		named[rows[index].ID] = &rows[index].Title
	}
	pageTitlesAsRead(app, readerID, named, true)
	for id, title := range named {
		titles[id] = *title
	}
	return titles, nameClosedAbove(app, readerID, titles)
}

// readInheritedSharePeople lists the people one page above gives the page —
// or, from its teamspace, the teamspace's members with roles of their own —
// a window at a time from the cursor (the last one's share time and id),
// for its row opened in the share window
// (GET /pages/{pageId}/inherited-shares?from=<page above or teamspace>&cursor=).
func readInheritedSharePeople(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	pageID := strings.TrimSpace(event.Request.PathValue("pageId"))
	// The row a database's share window has for its page's people (database_share_window_people.go).
	if containerID := strings.TrimSpace(event.Request.URL.Query().Get("database")); containerID != "" {
		return readDatabasePageGroupPeople(event, user.Id, pageID, containerID)
	}
	authorization, err := authorizePublicMutationReader(event.App, user.Id, pageID)
	if err != nil {
		return publicMutationRouteError(event, err, "inherited-authorization")
	}
	if authorization.AccessRole < pageAccessRoleFullAccess {
		seesPeople, _, err := publicMutationReaderSeesPeople(event.App, authorization)
		if err == nil && !seesPeople {
			err = errPublicMutationNotFound
		}
		if err != nil {
			return publicMutationRouteError(event, err, "inherited-authorization")
		}
	}
	query := event.Request.URL.Query()
	// Only a page above, or the teamspace, gives the page anyone: one is named.
	from := strings.TrimSpace(query.Get("from"))
	if from == "" {
		return publicMutationRouteError(event, errPublicMutationInheritedFrom, "inherited-from")
	}
	afterAt, afterID := int64(0), ""
	if raw := strings.TrimSpace(query.Get("cursor")); raw != "" {
		var found bool
		if afterAt, afterID, found = parseInheritedSharePeopleCursor(raw); !found {
			return publicMutationRouteError(event, publicMutationRefused("cursor is the nextCursor the last list gave, or none to start"), "inherited-cursor")
		}
	}
	response, err := inheritedSharePeopleWindow(event.Request.Context(), event.App, authorization, from, afterAt, afterID)
	if err != nil {
		return publicMutationRouteError(event, err, "inherited-read")
	}
	return event.JSON(http.StatusOK, response)
}

// parseInheritedSharePeopleCursor reads the cursor a window of a row's people
// gives: the last one's share time and id.
func parseInheritedSharePeopleCursor(raw string) (int64, string, bool) {
	at, id, found := strings.Cut(raw, ":")
	parsed, err := strconv.ParseInt(at, 10, 64)
	if !found || err != nil || id == "" {
		return 0, "", false
	}
	return parsed, id, true
}

// inheritedSharePeopleWindow is one window of the people a row of a page's
// share window gives it — a page above, its database for a database item's
// page, or its teamspace's members with roles of their own — after the cursor.
func inheritedSharePeopleWindow(
	ctx context.Context, app core.App, authorization pageAuthorization, from string, afterAt int64, afterID string,
) (publicMutationInheritedPeopleResponse, error) {
	response := publicMutationInheritedPeopleResponse{People: []publicMutationInheritedPerson{}}
	// The teamspace's members with roles of their own, a group the window names a window of
	// (populatePublicMutationTeamspaceInvited), read on from its cursor.
	if teamspaceGroup, err := teamspaceInheritedFrom(app, authorization, from); err != nil {
		return response, err
	} else if teamspaceGroup {
		return readTeamspaceInheritedPeople(ctx, app, authorization, afterAt, afterID)
	}
	workspaceID, pageID := authorization.Workspace.WorkspaceID, authorization.Page.Id
	ancestors, err := loadPageAccessAncestorIDs(app, workspaceID, pageID)
	if err != nil {
		return response, err
	}
	// Only a page above gives the page anyone.
	if from == "" || from == pageID || !slices.Contains(ancestors, from) {
		return response, errPublicMutationInheritedFrom
	}
	// A database item's page has one group, from its database's page.
	if isDatabaseRowPageRecord(authorization.Page) {
		if from != ancestors[1] {
			return response, errPublicMutationInheritedFrom
		}
		return readRowInheritedSharePeople(ctx, app, authorization, ancestors, afterAt, afterID)
	}
	owner, _, err := publicMutationFullAccessHolder(ctx, app, authorization, ancestors)
	if err != nil {
		return response, err
	}
	above, err := json.Marshal(ancestors[1:])
	if err != nil {
		return response, err
	}
	rows := []struct {
		storedInheritedShare
		CreatedAt int64  `db:"created_at"`
		ShareID   string `db:"share_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[permission]].[[page_id]],[[permission]].[[principal_type]],[[permission]].[[principal_id]],
			` + publicMutationPrincipalColumnsSQL + `,
			[[permission]].[[role]], [[permission]].[[created_at]], [[permission]].[[id]] AS [[share_id]]
		FROM {{leafen_page_permissions}} [[permission]]
		` + publicMutationPrincipalJoinsSQL + `
		WHERE [[permission]].[[workspace_id]]={:workspaceId} AND [[permission]].[[page_id]]={:from}
			AND ` + inheritedShareFilterSQL + `
			AND ([[permission]].[[created_at]], [[permission]].[[id]]) > ({:afterAt}, {:afterId})
		ORDER BY [[permission]].[[created_at]], [[permission]].[[id]]
		LIMIT {:limit}
	`).WithContext(ctx).Bind(databaseAbove{}.bind(dbx.Params{
		"workspaceId": workspaceID, "pageId": pageID, "from": from, "ownerId": owner, "pages": string(above),
		"afterAt": afterAt, "afterId": afterID, "limit": publicMutationInheritedPeoplePage + 1,
	})).All(&rows); err != nil {
		return response, err
	}
	if len(rows) > publicMutationInheritedPeoplePage {
		rows = rows[:publicMutationInheritedPeoplePage]
		last := rows[len(rows)-1]
		response.NextCursor = strconv.FormatInt(last.CreatedAt, 10) + ":" + last.ShareID
	}
	for _, row := range rows {
		response.People = append(response.People, publicMutationInheritedPerson{
			PrincipalType: row.PrincipalType, PrincipalID: row.PrincipalID, Label: row.PrincipalLabel,
			Email: row.PrincipalEmail, UserID: row.PrincipalUser, Role: row.Role, Guest: row.Guest, Restricted: row.Restricted,
		})
	}
	return response, nil
}

// errPublicMutationInheritedFrom is a page named as where access comes
// from that gives this page none.
var errPublicMutationInheritedFrom = publicMutationRefused("from names a page above whose shares open this page, or the teamspace whose sharing it follows; the sharing settings list them")
