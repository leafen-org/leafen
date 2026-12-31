package app

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The pages in a workspace's trash that an active legal hold keeps from
// permanent deletion, for the trashed page's band and the trash's lines to
// say so before the press instead of a refusal after it. The workspace's
// owners read it, the ones who may delete forever, as they see
// 보안 › 데이터 보존's held pages, and so do the organization's people who
// manage its legal holds: a compliance admin who can't delete forever was
// told only "no permission" and couldn't tell the hold kept the page. Of
// those, only the pages they read (owner_listed_pages.go). Anyone else
// reading the workspace is answered none: a hold isn't theirs to know of.
//
// A line is held when its page or a page under it is covered — the whole
// organization, the workspace, the page or a custodian whose page it is — as the
// permanent deletion asks of the page and then of each page it discovers
// below. Without the organization module an active hold keeps every page.
//
// A trashed page's band asks of its own page or database alone (pageId,
// databaseId, repeated): only those are judged as the reader reads them,
// where answering the whole trash judged every held page in it each time a
// band opened (2026-11-18: 10,004 held pages, 1.2 s on a NAS-class server),
// and only what is under them is walked: walking the whole trash for one
// band read every page and database page in it, a database's 10,000 rows
// among them, however small the asked page.

// pageTrashLegalHoldsAskedMost is how many pages and databases one request
// may ask of.
const pageTrashLegalHoldsAskedMost = 200

func registerPageTrashLegalHoldRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+pageTrashLegalHoldsPath, readPageTrashLegalHolds)
}

func readPageTrashLegalHolds(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	query := event.Request.URL.Query()
	askedPages, askedDatabases := query["pageId"], query["databaseId"]
	asked := len(askedPages) > 0 || len(askedDatabases) > 0
	if len(askedPages)+len(askedDatabases) > pageTrashLegalHoldsAskedMost {
		return apiError(event, http.StatusBadRequest, errorCodePagePermanentDeleteInvalid,
			"Ask of up to 200 pages and databases at once (pageId, databaseId), or of none for the whole trash.")
	}
	authorization, err := authorizeWorkspace(event.App, user.Id, workspaceID, permissionWorkspaceRead)
	if err != nil {
		return pagePermanentDeleteError(event, err, "trash-legal-holds-authorize")
	}
	reader, err := trashLegalHoldsReader(event.App, user.Id, authorization)
	if err != nil {
		return pagePermanentDeleteError(event, err, "trash-legal-holds-authorize")
	}
	if !reader {
		return event.JSON(http.StatusOK, pageTrashLegalHoldsResponse{PageIDs: []string{}, DatabaseIDs: []string{}})
	}
	pageIDs := []string{}
	if !asked || len(askedPages) > 0 {
		pageIDs, err = trashedPagesKeptByLegalHold(event.App, workspaceID, askedPages)
	}
	if err == nil {
		pageIDs, err = pagesPersonReads(event.App, user.Id, pageIDs)
	}
	if err != nil {
		return pagePermanentDeleteError(event, errors.Join(errPagePermanentDeleteUnavailable, err), "trash-legal-holds")
	}
	databaseIDs := []string{}
	if !asked || len(askedDatabases) > 0 {
		databaseIDs, err = trashedDatabasesKeptByLegalHold(event.App, workspaceID, user.Id, askedDatabases)
	}
	if err != nil {
		return pagePermanentDeleteError(event, errors.Join(errPagePermanentDeleteUnavailable, err), "trash-legal-hold-databases")
	}
	return event.JSON(http.StatusOK, pageTrashLegalHoldsResponse{PageIDs: pageIDs, DatabaseIDs: databaseIDs})
}

// trashLegalHoldsReader is whether the person may know which of the
// workspace's trashed pages a legal hold keeps: its owners and the
// organization's legal hold managers.
func trashLegalHoldsReader(app core.App, userID string, authorization workspaceAuthorization) (bool, error) {
	if authorization.Role == workspaceRoleOwner {
		return true, nil
	}
	organizationID := authorization.Workspace.GetString("organization")
	if organizationID == "" {
		return false, nil
	}
	if _, err := authorizeOrganization(app, userID, organizationID, permissionOrganizationLegalHolds); isPermissionDenied(err) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	return true, nil
}

// trashedPagesKeptByLegalHold names the pages in the workspace's trash a
// hold keeps: of those asked when any are, else every one.
func trashedPagesKeptByLegalHold(app core.App, workspaceID string, asked []string) ([]string, error) {
	if len(asked) == 0 {
		return trashedPagesKeptOf(app, workspaceID, trashedPageRootsSQL)
	}
	if active, err := trashLegalHoldActive(app, workspaceID); err != nil || !active {
		return []string{}, err
	}
	return askedTrashedPagesKeptByLegalHold(app, workspaceID, asked, organizationPolicy.PermanentDeleteHold == nil)
}

// trashLegalHoldActive reports whether a hold may keep something in the
// workspace's trash; without the organization module any active hold does.
func trashLegalHoldActive(app core.App, workspaceID string) (bool, error) {
	if !tableKnown(app, organizationLegalHoldsTable) {
		return false, nil
	}
	if organizationPolicy.PermanentDeleteHold == nil {
		return legalHoldsKeptWithoutModule(app)
	}
	return legalHoldActiveOverWorkspace(app, workspaceID)
}

// trashedPageRootsSQL is each page in the workspace's trash by itself, deleted
// templates among them, a database page there with the one whose trash it went
// with, and each page of a data source there (dataSourceInTrashSQL), which the
// trash lists too: those were left out, and their lines kept a live delete.
// Each comes with the one above it there.
var trashedPageRootsSQL = `
			SELECT [[page]].[[id]], '' FROM {{leafen_pages}} AS [[page]]
			WHERE [[page]].[[workspace]] = {:workspaceId} AND [[page]].[[data_source_id]] = '' AND [[page]].[[in_trash]] = 1
			UNION
			SELECT [[row_trash]].[[row_id]], CASE WHEN [[row_trash]].[[root_row_id]] != [[row_trash]].[[row_id]]
				THEN [[row_trash]].[[root_row_id]] ELSE '' END FROM {{leafen_database_row_trash}} AS [[row_trash]]
			WHERE [[row_trash]].[[workspace_id]] = {:workspaceId} AND [[row_trash]].[[deleting]] = 0
			UNION
			SELECT [[template_trash]].[[template_id]], '' FROM {{leafen_database_toolbar_template_state}} AS [[template_trash]]
			WHERE [[template_trash]].[[workspace_id]] = {:workspaceId} AND [[template_trash]].[[deleted_at]] != ''
			UNION
			SELECT [[source_row]].[[id]], '' FROM {{leafen_data_sources}} AS [[source]]
			CROSS JOIN {{leafen_database_rows}} AS [[source_row]] ON [[source_row]].[[owner]] = [[source]].[[owner]]
				AND [[source_row]].[[page_id]] = [[source]].[[page_id]] AND [[source_row]].[[data_source_id]] = [[source]].[[id]]
			WHERE [[source]].[[workspace_id]] = {:workspaceId} AND ` + dataSourceInTrashSQL("[[source]].[[id]]")

// trashedPagesKeptOf names those a hold keeps of the pages roots selects, in
// the workspace's trash, and of the pages under them — the database pages and
// templates that go with them too (page_permanent_delete_database_pages.go) —,
// with every one above a held one. Nothing is walked while no hold is active:
// the usual answer, at once.
func trashedPagesKeptOf(app core.App, workspaceID, roots string) ([]string, error) {
	pageIDs := []string{}
	if active, err := trashLegalHoldActive(app, workspaceID); err != nil || !active {
		return pageIDs, err
	}
	held := legalHoldRetainsPageSQL("[[trashed]].[[id]]", "{:workspaceId}")
	if organizationPolicy.PermanentDeleteHold == nil {
		held = "1"
	}
	err := app.DB().NewQuery(`
		WITH RECURSIVE [[trashed]] ([[id]], [[above]]) AS (` + roots + `
			UNION
			SELECT [[child]].[[id]], [[trashed]].[[id]] FROM [[trashed]]
			JOIN {{leafen_pages}} AS [[child]] ON [[child]].[[parent_id]] = [[trashed]].[[id]]
			UNION
			SELECT [[row]].[[id]], [[trashed]].[[id]] FROM [[trashed]]
			JOIN {{leafen_database_rows}} AS [[row]] ON [[row]].[[page_id]] = [[trashed]].[[id]]
			UNION
			SELECT [[template]].[[id]], [[trashed]].[[id]] FROM [[trashed]]
			JOIN {{leafen_database_templates}} AS [[template]] ON [[template]].[[page_id]] = [[trashed]].[[id]]
		),
		[[kept]] ([[id]], [[above]]) AS (
			SELECT [[trashed]].[[id]], [[trashed]].[[above]] FROM [[trashed]] WHERE ` + held + `
			UNION
			SELECT [[trashed]].[[id]], [[trashed]].[[above]] FROM [[kept]]
			JOIN [[trashed]] ON [[trashed]].[[id]] = [[kept]].[[above]]
		)
		SELECT DISTINCT [[id]] FROM [[kept]]
	`).Bind(dbx.Params{"workspaceId": workspaceID}).Column(&pageIDs)
	if err != nil {
		return nil, err
	}
	return pageIDs, nil
}

// keptAmong keeps those of ids that asked names, in order.
func keptAmong(ids, asked []string) []string {
	named := make(map[string]bool, len(asked))
	for _, id := range asked {
		named[strings.TrimSpace(id)] = true
	}
	kept := make([]string, 0, min(len(ids), len(asked)))
	for _, id := range ids {
		if named[strings.TrimSpace(id)] && !slices.Contains(kept, strings.TrimSpace(id)) {
			kept = append(kept, strings.TrimSpace(id))
		}
	}
	return kept
}
