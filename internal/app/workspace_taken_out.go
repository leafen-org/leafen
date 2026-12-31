package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Someone taken out of a workspace or a private teamspace, or off a page,
// stays out until someone there lets them in again. An invitation link lets
// in whoever holds it, and the one taken out holds the ones made before:
// opened again, one gave back what had just been taken away, and nobody was
// told. So a link gives nothing to an account another took out after the link
// was made — not even once they are let in again, as what they are let into
// then is what they were meant to have. The link stays on for everyone else;
// who was taken out asks for access instead, and a link made after, an
// invitation or a request approved lets them in as any other person's.
//
// It is each taking out, not each account, that a link is measured against: a
// person let in again and taken out once more is out as of the later one.
// Whoever left by themselves was put out by nobody, and comes back by the link
// they have.

// takenOutOfWorkspaceSQL finds the times another took an account out of a
// workspace after {:since}: what the workspace keeps of who left it
// (workspace_left_members.go), and its log, which also knows those taken out
// before the workspace kept its guests' leaving, and an invitation taken away
// at an address of theirs before they had an account.
var takenOutOfWorkspaceSQL = `SELECT 1 FROM {{leafen_workspace_left_members}}
		WHERE [[workspace_id]] = {:workspace} AND [[user_id]] = {:user} AND [[way]] = '` + workspaceLeftRemoved + `' AND [[left_at]] >= {:since}
	UNION ALL SELECT 1 FROM {{leafen_organization_audit_events}}
		WHERE [[subject_type]] IN ('user', 'workspace_member') AND [[subject_id]] = {:user} AND [[created]] >= {:since}
			AND +[[workspace_id]] = {:workspace} AND [[actor_id]] != {:user}
			AND [[action]] IN ('workspace_guest.remove', 'workspace_member.remove', 'workspace_member.remove_by_managing_organization')
	UNION ALL SELECT 1 FROM {{leafen_organization_audit_events}}
		WHERE [[subject_type]] = 'email' AND ` + addressHeldSQL("[[subject_id]]", "{:user}") + ` AND [[created]] >= {:since}
			AND +[[workspace_id]] = {:workspace} AND [[actor_id]] != {:user} AND [[action]] = 'workspace_guest.remove'`

// takenOutOfWorkspaceSince says whether another took the account out of the
// workspace at since or after, and hasn't made it a member since: a member is
// let in by whoever added them.
func takenOutOfWorkspaceSince(app core.App, workspaceID, userID string, since int64) (bool, error) {
	if role, err := workspaceRoleOf(app, userID, workspaceID); err != nil || role != "" {
		return false, err
	}
	out := false
	err := app.DB().NewQuery(`SELECT EXISTS (` + takenOutOfWorkspaceSQL + `)`).
		Bind(dbx.Params{"workspace": workspaceID, "user": userID, "since": since}).Row(&out)
	return out, err
}

// wentWithCompanyGroupSQL says that the line [[went]] of a company group's
// changes is {:user} leaving its list, or the group going while they were on it.
const wentWithCompanyGroupSQL = `([[went]].[[change]] = '` + companyGroupLeft + `' AND [[went]].[[user_id]] = {:user}
				OR [[went]].[[change]] = '` + companyGroupDeleted + `' AND (SELECT [[last]].[[change]] FROM {{leafen_company_group_changes}} [[last]]
					WHERE [[last]].[[group_id]] = [[went]].[[group_id]] AND [[last]].[[user_id]] = {:user} AND [[last]].[[id]] < [[went]].[[id]]
					ORDER BY [[last]].[[id]] DESC LIMIT 1) = '` + companyGroupJoined + `')`

// takenOutOfTeamspaceSQL finds the times another took an account out of a
// teamspace after {:since}, by name or with a group it is in: what the
// account's row there keeps (taken_out_at), which stays once it is out or in
// again; the lines of a company group in the teamspace, which keep who left
// its list, and that it went, when (company_group_changes.go); and the
// workspace's log up to {:kept}, when the row began to keep it. One taken out
// of the workspace was taken out of its teamspaces with it.
var takenOutOfTeamspaceSQL = `SELECT 1 FROM {{leafen_teamspace_members}}
		WHERE [[teamspace_id]] = {:teamspace} AND [[principal_type]] = 'user' AND [[principal_id]] = {:user} AND [[taken_out_at]] >= {:since}
	UNION ALL SELECT 1 FROM {{leafen_teamspace_members}} [[held]]
		JOIN {{leafen_company_group_changes}} [[went]] ON [[went]].[[group_id]] = [[held]].[[principal_id]]
		WHERE [[held]].[[teamspace_id]] = {:teamspace} AND [[held]].[[principal_type]] = 'group' AND [[held]].[[created_at]] <= [[went]].[[created_at]]
			AND ([[held]].[[deleted_at]] = 0 OR [[held]].[[deleted_at]] >= [[went]].[[created_at]])
			AND [[went]].[[created_at]] >= {:since} AND ` + wentWithCompanyGroupSQL + `
	UNION ALL SELECT 1 FROM {{leafen_organization_audit_events}} [[event]]
		WHERE [[event]].[[subject_type]] = 'teamspace' AND [[event]].[[subject_id]] = {:teamspace} AND [[event]].[[created]] >= {:since} AND [[event]].[[created]] < {:kept}
			AND [[event]].[[action]] = 'teamspace.` + teamspaceActionRemoveMember + `' AND [[event]].[[actor_id]] != {:user}
			AND (json_extract([[event]].[[metadata_json]], '$.principalType') = 'user'
					AND json_extract([[event]].[[metadata_json]], '$.principalId') = {:user}
				OR json_extract([[event]].[[metadata_json]], '$.principalType') = 'group' AND EXISTS (SELECT 1 FROM (
						` + workspaceGroupSeatsSQL("{:workspace}", func(_, user string) string { return user + " = {:user}" }) + `) [[seat]]
					WHERE [[seat]].[[group_id]] = json_extract([[event]].[[metadata_json]], '$.principalId') AND [[seat]].[[created_at]] <= [[event]].[[created]]))
	UNION ALL SELECT 1 FROM {{leafen_teamspace_members}} [[held]]
		JOIN {{leafen_organization_audit_events}} [[event]] ON [[event]].[[subject_type]] = 'permission_group' AND [[event]].[[subject_id]] = [[held]].[[principal_id]]
		WHERE [[held]].[[teamspace_id]] = {:teamspace} AND [[held]].[[principal_type]] = 'group' AND [[held]].[[created_at]] <= [[event]].[[created]]
			AND ([[held]].[[deleted_at]] = 0 OR [[held]].[[deleted_at]] >= [[event]].[[created]])
			AND [[event]].[[created]] >= {:since} AND [[event]].[[created]] < {:kept} AND [[event]].[[actor_id]] != {:user}
			AND [[event]].[[action]] = 'workspace.permission_group.member_remove' AND json_extract([[event]].[[metadata_json]], '$.memberId') = {:user}
	UNION ALL ` + takenOutOfWorkspaceSQL

// noteTakenOutWithGroups keeps, of people another takes out of groups of the
// workspace, that they are taken out of the teamspaces those groups are in:
// on a row of their own there, as one taken out by name has it, since the
// group's tells nothing once they aren't in it. Run before the groups' seats,
// or their place in teamspaceID ("" for every one they are in), go. groups or
// people nil is all of them. Whoever stays in a teamspace by name keeps their
// row as it is.
func noteTakenOutWithGroups(txApp core.App, workspaceID, teamspaceID, actorID string, groups, people []string, now int64) error {
	encodedGroups, err := json.Marshal(groups)
	if err != nil {
		return err
	}
	encodedPeople, err := json.Marshal(people)
	if err != nil {
		return err
	}
	_, err = txApp.DB().NewQuery(`
		INSERT INTO {{leafen_teamspace_members}}
			([[id]],[[workspace_id]],[[teamspace_id]],[[principal_type]],[[principal_id]],[[workspace_member_id]],
			 [[role]],[[revision]],[[deleted_at]],[[created_by]],[[created_at]],[[updated_at]],[[taken_out_at]])
		SELECT substr(lower(hex(randomblob(8))),1,15),{:workspace},[[held]].[[teamspace_id]],'user',[[seat]].[[user_id]],[[seat]].[[user_id]],
			'` + teamspaceMemberRoleMember + `',1,{:now},{:actor},{:now},{:now},{:now}
		FROM {{leafen_teamspace_members}} [[held]]
		JOIN (` + workspaceGroupSeatsSQL("{:workspace}", func(group, user string) string {
		return group + ` IN (SELECT [[principal_id]] FROM {{leafen_teamspace_members}}
					WHERE [[workspace_id]] = {:workspace} AND [[principal_type]] = 'group' AND [[deleted_at]] = 0)
				AND ({:groups} = 'null' OR ` + group + ` IN (SELECT [[value]] FROM json_each({:groups})))
				AND ({:people} = 'null' OR ` + user + ` IN (SELECT [[value]] FROM json_each({:people})))`
	}) + `) [[seat]] ON [[seat]].[[group_id]] = [[held]].[[principal_id]]
		WHERE [[held]].[[workspace_id]] = {:workspace} AND [[held]].[[principal_type]] = 'group' AND [[held]].[[deleted_at]] = 0
			AND ({:teamspace} = '' OR [[held]].[[teamspace_id]] = {:teamspace}) AND [[seat]].[[user_id]] != {:actor}
		GROUP BY [[held]].[[teamspace_id]], [[seat]].[[user_id]]
		ON CONFLICT ([[teamspace_id]],[[principal_type]],[[principal_id]]) DO UPDATE SET [[taken_out_at]] = excluded.[[taken_out_at]]
			WHERE [[deleted_at]] != 0
	`).Bind(dbx.Params{"workspace": workspaceID, "teamspace": teamspaceID, "actor": actorID, "now": now,
		"groups": string(encodedGroups), "people": string(encodedPeople)}).Execute()
	return err
}

// teamspaceLinkAsks says whether a teamspace's invite link made at since lets
// the account ask to join rather than in: into a private teamspace another
// took it out of after that. An open one it joins without a link, and a
// closed one lets in whoever has its link, as before.
func teamspaceLinkAsks(
	app core.App, teamspace storedTeamspace, decision teamspaceAccessDecisionWire, userID string, since int64,
) (bool, error) {
	if teamspace.Access != teamspaceAccessPrivate || teamspace.ArchivedAt != 0 || decision.Joined || decision.CanJoin {
		return false, nil
	}
	return takenOutOfTeamspaceSince(app, teamspace.WorkspaceID, teamspace.ID, userID, since)
}

// takenOutOfTeamspaceSince says whether another took the account out of the
// teamspace, or out of its workspace, at since or after.
func takenOutOfTeamspaceSince(app core.App, workspaceID, teamspaceID, userID string, since int64) (bool, error) {
	kept, _, err := productMigrationAppliedAt(app, nativeTeamspaceTakenOutVersion)
	if err != nil {
		return false, err
	}
	out := false
	err = app.DB().NewQuery(`SELECT EXISTS (` + takenOutOfTeamspaceSQL + `)`).Bind(dbx.Params{
		"teamspace": teamspaceID, "workspace": workspaceID, "user": userID, "since": since, "kept": kept.UnixMilli(),
	}).Row(&out)
	return out, err
}

// takenOffPageSince says whether another took the account's share of the page
// away, or of a page above it whose shares reach it, or lowered it below what
// role gives, at since or after: the share window's word on that person there
// is later than a link's made before it.
func takenOffPageSince(app core.App, pageID, userID, role string, since int64) (bool, error) {
	page, err := app.FindRecordById(pagesCollection, pageID)
	if err != nil {
		return false, err
	}
	pages, err := loadPageAccessAncestorIDs(app, page.GetString("workspace"), pageID)
	if err != nil {
		return false, err
	}
	encoded, err := json.Marshal(pages)
	if err != nil {
		return false, err
	}
	off := false
	err = app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_public_mutation_effects}} [[change]]
		WHERE [[change]].[[page_id]] IN (SELECT [[value]] FROM json_each({:pages})) AND [[change]].[[kind]] = '` + publicMutationEffectAudit + `'
			AND [[change]].[[created_at]] >= {:since} AND json_extract([[change]].[[payload_json]], '$.actorId') != {:user}
			AND (json_extract([[change]].[[payload_json]], '$.auditShare.userId') = {:user}
				OR json_extract([[change]].[[payload_json]], '$.auditShare.principalType') = '` + publicMutationPrincipalEmail + `'
					AND ` + addressHeldSQL(`json_extract([[change]].[[payload_json]], '$.auditShare.principalId')`, "{:user}") + `)
			AND ` + pageShareRoleRankSQL(`json_extract([[change]].[[payload_json]], '$.auditShare.to')`) + ` < MIN({:rank},
				` + pageShareRoleRankSQL(`json_extract([[change]].[[payload_json]], '$.auditShare.from')`) + `))`).
		Bind(dbx.Params{"pages": string(encoded), "since": since, "user": userID, "rank": shareRoleRank(role)}).Row(&off)
	return off, err
}

// noteTakenOutOfOrganization keeps, of someone taken out of an organization,
// that they were taken out of every workspace of it, those they were a guest
// of or never came into among them: a link into one of them would bring them
// back. Those they were a member of have it already, from the write that took
// their membership.
func noteTakenOutOfOrganization(txApp core.App, organizationID, userID string) error {
	workspaces := []string{}
	if err := txApp.DB().NewQuery(`SELECT [[workspace]].[[id]] FROM {{leafen_workspaces}} [[workspace]]
		WHERE [[workspace]].[[organization]] = {:organization} AND [[workspace]].[[deletion_job_id]] = ''
			AND NOT EXISTS (SELECT 1 FROM {{leafen_workspace_memberships}} [[still]]
				WHERE [[still]].[[workspace_id]] = [[workspace]].[[id]] AND [[still]].[[user_id]] = {:user})
		ORDER BY 1`).Bind(dbx.Params{"organization": organizationID, "user": userID}).Column(&workspaces); err != nil {
		return err
	}
	for _, workspaceID := range workspaces {
		if err := noteWorkspaceLeaving(txApp, workspaceID, workspaceLeftRemoved, []string{userID}); err != nil {
			return err
		}
	}
	return nil
}
