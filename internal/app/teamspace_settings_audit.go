package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A change of a workspace's teamspace settings — which teamspaces everyone is
// put in, whether only owners make new ones — is about the workspace, not a
// teamspace: its audit line names the workspace and what the setting was and
// became, the default teamspaces by name as they were called then
// (2026-12-22: the line read "deleted", its target looked for among the
// teamspaces, and named no teamspace put on the list).

// teamspaceAuditTargetType is what the audit line of a teamspace change
// touched: the teamspace, or the workspace its settings are.
func teamspaceAuditTargetType(workspaceID string, response teamspaceMutationResponse) string {
	if response.TeamspaceID == workspaceID {
		return "workspace"
	}
	return "teamspace"
}

// teamspaceSettingsAuditBefore reads the settings a change of them starts
// from; nil for a change of a teamspace.
func teamspaceSettingsAuditBefore(app core.App, authority teamspaceAuthority, action string) (*storedTeamspaceSettings, error) {
	if action != teamspaceActionSetDefaults && action != teamspaceActionUpdateSettings {
		return nil, nil
	}
	settings, err := loadTeamspaceSettings(app, authority)
	return &settings, err
}

// addTeamspaceSettingsAudit puts what a settings change changed on its audit
// line's metadata, as "from" and "to": the default teamspaces' names in their
// order, or whether only owners make teamspaces.
func addTeamspaceSettingsAudit(
	app core.App, metadata map[string]any, before *storedTeamspaceSettings, action string, response teamspaceMutationResponse,
) error {
	if before == nil || response.Settings == nil {
		return nil
	}
	if action == teamspaceActionUpdateSettings {
		metadata["from"], metadata["to"] = before.OwnersOnlyCreate, response.Settings.OwnersOnlyCreate
		return nil
	}
	from, err := teamspaceNamesInOrder(app, before.defaultIDs())
	if err != nil {
		return err
	}
	to, err := teamspaceNamesInOrder(app, response.Settings.DefaultTeamspaceIDs)
	metadata["from"], metadata["to"] = from, to
	return err
}

// teamspaceNamesInOrder names each teamspace the ids list, in their order,
// leaving out one that isn't there any more.
func teamspaceNamesInOrder(app core.App, ids []string) ([]string, error) {
	listed, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	names := []string{}
	err = app.DB().NewQuery(`SELECT [[team]].[[name]] FROM json_each({:ids}) [[listed]]
		JOIN {{leafen_teamspaces}} [[team]] ON [[team]].[[id]] = [[listed]].[[value]] ORDER BY [[listed]].[[key]]`).
		Bind(dbx.Params{"ids": string(listed)}).Column(&names)
	return names, err
}
