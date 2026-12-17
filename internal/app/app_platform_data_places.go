package app

import (
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The places an app's shared data goes (docs/app-platform.md 6): a teamspace
// the workspace's people edit, one they only view, and the app account's own
// pages, each with a root page its steps make their data under. A place is
// made the first time data goes there: at the workspace's first making, or
// when a later version first marks an entry locked or hidden — then the
// people already in the workspace join its teamspace, as they joined the
// others at the first making.

// appDataPlaces are the places shared data goes, in the order they are made.
var appDataPlaces = []string{appDataPlaceEdit, appDataPlaceView, appDataPlaceHidden}

// makeAppDataPlace answers a place's root page, made — with the teamspace the
// place is, but for the account's own pages — where the workspace has none
// yet. made is what the workspace's data was made as, by its key.
func makeAppDataPlace(app core.App, session appDataSession, install storedAppInstall, manifest appManifest,
	workspace storedAppWorkspace, made map[string]appDataRow, place string) (string, error) {
	if root, found := made[appRootKey(place)]; found {
		return root.Page, nil
	}
	name := appOrganizationName(app, manifest, workspace.TenancyKey)
	viewTeamspace, rootTitles := appPlaceTitles(name, appOrganizationLanguage(app, workspace.TenancyKey))
	// Each under the one request ID it always takes, and found again — named
	// as then — when a run was cut short before its record
	// (app_platform_data_made_once.go).
	rootRequest := appDataRequestID("app-root-", install, workspace.TenancyKey, "", appRootKey(place))
	root, err := appDataPageMadeBefore(app, workspace.AccountID, workspace.WorkspaceID, rootRequest)
	if err != nil {
		return "", err
	}
	input := map[string]any{"requestId": rootRequest, "workspaceId": workspace.WorkspaceID, "title": rootTitles[place]}
	if teamspace, found := made[appTeamspaceKey(place)]; found {
		input["teamspaceId"] = teamspace.Page
	} else if place != appDataPlaceHidden {
		teamspaceRequest := appDataRequestID("app-teamspace-", install, workspace.TenancyKey, "", appTeamspaceKey(place))
		teamspaceID, err := appDataTeamspaceMadeBefore(app, workspace.AccountID, workspace.WorkspaceID, teamspaceRequest)
		if err != nil {
			return "", err
		}
		if teamspaceID == "" {
			// The view-only one says so in its name and wears a lock.
			role, icon, teamspaceName := "edit", "", name
			if place == appDataPlaceView {
				role, icon, teamspaceName = "view", "🔒", viewTeamspace
			}
			answer, err := session.native("POST", "/workspaces/"+workspace.WorkspaceID+"/teamspace-mutations", map[string]any{
				"requestId": teamspaceRequest, "action": "create", "expectedRevision": 0, "name": teamspaceName, "icon": icon,
				"access": "open", "openPageRole": role, "memberPageRole": role,
				"membersCanInvite": false, "membersCanEditSidebar": false,
			})
			if err != nil {
				return "", err
			}
			teamspace, _ := answer["teamspace"].(map[string]any)
			if teamspaceID, _ = teamspace["id"].(string); teamspaceID == "" {
				return "", errors.New("the app's teamspace wasn't made")
			}
		}
		input["teamspaceId"] = teamspaceID
		if err := recordAppData(app, install, workspace, appTeamspaceKey(place), teamspaceID, "", "", ""); err != nil {
			return "", err
		}
	}
	if root == "" {
		answer, err := session.native("POST", "/pages", input)
		if err != nil {
			return "", err
		}
		page, _ := answer["page"].(map[string]any)
		if root, _ = page["id"].(string); root == "" {
			return "", errors.New("the app's root page wasn't made")
		}
	}
	return root, recordAppData(app, install, workspace, appRootKey(place), root, "", "", "")
}

// catchUpAppDataPlace makes a place a new version first puts data in, as
// the first making makes it, and lets the workspace's people into it.
func catchUpAppDataPlace(app core.App, session appDataSession, install storedAppInstall, manifest appManifest,
	workspace storedAppWorkspace, place string) (string, error) {
	rows, err := loadAppDataRows(app, install.ID, workspace.TenancyKey)
	if err != nil {
		return "", err
	}
	made := make(map[string]appDataRow, len(rows))
	for _, row := range rows {
		made[row.Key] = row
	}
	root, err := makeAppDataPlace(app, session, install, manifest, workspace, made, place)
	if err != nil {
		return "", err
	}
	return root, joinAppWorkspaceMembers(app, workspace)
}

// joinAppWorkspaceMembers makes the people already in the app's workspace
// members of each of its teamspaces.
func joinAppWorkspaceMembers(app core.App, workspace storedAppWorkspace) error {
	members := []string{}
	if err := app.DB().NewQuery(`SELECT [[user_id]] FROM {{leafen_workspace_memberships}}
		WHERE [[workspace_id]] = {:workspace} AND [[role]] = 'member' AND [[user_id]] != {:account}`).
		Bind(dbx.Params{"workspace": workspace.WorkspaceID, "account": workspace.AccountID}).Column(&members); err != nil {
		return err
	}
	return joinAppTeamspaces(app, workspace, members...)
}
