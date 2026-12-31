package app

import (
	"database/sql"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a page is to the person asking, since the server's data took the
// history it is in (GET /data-epoch?page=). A device whose copies are from
// before shows them until its person answers what becomes of them, a page the
// data as restored doesn't let them read among them: they may have written
// there after the backup. One taken away from them since is another matter:
// whoever took it away meant it to close, on that screen too.
const (
	// The person reads it.
	dataEpochPageOpen = "open"
	// They don't, and their access was taken away after the change: they were
	// taken out of its workspace, its teamspace or a group it is shared with,
	// its sharing or its teamspace's changed, or it was moved — it, or a page
	// above it that reaches it.
	dataEpochPageTaken = "taken"
	// They don't for any other reason, or the server has no such page.
	dataEpochPageClosed = "closed"
)

// dataEpochPageFor answers of the page an ID names, or of the database: one
// shared on its own opens by its own ID, its page closed.
func dataEpochPageFor(app core.App, userID, id string, changedAt int64) (string, error) {
	_, err := authorizeCollaborationStateRoom(app, userID, id)
	if err == nil {
		return dataEpochPageOpen, nil
	}
	if !isPermissionDenied(err) {
		return "", err
	}
	database, err := databaseNamed(app, id)
	if err != nil {
		return "", err
	}
	pageID := id
	if database.ContainerID != "" {
		pageID = database.PageID
		if _, err = authorizeCollaborationStateRoom(app, userID, pageID); isPermissionDenied(err) {
			_, err = authorizeDatabaseAlone(app, userID, pageID, database.ContainerID, pageAccessRoleView)
		}
		if err == nil {
			return dataEpochPageOpen, nil
		}
		if !isPermissionDenied(err) {
			return "", err
		}
	}
	page, err := app.FindRecordById(pagesCollection, pageID)
	if errors.Is(err, sql.ErrNoRows) {
		return dataEpochPageClosed, nil
	}
	if err == nil && database.ContainerID == "" && isDatabaseRowPageRecord(page) {
		database, err = dataSourceOwnDatabase(app, page.GetString("data_source_id"))
	}
	if err != nil {
		return "", err
	}
	workspaceID := page.GetString("workspace")
	taken, err := takenOutOfWorkspaceSince(app, workspaceID, userID, changedAt)
	if teamspaceID := page.GetString("teamspace_id"); err == nil && !taken && teamspaceID != "" {
		taken, err = takenOutOfTeamspaceSince(app, workspaceID, teamspaceID, userID, changedAt)
	}
	if err == nil && !taken {
		taken, err = pageAccessMovedSince(app, page, database, userID, changedAt)
	}
	if err != nil {
		return "", err
	}
	if taken {
		return dataEpochPageTaken, nil
	}
	return dataEpochPageClosed, nil
}

// databaseNamed is the database an ID names and the page holding it, or none.
func databaseNamed(app core.App, id string) (sourceDatabase, error) {
	found := sourceDatabase{}
	err := app.DB().NewQuery(`SELECT [[id]] AS [[container_id]], [[page_id]] FROM {{leafen_database_containers}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": id}).One(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return sourceDatabase{}, nil
	}
	return found, err
}

// pageAccessMovedSinceSQL finds, of the pages in {:pages} — a page and
// those above it that reach it — what changed since {:since} in whom they are
// open to: their sharing, each change of which, by whatever way, is a new
// revision of that page's sharing settings (page_sharing_follow.go); where
// they are (page_state_changes.go); who may open {:teamspace}'s pages, which
// the log says; the shares {:database} has of its own on {:holder}, which it
// says too; and a group any of them is shared with, once {:user} was in it and
// was taken out or the group went. A share with a group stays as it was then,
// so nothing of the page tells of it.
var pageAccessMovedSinceSQL = `SELECT 1 FROM {{leafen_public_mutation_states}}
		WHERE [[workspace_id]] = {:workspace} AND [[page_id]] IN (SELECT [[value]] FROM json_each({:pages})) AND [[updated_at]] >= {:since}
	UNION ALL SELECT 1 FROM {{leafen_page_state_changes}}
		WHERE [[page_id]] IN (SELECT [[value]] FROM json_each({:pages})) AND [[part]] = '` + string(pageStatePlace) + `' AND [[made_at]] >= {:since}
	UNION ALL SELECT 1 FROM {{leafen_organization_audit_events}}
		WHERE [[subject_type]] = 'teamspace' AND [[subject_id]] = {:teamspace} AND [[created]] >= {:since} AND {:teamspace} != ''
			AND ([[action]] = 'teamspace.` + teamspaceActionArchive + `' OR [[action]] = 'teamspace.` + teamspaceActionUpdate + `'
				AND EXISTS (SELECT 1 FROM json_each([[metadata_json]], '$.changes') WHERE json_extract([[value]], '$.setting') IN ('access', 'openPageRole')))
	UNION ALL SELECT 1 FROM {{leafen_organization_audit_events}}
		WHERE [[subject_type]] = 'page' AND [[subject_id]] = {:holder} AND [[created]] >= {:since} AND {:database} != ''
			AND [[action]] LIKE 'public_mutation.%' AND json_extract([[metadata_json]], '$.databaseId') = {:database}
	UNION ALL SELECT 1 FROM (` + groupsSharedWithSQL + `) [[share]]
		JOIN {{leafen_organization_audit_events}} [[event]] ON [[event]].[[created]] >= {:since} AND (
			[[event]].[[subject_type]] = 'permission_group' AND [[event]].[[subject_id]] = [[share]].[[principal_id]] AND (
				[[event]].[[action]] = 'workspace.permission_group.member_remove' AND json_extract([[event]].[[metadata_json]], '$.memberId') = {:user}
				OR [[event]].[[action]] IN ('workspace.permission_group.delete', 'notion_admin.permission_group.delete')
					AND EXISTS (SELECT 1 FROM {{leafen_workspace_permission_group_members}} WHERE [[group_id]] = [[share]].[[principal_id]] AND [[user_id]] = {:user}))
			OR [[event]].[[subject_type]] = 'permission_group_member' AND [[event]].[[subject_id]] = [[share]].[[principal_id]] || ':' || {:user}
				AND [[event]].[[action]] = 'notion_admin.permission_group.member.remove')
	UNION ALL SELECT 1 FROM (` + groupsSharedWithSQL + `) [[share]]
		JOIN {{leafen_company_group_changes}} [[went]] ON [[went]].[[group_id]] = [[share]].[[principal_id]]
		WHERE [[went]].[[created_at]] >= {:since} AND ` + wentWithCompanyGroupSQL

// groupsSharedWithSQL are the groups the pages in {:pages}, or {:database} of
// its own, are shared with.
const groupsSharedWithSQL = `SELECT [[principal_id]] FROM {{leafen_page_permissions}}
			WHERE [[page_id]] IN (SELECT [[value]] FROM json_each({:pages})) AND [[principal_type]] = 'group'
		UNION ALL SELECT [[principal_id]] FROM {{leafen_database_shares}} WHERE [[container_id]] = {:database} AND [[principal_type]] = 'group'`

// pageAccessMovedSince says whether who the page, one above it that reaches
// it, or the database the page is an item of or holds, is open to changed at
// since or after, in a way that may have closed it to the account.
func pageAccessMovedSince(app core.App, page *core.Record, database sourceDatabase, userID string, since int64) (bool, error) {
	workspaceID := page.GetString("workspace")
	pages, err := loadPageAccessAncestorIDs(app, workspaceID, page.Id)
	if err != nil {
		return false, err
	}
	encoded, err := json.Marshal(pages)
	if err != nil {
		return false, err
	}
	changed := false
	err = app.DB().NewQuery(`SELECT EXISTS (` + pageAccessMovedSinceSQL + `)`).Bind(dbx.Params{
		"workspace": workspaceID, "teamspace": page.GetString("teamspace_id"), "pages": string(encoded),
		"database": database.ContainerID, "holder": database.PageID, "user": userID, "since": since,
	}).Row(&changed)
	return changed, err
}
