package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An export takes the pages its exporter opens, and whether they open one
// is the page rule's (authorizePageAccessRole), a private page's owner's as
// anyone's: someone with full access, or the owner, may lower or take off
// their role on the page or one above it (page_private_owner_role.go), and a
// page their access was taken off stays out of their export, as it leaves
// their sidebar, though it is still theirs. Asking the rule of each of the
// owner's private pages would cost a whole-workspace export a decision a
// page, so its SQL takes them all while none of their pages takes their
// access off (workspaceExportOwnPageSQL), when every one opens to them; once
// one does, its scope phase asks the rule of each and records those it
// opens, as it records the pages shared with them
// (discoverWorkspaceExportSharedPages). A page's export with its sub-pages
// asks the rule of a sub-page only where its sharing is unlinked from the
// page above: any other opens to whoever opens the page above, its shares
// only adding to what that page's sharing gives.

// workspaceExportJoinedTeamspacePageSQL says the page aliased stands in a
// teamspace its exporter, the workspace's owner, is in — by themselves, a
// group, or as everyone in a default one — where they open every page
// (effectiveTeamspaceRoleOnPage), so a whole-workspace export takes it
// without asking the rule. A page of a teamspace they are not in opens to
// them only as it does to anyone outside it — none in a private one — and
// the scope phase asks the rule of each (discoverWorkspaceExportSharedPages).
func workspaceExportJoinedTeamspacePageSQL(alias string) string {
	return `(` + alias + `.[[teamspace_id]] != '' AND EXISTS (SELECT 1 FROM {{leafen_teamspaces}} [[joined]]
		WHERE [[joined]].[[id]] = ` + alias + `.[[teamspace_id]] AND [[joined]].[[workspace_id]] = {:workspaceId} AND [[joined]].[[deleted_at]] = 0
			AND (EXISTS (SELECT 1 FROM {{leafen_teamspace_members}} [[joined_member]]
					WHERE [[joined_member]].[[workspace_id]] = [[joined]].[[workspace_id]] AND [[joined_member]].[[teamspace_id]] = [[joined]].[[id]]
						AND [[joined_member]].[[deleted_at]] = 0 AND [[joined_member]].[[principal_type]] = 'user'
						AND [[joined_member]].[[principal_id]] = {:actorId})
				OR EXISTS (SELECT 1 FROM {{leafen_teamspace_members}} [[joined_group]]
					WHERE [[joined_group]].[[workspace_id]] = [[joined]].[[workspace_id]] AND [[joined_group]].[[teamspace_id]] = [[joined]].[[id]]
						AND [[joined_group]].[[deleted_at]] = 0 AND [[joined_group]].[[principal_type]] = 'group'
						AND [[joined_group]].[[principal_id]] IN (` + workspaceGroupsOfSQL("{:workspaceId}", "{:actorId}") + `))
				OR ([[joined]].[[archived_at]] = 0 AND ` + teamspaceDefaultSQL("[[joined]].[[workspace_id]]", "[[joined]].[[id]]", "joined_default") + `))))`
}

// workspaceExportOwnPageSQL says the page aliased is one of the exporter's
// own private pages that a whole-workspace export takes without asking the
// rule.
func workspaceExportOwnPageSQL(alias string) string {
	return `(` + alias + `.[[private_owner_id]] != '' AND ` + alias + `.[[private_owner_id]] = {:actorId}
		AND NOT ` + privateOwnerAccessOffSQL("{:workspaceId}", "{:actorId}") + `)`
}

// workspaceExportOpensPrivatePage is whether the exporter opens a page the
// export's SQL doesn't take by itself: one of their own private pages or of
// a teamspace they are not in by the rule, someone else's private page
// (privateOwner) by its shares, all it may give them. An operation holding
// the page a while doesn't change it.
func workspaceExportOpensPrivatePage(app core.App, workspaceID, actorID, pageID, teamspaceID, privateOwner string) (bool, error) {
	if teamspaceID != "" || privateOwner != "" && privateOwner == actorID {
		return workspaceExportOpensPage(app, actorID, pageID)
	}
	role, err := effectiveUserPageAccessRole(app, workspaceID, pageID, actorID)
	if isPermissionDenied(err) {
		return false, nil
	}
	return err == nil && role >= pageAccessRoleView, err
}

// workspaceExportOpensPage is whether the exporter opens the page by the
// rule, whatever operation holds it a while.
func workspaceExportOpensPage(app core.App, actorID, pageID string) (bool, error) {
	_, err := pageAccessDespiteHold(authorizePageAccessRole(app, actorID, pageID, pageAccessRoleView))
	if isPermissionDenied(err) {
		return false, nil
	}
	return err == nil, err
}

// recordWorkspaceExportChildren records in a page export's scope the pages
// found under pages of it, as deep as each other, that its exporter opens,
// each to be read for its own; one they don't open stays out with every page
// under it. One found under two goes by the first, as they were found.
func recordWorkspaceExportChildren(
	app core.App, job storedJob, actorID string, parents []storedWorkspaceExportScopePage, children []discoveredWorkspaceExportPage,
) error {
	if len(children) == 0 {
		return nil
	}
	ids := make([]string, 0, len(children))
	for _, child := range children {
		ids = append(ids, child.ID)
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	unlinked := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[page_id]] FROM {{leafen_page_share_unlinks}} WHERE [[page_id]] IN (SELECT [[value]] FROM json_each({:ids}))
	`).Bind(dbx.Params{"ids": string(encoded)}).Column(&unlinked); err != nil {
		return err
	}
	asked := make(map[string]bool, len(unlinked))
	for _, id := range unlinked {
		asked[id] = true
	}
	taken := make([][3]any, 0, len(children))
	for _, child := range children {
		if asked[child.ID] {
			opens, err := workspaceExportOpensPage(app, actorID, child.ID)
			if err != nil {
				return err
			}
			if !opens {
				continue
			}
		}
		taken = append(taken, [3]any{child.ID, parents[child.Above].PageID, child.RowPage})
	}
	if encoded, err = json.Marshal(taken); err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		INSERT INTO {{leafen_workspace_export_scope_pages}}
			([[job_id]], [[page_id]], [[parent_id]], [[is_root]], [[expanded]], [[discovered]], [[row_page]])
		SELECT {:jobId}, json_extract([[taken]].[[value]], '$[0]'), json_extract([[taken]].[[value]], '$[1]'), FALSE, FALSE,
			{:discovered}, json_extract([[taken]].[[value]], '$[2]')
		FROM json_each({:taken}) AS [[taken]] WHERE TRUE ORDER BY [[taken]].[[key]]
		ON CONFLICT ([[job_id]], [[page_id]]) DO NOTHING
	`).Bind(dbx.Params{"jobId": job.ID, "taken": string(encoded), "discovered": parents[0].Discovered + 1}).Execute()
	return err
}
