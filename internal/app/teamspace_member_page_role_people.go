package app

import (
	"context"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// storedTeamspaceRolePerson is a teamspace member with a role of their own on
// its pages (teamspace_member_page_roles.go), named as a share window names
// a share's person or group.
type storedTeamspaceRolePerson struct {
	PrincipalType  string `db:"principal_type"`
	PrincipalID    string `db:"principal_id"`
	PrincipalLabel string `db:"principal_label"`
	PrincipalEmail string `db:"principal_email"`
	PrincipalUser  string `db:"principal_user_id"`
	Guest          bool   `db:"principal_guest"`
	Restricted     bool   `db:"principal_restricted"`
	PageRole       string `db:"page_role"`
	// Total counts every member the read asks for, and TopRank and LowRank
	// rank the highest and lowest of their roles (pageShareRoleRank), past the
	// window read as well.
	Total   int `db:"total"`
	TopRank int `db:"top_rank"`
	LowRank int `db:"low_rank"`
	// Where the member stands in the order read, for the next window's cursor.
	CreatedAt int64  `db:"created_at"`
	MemberID  string `db:"member_id"`
}

// teamspaceRolePeopleRead asks for a window of a teamspace's members with a
// role of their own: those with Role alone where it is given, after the
// member at (AfterAt, AfterID) where those are given, Limit of them.
type teamspaceRolePeopleRead struct {
	Role    string
	AfterAt int64
	AfterID string
	Limit   int
}

// teamspaceRoleRankSQL ranks a member's own page role as pageShareRoleRank does.
const teamspaceRoleRankSQL = `CASE [[permission]].[[page_role]] WHEN 'view' THEN 1 WHEN 'comment' THEN 2 WHEN 'edit' THEN 3 WHEN 'full_access' THEN 4 ELSE 0 END`

// loadTeamspaceRolePeople reads, in the order they were added, a window of a
// teamspace's members with a role of their own on its pages, choosing those
// with a role in the database and counting them all (Total, TopRank), so a
// list cut at its window still counts — and can read on to — the rest
// (2026-12-02: the full-access tip, the share window's group and its role
// read only the first window, and passed over everyone after it).
func loadTeamspaceRolePeople(ctx context.Context, app core.App, workspaceID, teamspaceID string, read teamspaceRolePeopleRead) ([]storedTeamspaceRolePerson, error) {
	people := []storedTeamspaceRolePerson{}
	err := app.DB().NewQuery(`
		SELECT * FROM (
			SELECT [[permission]].[[principal_type]],[[permission]].[[principal_id]],` + publicMutationPrincipalColumnsSQL + `,
				[[permission]].[[page_role]], COUNT(*) OVER () AS [[total]], MAX(` + teamspaceRoleRankSQL + `) OVER () AS [[top_rank]],
				MIN(` + teamspaceRoleRankSQL + `) OVER () AS [[low_rank]],
				[[permission]].[[created_at]], [[permission]].[[id]] AS [[member_id]]
			FROM {{leafen_teamspace_members}} [[permission]]
			` + publicMutationPrincipalJoinsSQL + `
			WHERE [[permission]].[[workspace_id]]={:workspaceId} AND [[permission]].[[teamspace_id]]={:teamspaceId}
				AND [[permission]].[[deleted_at]]=0 AND [[permission]].[[role]]='member' AND [[permission]].[[page_role]]!=''
				AND ({:role}='' OR [[permission]].[[page_role]]={:role})
		) [[windowed]]
		WHERE ([[windowed]].[[created_at]], [[windowed]].[[member_id]]) > ({:afterAt}, {:afterId})
		ORDER BY [[windowed]].[[created_at]],[[windowed]].[[member_id]]
		LIMIT {:limit}
	`).WithContext(ctx).Bind(dbx.Params{
		"workspaceId": workspaceID, "teamspaceId": teamspaceID, "role": read.Role,
		"afterAt": read.AfterAt, "afterId": read.AfterID, "limit": read.Limit,
	}).All(&people)
	return people, err
}
