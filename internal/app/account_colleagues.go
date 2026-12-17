package app

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// accountColleaguesSQL selects, as user_id, the accounts the person in
// actorExpression works with on this server: the owner and the members of
// every workspace the person owns or is a member of (accountWorkspacesSQL).
// These are the people they see in those workspaces' People anyway, whom
// they find by name to add as members (workspace_member_candidates.go) and
// to share a page with as guests (public_mutation.go), with or without an
// address; a share window offers them a window at a time
// (workspaceColleaguesSQL). The person themselves is among them; each place
// leaves them out.
func accountColleaguesSQL(app core.App, actorExpression string) string {
	owner := workspacePermissionOwnerSQL(app, "[[shared]]")
	shared := accountWorkspacesSQL(app, actorExpression, "''")
	return `SELECT ` + owner + ` AS [[user_id]] FROM {{leafen_workspaces}} [[shared]] WHERE [[shared]].[[id]] IN (` + shared + `)
		UNION SELECT [[theirs]].[[user_id]] FROM {{leafen_workspace_memberships}} [[theirs]]
			WHERE [[theirs]].[[role]] = 'member' AND [[theirs]].[[workspace_id]] IN (` + shared + `)`
}

// accountWorkspacesSQL selects, as id, the workspaces the person in
// actorExpression owns or is a member of, but the one in workspaceExpression
// (an empty string for none): not one being deleted, nor one where they are
// themselves restricted, who sees there only the people of the places they
// are in.
func accountWorkspacesSQL(app core.App, actorExpression, workspaceExpression string) string {
	owner := workspacePermissionOwnerSQL(app, "[[shared]]")
	return `SELECT [[shared]].[[id]] FROM {{leafen_workspaces}} [[shared]] WHERE [[shared]].[[deletion_job_id]] = ''
			AND [[shared]].[[id]] != ` + workspaceExpression + `
			AND (` + owner + ` = ` + actorExpression + ` OR EXISTS (SELECT 1 FROM {{leafen_workspace_memberships}} [[mine]]
				WHERE [[mine]].[[workspace_id]] = [[shared]].[[id]] AND [[mine]].[[user_id]] = ` + actorExpression + `
					AND [[mine]].[[role]] = 'member' AND NOT ` + workspaceRestrictedMemberSQL("[[shared]].[[id]]", actorExpression) + `))`
}
