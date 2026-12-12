package app

import (
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An uploaded profile cover is the profile's file: the profile keeps it, by
// its ID or its address, and no reference row does, so every rule asking who
// holds a file asks here too. The file stays while a profile shows it — the
// cleanup of files nothing holds lets it be, one it had already scheduled is
// dropped as it comes due, and a page moving to another workspace leaves it —
// and goes the usual way once none does. Whoever opens the profile reads it,
// and so does its uploader while nothing else holds it.

// fileHeldWithoutReferenceSQL is whether a workspace's own places hold a file
// no reference row does: its icon, a teamspace's or a group's not deleted
// (held_icon_files.go), a person's profile cover or the cover of someone's
// "내 작업" (my_task_cover.go). workspaceID and fileID are
// SQL naming the columns or parameters to ask about.
func fileHeldWithoutReferenceSQL(workspaceID, fileID string) string {
	address := "'" + productFilePresentationPrefix + "' || " + fileID
	return `(EXISTS (SELECT 1 FROM {{leafen_workspaces}} AS [[held_workspace]]
			WHERE [[held_workspace]].[[id]] = ` + workspaceID + ` AND [[held_workspace]].[[icon]] = ` + address + `)
		OR EXISTS (SELECT 1 FROM {{leafen_teamspaces}} AS [[held_teamspace]]
			WHERE [[held_teamspace]].[[workspace_id]] = ` + workspaceID + ` AND [[held_teamspace]].[[deleted_at]] = 0
				AND [[held_teamspace]].[[icon]] = ` + address + `)
		OR EXISTS (SELECT 1 FROM {{leafen_workspace_permission_groups}} AS [[held_group]]
			WHERE [[held_group]].[[workspace_id]] = ` + workspaceID + ` AND [[held_group]].[[deleted_at]] IS NULL
				AND [[held_group]].[[icon]] = ` + address + `)
		OR EXISTS (SELECT 1 FROM {{leafen_workspace_person_profiles}} AS [[covered]]
			WHERE [[covered]].[[workspace_id]] = ` + workspaceID + ` AND [[covered]].[[cover]] IN (` + fileID + `, ` + address + `))
		OR ` + myTaskCoverHeldSQL(workspaceID, fileID, address) + `)`
}

// personCoverFileOpen says whether a member of the file's workspace reads it
// as the cover of a profile they open.
func personCoverFileOpen(app core.App, principalID, workspaceID, fileID string) (bool, error) {
	people := []string{}
	if err := app.DB().NewQuery(`SELECT [[user_id]] FROM {{leafen_workspace_person_profiles}}
		WHERE [[workspace_id]] = {:workspace} AND [[cover]] IN ({:file}, {:address})`).
		Bind(dbx.Params{"workspace": workspaceID, "file": fileID, "address": productFilePresentationPrefix + fileID}).
		Column(&people); err != nil || len(people) == 0 {
		return false, err
	}
	settings, err := loadPeopleProfileSettings(app, workspaceID)
	if err != nil || !settings.Directory {
		return false, err
	}
	authorization, err := authorizeWorkspace(app, principalID, workspaceID, permissionWorkspaceRead)
	if isPermissionDenied(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	reach, err := loadPeoplePageReach(app, authorization)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(people, reach.opensPerson), nil
}

// settlePersonCoverFiles keeps the file a profile's cover now shows and lets
// the one it showed before go, of those the workspace still has.
func settlePersonCoverFiles(app core.App, workspaceID string, covers ...string) error {
	fileIDs := []string{}
	for _, cover := range covers {
		fileID, managed := productFilePresentationID(cover)
		if !managed {
			continue
		}
		var kept int
		if err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_files}}
			WHERE [[id]] = {:id} AND [[workspace]] = {:workspace})`).
			Bind(dbx.Params{"id": fileID, "workspace": workspaceID}).Row(&kept); err != nil {
			return err
		}
		if kept == 1 {
			fileIDs = append(fileIDs, fileID)
		}
	}
	if len(fileIDs) == 0 {
		return nil
	}
	return reconcileProductFileReferenceLifecycle(app, workspaceID, fileIDs)
}
