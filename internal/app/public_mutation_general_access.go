package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A guest with full access shares a page with people, not with the workspace
// or the web: its general access isn't theirs to change. Nor is People's
// database's anyone's (people_database_access.go).
func refuseGeneralAccessChange(
	app core.App, authorization pageAuthorization, state storedPublicMutationState, input publicMutationInput,
) error {
	general := input.Action == publicMutationActionSetWebSharing ||
		input.Action == publicMutationActionGrantPermission && input.PrincipalType == publicMutationPrincipalWorkspace
	if input.Action == publicMutationActionUpdatePermission || input.Action == publicMutationActionRemovePermission {
		var count int
		err := app.DB().NewQuery(`
			SELECT COUNT(*) FROM {{leafen_page_permissions}}
			WHERE [[id]]={:id} AND [[workspace_id]]={:workspaceId} AND [[page_id]]={:pageId} AND [[principal_type]]={:workspace}
		`).Bind(dbx.Params{
			"id": input.PermissionID, "workspaceId": state.WorkspaceID, "pageId": state.PageID,
			"workspace": publicMutationPrincipalWorkspace,
		}).Row(&count)
		if err != nil {
			return err
		}
		general = count > 0
	}
	if !general {
		return nil
	}
	if err := refusePeopleDatabaseGeneralAccessChange(app, authorization, input); err != nil {
		return err
	}
	_, guest, err := publicMutationReaderSeesPeople(app, authorization)
	if err != nil {
		return err
	}
	if guest {
		return publicMutationRefused("a guest shares the page with people, not with the workspace or the web")
	}
	return nil
}
