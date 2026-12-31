package app

import (
	"context"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A workspace's groups are the ones its owners make
// (leafen_workspace_permission_groups) and the company's
// (leafen_company_groups, account.Checks.CompanyGroupsAmong): a company
// group is there of itself once one of the workspace's people is on it, with
// no one turning it on, and pages, teamspaces, databases and property rules
// take it as they take one made there.
//
// The company's groups are the server's, and a server may hold several
// companies. So a workspace has only those with its own people on them, and
// of their people only its own: a group of another company's people alone
// isn't there, by name, by ID or by how many are in it, and someone on a
// group who isn't in the workspace gets nothing by what was shared with the
// group there. Whoever leaves the workspace or the group, or whose place on
// it runs out (company_group_members_now.go), is out of it at once: nothing
// here is copied, so there is no list to keep in step.
//
// Every read of who is in a group, which groups there are and what one is
// called goes through this file. What changes a group stays with the table
// that keeps it: a workspace's own with its owners
// (workspace_permission_group_detail.go), the company's with its directory
// or the server's administrators (organization/company_groups.go).

// Where a workspace's group is kept, as its list says it.
const (
	workspaceGroupSourceWorkspace = "workspace"
	workspaceGroupSourceCompany   = "company"
)

// errWorkspaceGroupCompanyKept refuses a workspace's change to a group the
// company keeps.
var errWorkspaceGroupCompanyKept = errors.New("workspace group kept by the company")

// workspacePersonSQL is true when the person the second expression names is
// one of the people of the workspace the first names: its owner or a member,
// a restricted one too, as a group made there takes them.
func workspacePersonSQL(workspace, user string) string {
	return `(EXISTS (SELECT 1 FROM {{leafen_workspace_memberships}} [[place_member]]
			WHERE [[place_member]].[[workspace_id]] = ` + workspace + ` AND [[place_member]].[[user_id]] = ` + user + `)
		OR EXISTS (SELECT 1 FROM {{leafen_workspaces}} [[place_owned]]
			WHERE [[place_owned]].[[id]] = ` + workspace + ` AND [[place_owned]].[[workspace_owner]] = ` + user + `))`
}

// workspaceGroupPeopleOfSQL selects the people of the workspace an expression
// names, as workspacePersonSQL has them: user_id, its members' by the
// workspace's index of them and its owner. A read of the company's seats in a
// workspace starts from them, by the seats' index of who is on them, so it
// reads as many as the workspace's people have and not the company's: a
// company group reaches no one else there, and a server may hold many
// companies, each with its many groups.
func workspaceGroupPeopleOfSQL(workspace string) string {
	return `SELECT [[place_person]].[[user_id]] AS [[user_id]] FROM {{leafen_workspace_memberships}} [[place_person]]
			WHERE [[place_person]].[[workspace_id]] = ` + workspace + `
		UNION SELECT [[place_head]].[[workspace_owner]] FROM {{leafen_workspaces}} [[place_head]] WHERE [[place_head]].[[id]] = ` + workspace
}

// workspaceCompanyGroupsSQL selects the IDs of the company's groups in the
// workspace an expression names: those with its people on them now.
func workspaceCompanyGroupsSQL(workspace string) string {
	return `SELECT [[here_seat]].[[group_id]] FROM (` + workspaceGroupPeopleOfSQL(workspace) + `) [[here_person]]
		CROSS JOIN {{leafen_company_group_members}} [[here_seat]] ON [[here_seat]].[[user_id]] = [[here_person]].[[user_id]]
		CROSS JOIN {{leafen_company_groups}} [[here_group]] ON [[here_group]].[[id]] = [[here_seat]].[[group_id]]
			AND [[here_group]].[[deleted_at]] = 0 AND ` + companyGroupMemberNowSQL(`[[here_seat]]`, `[[here_group]]`)
}

// workspaceOwnGroupPeopleJoin and workspaceCompanyGroupPeopleJoin join, as
// the alias, the people of the group an expression names, in the workspace
// another names: one of the workspace's own groups, one of the company's.
func workspaceOwnGroupPeopleJoin(workspace, group, alias string) string {
	return ` JOIN {{leafen_workspace_permission_groups}} [[` + alias + `_group]] ON [[` + alias + `_group]].[[id]] = ` + group + `
			AND [[` + alias + `_group]].[[workspace_id]] = ` + workspace + ` AND [[` + alias + `_group]].[[deleted_at]] IS NULL
		JOIN {{leafen_workspace_permission_group_members}} [[` + alias + `]] ON [[` + alias + `]].[[group_id]] = [[` + alias + `_group]].[[id]] `
}

func workspaceCompanyGroupPeopleJoin(workspace, group, alias string) string {
	return ` JOIN {{leafen_company_groups}} [[` + alias + `_group]] ON [[` + alias + `_group]].[[id]] = ` + group + `
			AND [[` + alias + `_group]].[[deleted_at]] = 0
		JOIN {{leafen_company_group_members}} [[` + alias + `]] ON [[` + alias + `]].[[group_id]] = [[` + alias + `_group]].[[id]]
			AND ` + companyGroupMemberNowSQL(`[[`+alias+`]]`, `[[`+alias+`_group]]`) + `
			AND ` + workspacePersonSQL(workspace, `[[`+alias+`]].[[user_id]]`) + ` `
}

// overWorkspaceGroupPeople is a query from rows that name groups — a
// teamspace's members, a page's shares — to the people of those groups,
// whichever keeps the group: the arm once with each of the joins that give
// them as the alias (its user_id), the two put together, a row once.
func overWorkspaceGroupPeople(workspace, group, alias string, arm func(people string) string) string {
	return arm(workspaceOwnGroupPeopleJoin(workspace, group, alias)) + `
		UNION
		` + arm(workspaceCompanyGroupPeopleJoin(workspace, group, alias))
}

// workspaceGroupSeatsSQL selects who is in the groups of the workspace an
// expression names, a row each: group_id, user_id, role ("owner" or
// "member"; a company group has no owners in a workspace) and created_at,
// when they came in. It keeps the seats the condition narrow makes of a
// seat's group and person does; a workspace's own are found by the one or
// the other it names, the company's by it or else from the workspace's
// people (workspaceGroupPeopleOfSQL). The workspace is the request's, the
// same for every row: a read for a workspace each row names is
// workspaceGroupsOfSQL.
func workspaceGroupSeatsSQL(workspace string, narrow func(group, user string) string) string {
	return workspaceGroupSeatsAmongSQL(workspace, narrow, `[[company_seat]].[[user_id]]`)
}

// workspaceGroupSeatsAmongSQL is workspaceGroupSeatsSQL with the company's
// seats kept to the workspace's people by the expression of a seat's person
// given: the column itself, so the people may be what finds the seats, or
// the column read after the row is found (+), so a group named finds them.
func workspaceGroupSeatsAmongSQL(workspace string, narrow func(group, user string) string, seated string) string {
	return `SELECT [[own_seat]].[[group_id]] AS [[group_id]], [[own_seat]].[[user_id]] AS [[user_id]],
			[[own_seat]].[[role]] AS [[role]], [[own_seat]].[[created_at]] AS [[created_at]]
		FROM {{leafen_workspace_permission_group_members}} [[own_seat]]
		JOIN {{leafen_workspace_permission_groups}} [[own_group]] ON [[own_group]].[[id]] = [[own_seat]].[[group_id]]
		WHERE ` + narrow(`[[own_seat]].[[group_id]]`, `[[own_seat]].[[user_id]]`) + `
			AND [[own_group]].[[workspace_id]] = ` + workspace + ` AND [[own_group]].[[deleted_at]] IS NULL
		UNION ALL
		SELECT [[company_seat]].[[group_id]], [[company_seat]].[[user_id]], 'member', [[company_seat]].[[created_at]]
		FROM {{leafen_company_group_members}} [[company_seat]]
		JOIN {{leafen_company_groups}} [[company_group]] ON [[company_group]].[[id]] = [[company_seat]].[[group_id]]
			AND [[company_group]].[[deleted_at]] = 0 AND ` + companyGroupMemberNowSQL(`[[company_seat]]`, `[[company_group]]`) + `
		WHERE ` + narrow(`[[company_seat]].[[group_id]]`, `[[company_seat]].[[user_id]]`) + `
			AND ` + seated + ` IN (` + workspaceGroupPeopleOfSQL(workspace) + `)`
}

// workspaceGroupsOfSQL selects the IDs of the groups of the workspace the
// first expression names that the person the second names is in: from the
// person's seats, the workspace asked of them alone, so it may be one each
// row of a read names.
func workspaceGroupsOfSQL(workspace, user string) string {
	return `SELECT [[their_own]].[[group_id]] FROM {{leafen_workspace_permission_group_members}} [[their_own]]
			JOIN {{leafen_workspace_permission_groups}} [[their_own_group]] ON [[their_own_group]].[[id]] = [[their_own]].[[group_id]]
			WHERE [[their_own]].[[user_id]] = ` + user + ` AND [[their_own_group]].[[workspace_id]] = ` + workspace + `
				AND [[their_own_group]].[[deleted_at]] IS NULL
		UNION ALL
		SELECT [[their_seat]].[[group_id]] FROM {{leafen_company_group_members}} [[their_seat]]
			JOIN {{leafen_company_groups}} [[their_group]] ON [[their_group]].[[id]] = [[their_seat]].[[group_id]]
				AND [[their_group]].[[deleted_at]] = 0 AND ` + companyGroupMemberNowSQL(`[[their_seat]]`, `[[their_group]]`) + `
			WHERE [[their_seat]].[[user_id]] = ` + user + ` AND ` + workspacePersonSQL(workspace, user)
}

// personWorkspaceGroupsSQL selects every group, with its workspace, that the
// person an expression names is in, across the workspaces they are in:
// workspace_id, group_id and role.
func personWorkspaceGroupsSQL(user string) string {
	return `SELECT [[own_group]].[[workspace_id]] AS [[workspace_id]], [[own_seat]].[[group_id]] AS [[group_id]], [[own_seat]].[[role]] AS [[role]]
		FROM {{leafen_workspace_permission_group_members}} [[own_seat]]
		JOIN {{leafen_workspace_permission_groups}} [[own_group]] ON [[own_group]].[[id]] = [[own_seat]].[[group_id]]
			AND [[own_group]].[[deleted_at]] IS NULL
		WHERE [[own_seat]].[[user_id]] = ` + user + `
		UNION ALL
		SELECT [[place]].[[workspace_id]], [[company_seat]].[[group_id]], 'member'
		FROM {{leafen_company_group_members}} [[company_seat]]
		JOIN {{leafen_company_groups}} [[company_group]] ON [[company_group]].[[id]] = [[company_seat]].[[group_id]]
			AND [[company_group]].[[deleted_at]] = 0 AND ` + companyGroupMemberNowSQL(`[[company_seat]]`, `[[company_group]]`) + `
		CROSS JOIN (SELECT [[workspace_id]] FROM {{leafen_workspace_memberships}} WHERE [[user_id]] = ` + user + `
			UNION SELECT [[id]] FROM {{leafen_workspaces}} WHERE [[workspace_owner]] = ` + user + `) [[place]]
		WHERE [[company_seat]].[[user_id]] = ` + user
}

// workspaceGroupPeopleSQL selects the people, as workspaceGroupSeatsSQL
// does, of the group of the workspace another expression names: from the
// group's seats, each person kept when the workspace has them. A group's
// seats are as many as its people, fewer than the workspace's people may
// be, each asked of them as read once for the read.
func workspaceGroupPeopleSQL(workspace, group string) string {
	return workspaceGroupSeatsAmongSQL(workspace, func(seated, _ string) string { return seated + ` = ` + group },
		`+[[company_seat]].[[user_id]]`)
}

// workspaceGroupHeadcountsSQL selects, for each group of the workspace an
// expression names that has people there, group_id and how many (people):
// a list of all of them counts them in one read of the workspace's seats.
func workspaceGroupHeadcountsSQL(workspace string) string {
	return `SELECT [[counted]].[[group_id]] AS [[group_id]], COUNT(*) AS [[people]]
		FROM (` + workspaceGroupSeatsSQL(workspace, everyWorkspaceGroup) + `) [[counted]] GROUP BY [[counted]].[[group_id]]`
}

// workspaceCompanyGroupSQL is true of a company group the second expression
// names that is there in the workspace the first names: one of the
// workspace's people is on it.
func workspaceCompanyGroupSQL(workspace, group string) string {
	return `EXISTS (SELECT 1 FROM {{leafen_company_groups}} [[here_group]]
		JOIN {{leafen_company_group_members}} [[here_seat]] ON [[here_seat]].[[group_id]] = [[here_group]].[[id]]
			AND ` + companyGroupMemberNowSQL(`[[here_seat]]`, `[[here_group]]`) + `
		WHERE [[here_group]].[[id]] = ` + group + ` AND [[here_group]].[[deleted_at]] = 0
			AND ` + workspacePersonSQL(workspace, `[[here_seat]].[[user_id]]`) + `)`
}

// workspaceGroupSQL is true of a group the second expression names that the
// workspace the first names has, either kind.
func workspaceGroupSQL(workspace, group string) string {
	return `(EXISTS (SELECT 1 FROM {{leafen_workspace_permission_groups}} [[made_group]]
			WHERE [[made_group]].[[id]] = ` + group + ` AND [[made_group]].[[workspace_id]] = ` + workspace + `
				AND [[made_group]].[[deleted_at]] IS NULL)
		OR ` + workspaceCompanyGroupSQL(workspace, group) + `)`
}

// workspaceGroupNameSQL is what the group the second expression names is
// called in the workspace the first names (company_group_names.go), NULL for
// one it doesn't have.
func workspaceGroupNameSQL(workspace, group string) string {
	return `COALESCE((SELECT [[called_group]].[[name]] FROM {{leafen_workspace_permission_groups}} [[called_group]]
			WHERE [[called_group]].[[id]] = ` + group + ` AND [[called_group]].[[workspace_id]] = ` + workspace + `
				AND [[called_group]].[[deleted_at]] IS NULL),
		(SELECT ` + companyGroupCalledInWorkspaceSQL(`[[called_company]]`, workspace) + ` FROM {{leafen_company_groups}} [[called_company]]
			WHERE [[called_company]].[[id]] = ` + group + ` AND ` + workspaceCompanyGroupSQL(workspace, `[[called_company]].[[id]]`) + `))`
}

// workspaceGroupRowsSQL selects the groups of the workspace an expression
// names: id, name, icon, normalized_name, revision, created_at and source.
// Both kinds meet the condition narrow makes of a group's ID and own name. A
// company group has no icon, and its revision is when it last changed. The
// company's are among those of the workspace's people
// (workspaceGroupPeopleOfSQL), the workspace the request's.
func workspaceGroupRowsSQL(workspace string, narrow func(id, name string) string) string {
	return `SELECT [[listed_own]].[[id]] AS [[id]], [[listed_own]].[[name]] AS [[name]], [[listed_own]].[[icon]] AS [[icon]],
			[[listed_own]].[[normalized_name]] AS [[normalized_name]], [[listed_own]].[[revision]] AS [[revision]],
			[[listed_own]].[[created_at]] AS [[created_at]], '` + workspaceGroupSourceWorkspace + `' AS [[source]]
		FROM {{leafen_workspace_permission_groups}} [[listed_own]]
		WHERE [[listed_own]].[[workspace_id]] = ` + workspace + ` AND [[listed_own]].[[deleted_at]] IS NULL
			AND ` + narrow(`[[listed_own]].[[id]]`, `[[listed_own]].[[name]]`) + `
		UNION ALL
		SELECT [[listed_company]].[[id]], ` + companyGroupCalledInWorkspaceSQL(`[[listed_company]]`, workspace) + `, '', [[listed_company]].[[normalized_name]],
			MAX([[listed_company]].[[updated_at]], 1), [[listed_company]].[[created_at]], '` + workspaceGroupSourceCompany + `'
		FROM {{leafen_company_groups}} [[listed_company]]
		WHERE [[listed_company]].[[deleted_at]] = 0 AND ` + narrow(`[[listed_company]].[[id]]`, `[[listed_company]].[[display_name]]`) + `
			AND [[listed_company]].[[id]] IN (` + workspaceCompanyGroupsSQL(workspace) + `)`
}

// everyWorkspaceGroup is workspaceGroupRowsSQL's narrow for all of them.
func everyWorkspaceGroup(_, _ string) string { return `1` }

// workspaceGroupNamed is its narrow for the one group an expression names.
func workspaceGroupNamed(group string) func(id, name string) string {
	return func(id, _ string) string { return id + ` = ` + group }
}

// workspaceGroupKey is a group as a workspace has it: a company group is in
// each workspace of its people, one person in it here and not there.
type workspaceGroupKey struct{ WorkspaceID, GroupID string }

// loadPersonWorkspaceGroups reads every group a person is in, by workspace.
func loadPersonWorkspaceGroups(app core.App, userID string) (map[workspaceGroupKey]bool, error) {
	rows := []struct {
		WorkspaceID string `db:"workspace_id"`
		GroupID     string `db:"group_id"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[workspace_id]], [[group_id]] FROM (` + personWorkspaceGroupsSQL("{:userId}") + `)`).
		Bind(dbx.Params{"userId": userID}).All(&rows); err != nil {
		return nil, err
	}
	groups := make(map[workspaceGroupKey]bool, len(rows))
	for _, row := range rows {
		groups[workspaceGroupKey{row.WorkspaceID, row.GroupID}] = true
	}
	return groups, nil
}

// workspaceHasGroup is whether the workspace has the group, either kind.
func workspaceHasGroup(app core.App, workspaceID, groupID string) (has bool, err error) {
	err = app.DB().NewQuery(`SELECT ` + workspaceGroupSQL("{:workspaceId}", "{:groupId}")).
		Bind(dbx.Params{"workspaceId": workspaceID, "groupId": groupID}).Row(&has)
	return has, err
}

// workspaceGroupName is what the group is called in the workspace, "" for
// one it doesn't have.
func workspaceGroupName(app core.App, workspaceID, groupID string) (name string, err error) {
	err = app.DB().NewQuery(`SELECT COALESCE(` + workspaceGroupNameSQL("{:workspaceId}", "{:groupId}") + `, '')`).
		Bind(dbx.Params{"workspaceId": workspaceID, "groupId": groupID}).Row(&name)
	return name, err
}

// refuseTakenWorkspaceGroupName refuses a name another group of the
// workspace than exceptID has, a company group too: they are one list to
// the people who pick them. A name is compared as written, case and all. A
// company group that comes later with a name a group here has keeps it, as
// the company's name for it isn't the workspace's to refuse.
func refuseTakenWorkspaceGroupName(app core.App, workspaceID, name, exceptID string) error {
	var taken bool
	if err := app.DB().NewQuery(`SELECT EXISTS (` + workspaceGroupRowsSQL("{:workspaceId}", func(id, called string) string {
		return called + ` = {:name} AND ` + id + ` != {:exceptId}`
	}) + `)`).Bind(dbx.Params{"workspaceId": workspaceID, "name": name, "exceptId": exceptID}).Row(&taken); err != nil {
		return err
	}
	if taken {
		return errWorkspacePermissionGroupConflict
	}
	return nil
}

// admitShareGroup holds a new share with a group to the groups of the
// page's workspace, as a teamspace and a property rule are held to them: an
// ID of no group, or of a group only another company's people are on, was
// kept as a share that reached no one and showed its ID for a name.
func admitShareGroup(app core.App, authorization pageAuthorization, input publicMutationInput) error {
	if input.PrincipalType != publicMutationPrincipalGroup {
		return nil
	}
	has, err := workspaceHasGroup(app, authorization.Workspace.WorkspaceID, input.PrincipalID)
	if err != nil || has {
		return err
	}
	return publicMutationFieldRefused(publicMutationFieldPrincipalID,
		"principalId names no group of the page's workspace; its groups are listed at GET /workspaces/{workspaceId}/groups")
}

// workspaceGroupShown is what a group is offered with beside its name: how
// many of the workspace's people are in it, and whether the company keeps it.
type workspaceGroupShown struct {
	ID      string `db:"id"`
	Members int    `db:"members"`
	Source  string `db:"source"`
}

// showWorkspaceGroups reads that of the groups named, by ID.
func showWorkspaceGroups(ctx context.Context, app core.App, workspaceID string, groupIDs []string) (map[string]workspaceGroupShown, error) {
	shown := map[string]workspaceGroupShown{}
	if len(groupIDs) == 0 {
		return shown, nil
	}
	named, err := json.Marshal(groupIDs)
	if err != nil {
		return nil, err
	}
	rows := []workspaceGroupShown{}
	if err := app.DB().NewQuery(`SELECT [[group]].[[id]], [[group]].[[source]],
			(SELECT COUNT(*) FROM (` + workspaceGroupPeopleSQL("{:workspaceId}", "[[group]].[[id]]") + `)) AS [[members]]
		FROM (` + workspaceGroupRowsSQL("{:workspaceId}", func(id, _ string) string {
		return id + ` IN (SELECT [[value]] FROM json_each({:named}))`
	}) + `) [[group]]`).WithContext(ctx).Bind(dbx.Params{"workspaceId": workspaceID, "named": string(named)}).All(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		shown[row.ID] = row
	}
	return shown, nil
}
