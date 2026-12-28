package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// workspaceColleaguesSQL is the people a share window offers beyond the
// workspace's own — as guests unless the organization holds them — once
// their name is typed: those the reader
// works with in another workspace on this server (accountColleaguesSQL) who
// aren't in this one, with or without an address — an account made by a
// name invitation has none to share with (2026-12-02: "Dorothea" found only
// "Dorothea@gmail.com"). A guest of the workspace is offered as the guest
// they are (workspaceGuestsSQL); an app's account and an account that can't
// sign in aren't offered.
//
// A read takes as many of them as its window holds (workspaceColleagueWindowSQL):
// gathered whole, every share window's first read listed all the people of
// the reader's other workspaces, however large, to offer a hundred
// (2026-12-14).
func workspaceColleaguesSQL(app core.App, peopleFilter string) string {
	return `SELECT 'user', [[user]].[[id]],
			` + principalLabelSQL + `,
			` + principalEmailSQL + `, 0,
			` + outsideWorkspaceOrganizationSQL + `, 1
		FROM {{users}} [[user]]
		JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]]={:workspaceId}
		WHERE {:includeGuests}=1 AND [[user]].[[id]] IN (` + workspaceColleagueWindowSQL(app, peopleFilter) + `)`
}

// outsideWorkspaceOrganizationSQL is whether sharing with the account aliased
// [[user]] brings a guest into the organization of the one aliased
// [[workspace]]: it holds them neither as a member nor in any other part.
const outsideWorkspaceOrganizationSQL = `NOT EXISTS (SELECT 1 FROM {{leafen_organization_memberships}} [[organization_member]]
				WHERE [[organization_member]].[[organization]]=[[workspace]].[[organization]] AND [[organization_member]].[[user]]=[[user]].[[id]]
					AND [[organization_member]].[[status]]='active' AND [[organization_member]].[[role]]!='guest')`

// workspaceColleagueWindowSQL selects, as value, the reader's colleagues a
// window of the directory may offer, past userAfter: of each of their other
// workspaces (accountWorkspacesSQL), the first of its members the window holds
// (limit), in its members' own order, and of its owner, those offered
// (colleagueOfferedSQL). The window's first of them all is among them.
func workspaceColleagueWindowSQL(app core.App, peopleFilter string) string {
	offered := colleagueOfferedSQL(peopleFilter)
	return `SELECT [[next]].[[value]] FROM (` + accountWorkspacesSQL(app, "{:readerId}", "{:workspaceId}") + `) [[place]],
			json_each((SELECT json_group_array([[first]].[[id]]) FROM (
				SELECT [[user]].[[id]] FROM {{leafen_workspace_memberships}} [[theirs]]
				JOIN {{users}} [[user]] ON [[user]].[[id]]=[[theirs]].[[user_id]]
				WHERE [[theirs]].[[workspace_id]]=[[place]].[[id]] AND [[theirs]].[[role]]='member' AND [[theirs]].[[user_id]]>{:userAfter}
					AND ` + offered + `
				ORDER BY [[theirs]].[[user_id]] LIMIT {:limit}) [[first]])) [[next]]
		UNION
		SELECT [[user]].[[id]] FROM {{leafen_workspaces}} [[shared]]
		JOIN {{users}} [[user]] ON [[user]].[[id]]=` + workspacePermissionOwnerSQL(app, "[[shared]]") + `
		WHERE [[shared]].[[id]] IN (` + accountWorkspacesSQL(app, "{:readerId}", "{:workspaceId}") + `)
			AND [[user]].[[id]]>{:userAfter} AND ` + offered
}

// colleagueOfferedSQL is whether the account aliased [[user]] is a colleague
// a share window of the workspace bound as workspaceId offers its reader:
// not the workspace's owner or member, nor its guest
// (workspaceGuestAccountSQL, asked of each one), and one it may offer at all
// (accountOfferedSQL).
func colleagueOfferedSQL(peopleFilter string) string {
	return `[[user]].[[id]]!=(SELECT [[here]].[[workspace_owner]] FROM {{leafen_workspaces}} [[here]] WHERE [[here]].[[id]]={:workspaceId})
			AND NOT EXISTS (SELECT 1 FROM {{leafen_workspace_memberships}} [[member]]
				WHERE [[member]].[[workspace_id]]={:workspaceId} AND [[member]].[[user_id]]=[[user]].[[id]])
			AND NOT ` + workspaceGuestAccountSQL("[[user]].[[id]]") + `
			AND ` + accountOfferedSQL(peopleFilter)
}

// accountOfferedSQL is whether the account aliased [[user]] may be offered to
// the reader bound as readerId at all: not themselves, nor an app's account,
// and able to sign in.
func accountOfferedSQL(peopleFilter string) string {
	return `[[user]].[[id]]!={:readerId}
			AND NOT EXISTS (SELECT 1 FROM {{leafen_integration_accounts}} [[app_account]] WHERE [[app_account]].[[user_id]]=[[user]].[[id]])
			AND EXISTS (SELECT 1 FROM {{leafen_administrator_account_states}} [[account]]
				WHERE [[account]].[[user_id]]=[[user]].[[id]] AND [[account]].[[status]]={:activeAccount})` + peopleFilter
}
