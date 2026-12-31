package organization

import (
	"encoding/json"
	"errors"
	"slices"

	leafen "leafen.org/leafen/internal/app"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A content search of one legal hold (its filter's legalHoldId) is of what
// that hold keeps: the pages it covers, as a deletion for good judges them,
// with everything on them, and the comments its people wrote anywhere, there
// or kept since they were deleted or changed. What the hold's window says it
// keeps and what a file of it has are told apart by nobody then; a search of
// everything mixed the organization's other workspaces in.

// organizationDiscoveryHoldReachesWorkspaceSQL is whether the hold may keep
// something in a workspace of {{leafen_workspaces}}, for a search to leave
// the others unread. A person's pages may be in any, and so may one it kept
// before it was moved.
var organizationDiscoveryHoldReachesWorkspaceSQL = `(EXISTS (
	SELECT 1 FROM {{leafen_organization_legal_hold_scopes}} AS [[reach]]
	WHERE [[reach]].[[hold_id]]={:legalHoldId} AND ([[reach]].[[kind]] IN ('all','custodian')
		OR ([[reach]].[[kind]]='workspace' AND [[reach]].[[target_id]]={{leafen_workspaces}}.[[id]])
		OR ([[reach]].[[kind]]='page' AND EXISTS (SELECT 1 FROM {{leafen_pages}} AS [[reached]]
			WHERE [[reached]].[[id]]=[[reach]].[[target_id]] AND [[reached]].[[workspace]]={{leafen_workspaces}}.[[id]]))))
	OR {{leafen_workspaces}}.[[id]] IN (` + leafen.LegalHoldMovedPagesWorkspacesSQL("{:legalHoldId}") + `))`

// assertOrganizationDiscoveryLegalHold refuses a search of a hold that isn't
// the organization's, or no longer keeps anything, and one asked by someone
// who may search but not manage holds: it would say what one covers.
func assertOrganizationDiscoveryLegalHold(app core.App, by leafen.OrganizationAuthorization, holdID string) error {
	if holdID == "" {
		return nil
	}
	if _, err := leafen.AuthorizeOrganization(app, by.PrincipalID, by.OrganizationID, leafen.PermissionOrganizationLegalHolds); err != nil {
		return err
	}
	hold, err := loadLegalHold(app, by.OrganizationID, holdID)
	switch {
	case errors.Is(err, errLegalHoldNotFound):
		return leafen.Refuse(errOrganizationDiscoveryInvalid, "legalHoldId names a legal hold that isn't this organization's")
	case err != nil:
		return errors.Join(errOrganizationDiscoveryUnavailable, err)
	case hold.Status != leafen.LegalHoldStatusActive:
		return leafen.Refuse(errOrganizationDiscoveryInvalid, "legalHoldId names a legal hold that was released")
	}
	return nil
}

// organizationDiscoveryKeptByHold leaves, of a window's items and of those
// whose words couldn't be read, what the hold keeps; all of them where the
// search is of no hold.
func organizationDiscoveryKeptByHold(
	app core.App, holdID, workspaceID string, items, unread []discoveryItem,
) (kept, keptUnread []discoveryItem, err error) {
	if holdID == "" || len(items)+len(unread) == 0 {
		return items, unread, nil
	}
	files := []string{}
	for _, item := range items {
		if item.Type == "file" {
			files = append(files, item.ID)
		}
	}
	shown, err := organizationDiscoveryFilePages(app, files, holdID)
	if err != nil {
		return nil, nil, err
	}
	asked, people := []string{}, []string{}
	for _, item := range slices.Concat(items, unread) {
		asked = append(asked, item.PageID)
		asked = append(asked, shown[item.ID].Pages...)
		people = append(people, item.CreatedBy)
	}
	pages, err := organizationDiscoveryHoldPages(app, holdID, workspaceID, asked)
	if err != nil {
		return nil, nil, err
	}
	custodians, err := organizationDiscoveryHoldPeople(app, holdID, people)
	if err != nil {
		return nil, nil, err
	}
	keep := func(item discoveryItem) (discoveryItem, bool) {
		switch item.Type {
		case "file":
			// Named by a page the hold keeps, where the first page showing it isn't.
			if at := slices.IndexFunc(shown[item.ID].Pages, func(id string) bool { return pages[id] }); !pages[item.PageID] && at >= 0 {
				item.PageID = shown[item.ID].Pages[at]
			}
			return item, pages[item.PageID] || shown[item.ID].Kept
		case "comment", "deleted_comment", "comment_version":
			return item, pages[item.PageID] || custodians[item.CreatedBy] || slices.Contains(item.holds, holdID)
		}
		return item, pages[item.PageID]
	}
	for _, item := range items {
		if item, ours := keep(item); ours {
			kept = append(kept, item)
		}
	}
	for _, item := range unread {
		if item, ours := keep(item); ours {
			keptUnread = append(keptUnread, item)
		}
	}
	return kept, keptUnread, nil
}

// organizationDiscoveryHoldPages says which of the workspace's pages the hold
// keeps, by the rules a deletion for good is judged by: the whole
// organization's, its workspace's, one it is set on or under one, one of its
// people's, and one it kept where it was before it was moved, or under one.
func organizationDiscoveryHoldPages(app core.App, holdID, workspaceID string, pageIDs []string) (map[string]bool, error) {
	encoded, err := json.Marshal(pageIDs)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	err = app.DB().NewQuery(`
		SELECT [[page]].[[id]] FROM {{leafen_pages}} AS [[page]]
		JOIN {{leafen_organization_legal_holds}} AS [[hold]] ON [[hold]].[[id]]={:legalHoldId}
		WHERE [[page]].[[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[page]].[[workspace]]={:workspaceId}
			AND (EXISTS (SELECT 1 FROM {{leafen_organization_legal_hold_scopes}} AS [[scope]]
					WHERE [[scope]].[[hold_id]]=[[hold]].[[id]] AND ([[scope]].[[kind]]='all'
						OR ([[scope]].[[kind]]='workspace' AND [[scope]].[[target_id]]=[[page]].[[workspace]])
						OR ([[scope]].[[kind]]='custodian' AND ` +
		leafen.LegalHoldCustodianKeepsPageSQL("[[hold]]", "[[scope]].[[target_id]]", "[[page]]") + `)))
				OR EXISTS (` + leafen.LegalHoldPagePathSQL("SELECT [[page]].[[id]]") + `
					SELECT 1 FROM [[held_path]] JOIN {{leafen_organization_legal_hold_scopes}} AS [[scope]]
						ON [[scope]].[[hold_id]]=[[hold]].[[id]] AND [[scope]].[[kind]]='page' AND [[scope]].[[target_id]]=[[held_path]].[[id]])
				OR EXISTS (` + leafen.LegalHoldPagePathSQL("SELECT [[page]].[[id]]") + `
					SELECT 1 FROM [[held_path]] WHERE [[held_path]].[[id]] IN (` + leafen.LegalHoldMovedPagesInSQL("[[hold]].[[id]]", "{:workspaceId}") + `)))
	`).Bind(dbx.Params{"legalHoldId": holdID, "workspaceId": workspaceID, "ids": string(encoded)}).Column(&ids)
	return discoveryIDSet(ids), err
}

func organizationDiscoveryHoldPeople(app core.App, holdID string, people []string) (map[string]bool, error) {
	encoded, err := json.Marshal(people)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	err = app.DB().NewQuery(`
		SELECT [[target_id]] FROM {{leafen_organization_legal_hold_scopes}}
		WHERE [[hold_id]]={:legalHoldId} AND [[kind]]='custodian' AND [[target_id]] IN (SELECT [[value]] FROM json_each({:ids}))
	`).Bind(dbx.Params{"legalHoldId": holdID, "ids": string(encoded)}).Column(&ids)
	return discoveryIDSet(ids), err
}

// organizationDiscoveryFileOn is where a file is: the pages showing it, and
// whether a comment kept for the hold has it.
type organizationDiscoveryFileOn struct {
	Pages []string
	Kept  bool
}

func organizationDiscoveryFilePages(app core.App, fileIDs []string, holdID string) (map[string]organizationDiscoveryFileOn, error) {
	on := map[string]organizationDiscoveryFileOn{}
	if len(fileIDs) == 0 {
		return on, nil
	}
	encoded, err := json.Marshal(fileIDs)
	if err != nil {
		return nil, err
	}
	rows := []struct {
		FileID string `db:"file_id"`
		PageID string `db:"page_id"`
		Kept   bool   `db:"kept"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT DISTINCT [[reference]].[[file_id]], COALESCE(` + leafen.FileReferenceShownPageSQL("[[reference]]") + `, '') AS [[page_id]], 0 AS [[kept]]
		FROM {{leafen_file_references}} AS [[reference]] WHERE [[reference]].[[file_id]] IN (SELECT [[value]] FROM json_each({:ids}))
		UNION ALL
		SELECT [[kept]].[[file_id]], '', 1 FROM {{leafen_held_comment_files}} AS [[kept]]
		JOIN {{leafen_held_comments}} AS [[line]] ON [[line]].[[id]]=[[kept]].[[line_id]]
		WHERE [[kept]].[[file_id]] IN (SELECT [[value]] FROM json_each({:ids}))
			AND EXISTS (SELECT 1 FROM json_each([[line]].[[holds_json]]) AS [[held_for]] WHERE [[held_for]].[[value]]={:legalHoldId})
	`).Bind(dbx.Params{"ids": string(encoded), "legalHoldId": holdID}).All(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		file := on[row.FileID]
		file.Kept = file.Kept || row.Kept
		if row.PageID != "" {
			file.Pages = append(file.Pages, row.PageID)
		}
		on[row.FileID] = file
	}
	return on, nil
}

func discoveryIDSet(ids []string) map[string]bool {
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}

// organizationDiscoveryPagesDeletedForGood is what a page deleted for good
// says besides being in the trash, by its ID: since when, by whom, and when
// it goes. Everyone else no longer finds it in the trash, so an item that
// said inTrash alone named a page that isn't there.
func organizationDiscoveryPagesDeletedForGood(
	app core.App, workspaceID string, rows []organizationDiscoveryPageCandidate,
) (map[string]map[string]any, error) {
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	deleted, err := leafen.PagesDeletedForGood(app, workspaceID, ids)
	if err != nil || len(deleted) == 0 {
		return nil, err
	}
	people := []string{}
	for _, one := range deleted {
		people = append(people, one.By)
	}
	names, err := leafen.PeopleNames(app, people)
	if err != nil {
		return nil, err
	}
	said := make(map[string]map[string]any, len(deleted))
	for id, one := range deleted {
		said[id] = map[string]any{
			"permanentlyDeletedAt": discoveryMillis(one.At), "removedForGoodAt": discoveryMillis(one.EndsAt),
		}
		if one.By != "" {
			said[id]["permanentlyDeletedBy"], said[id]["permanentlyDeletedByName"] = one.By, names[one.By]
		}
	}
	return said, nil
}
