package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

var errWorkspacePrincipalDirectoryInvalid = errors.New("invalid workspace principal directory cursor")

type storedWorkspacePrincipalOption struct {
	PrincipalType  string `db:"principal_type"`
	PrincipalID    string `db:"principal_id"`
	Label          string `db:"label"`
	Email          string `db:"email"`
	WorkspaceOwner bool   `db:"workspace_owner"` // shown as such beside their name
	Guest          bool   `db:"guest"`
	Colleague      bool   `db:"colleague"` // offered once their name is typed (workspaceColleaguesSQL)
}

type workspacePrincipalDirectoryAuthority struct {
	PermissionRevision int   `db:"permission_revision"`
	PersonRevision     int64 `db:"person_revision"`
	GroupRevision      int   `db:"group_revision"`
}

func splitWorkspacePrincipalDirectoryAfterID(id string) (
	includeGroups int, groupAfter, userAfter string, err error,
) {
	if id == "" {
		return 1, "", "", nil
	}
	typeAndID := strings.SplitN(id, ":", 2)
	if len(typeAndID) != 2 || typeAndID[1] == "" {
		return 0, "", "", errWorkspacePrincipalDirectoryInvalid
	}
	switch typeAndID[0] {
	case "group":
		return 1, typeAndID[1], "", nil
	case "user":
		return 0, "", typeAndID[1], nil
	default:
		return 0, "", "", errWorkspacePrincipalDirectoryInvalid
	}
}

func readWorkspacePrincipalDirectoryAuthority(
	ctx context.Context, app core.App, workspaceID string,
) (workspacePrincipalDirectoryAuthority, error) {
	authority := workspacePrincipalDirectoryAuthority{}
	err := app.DB().NewQuery(`
		SELECT COALESCE([[permission]].[[cursor]],0) AS [[permission_revision]],
			[[frontier]].[[person_revision]],[[groups]].[[revision]] AS [[group_revision]]
		FROM {{leafen_workspaces}} [[workspace]]
		JOIN {{leafen_form_option_frontiers}} [[frontier]]
			ON [[frontier]].[[workspace_id]]=[[workspace]].[[id]]
		JOIN {{leafen_workspace_permission_group_revisions}} [[groups]]
			ON [[groups]].[[workspace_id]]=[[workspace]].[[id]]
		LEFT JOIN {{leafen_workspace_permission_state}} [[permission]]
			ON [[permission]].[[workspace_id]]=[[workspace]].[[id]]
		WHERE [[workspace]].[[id]]={:workspaceId}
	`).WithContext(ctx).Bind(dbx.Params{"workspaceId": workspaceID}).One(&authority)
	return authority, err
}

// A restricted reader sees only the people they share a place with and no
// groups (restricted_member_people.go).
func loadWorkspacePrincipalOptions(
	ctx context.Context, app core.App, workspaceID, readerID, afterID string, limit int,
) ([]storedWorkspacePrincipalOption, error) {
	return loadWorkspacePrincipalDirectory(ctx, app, workspaceID, readerID, afterID, limit, false)
}

// principalLabelSQL and principalEmailSQL are a person's label and address
// as the directory shows them, of the account aliased [[user]]: a reader not
// shown the address (addressed, principalsAddressed) finds no one by it, and
// is told someone without a name with none.
var (
	principalAddressed = `({:addressed} OR [[user]].[[id]]={:readerId})`
	principalLabelSQL  = accountNameShownSQL("user", principalAddressed)
	principalEmailSQL  = `CASE WHEN ` + principalAddressed + ` THEN COALESCE(trim(` + accountEmailSQL("user") + `),'') ELSE '' END`
)

// principalsAddressed is whether a read of the directory shows its reader
// others' addresses: a page's share window, read with its guests, does to
// whoever manages the page (publicMutationReaderSeesPeople); a teamspace's
// people and a row's shares as the reader is shown them anywhere
// (readerEmails).
func principalsAddressed(app core.App, workspaceID, readerID string, includeGuests bool) (bool, error) {
	if includeGuests {
		return true, nil
	}
	var failed error
	addressed := readerEmails(app, true, readerID, workspaceID, &failed)("")
	return addressed, failed
}

// workspacePrincipalsAmong narrows a read of the directory, its order and
// its marks as they are, to the groups and people named by their IDs
// (Named): a read for the names of a few took the whole workspace's people
// and groups to keep a handful; or to those whose name holds what was typed
// (Words, searchWorkspacePrincipals), or whose address does where the reader
// is shown it: others' with OthersShown (findsByAddress). An app (App) isn't
// told the address someone without a name goes by either. The zero value
// reads it all.
type workspacePrincipalsAmong struct {
	Named            bool
	Groups, Users    []string
	Words            string
	OthersShown, App bool
}

// terms are the narrowing's conditions on the groups' part of the read and
// on each of its people's parts, their values put in params.
func (among workspacePrincipalsAmong) terms(params dbx.Params, readerID string) (groups func(id, name string) string, people string, err error) {
	groups = func(_, name string) string {
		if among.Words == "" {
			return ""
		}
		return ` AND ` + principalHoldsSQL(name, "''")
	}
	if among.Words != "" {
		params["words"] = among.Words
		shown, label := findsByAddressSQL("[[user]].[[id]]", params, among.OthersShown, readerID), principalLabelSQL
		if among.App {
			label = `CASE WHEN ` + shown + ` THEN ` + label + ` ELSE COALESCE(NULLIF(trim([[user]].[[name]]),''), [[user]].[[id]]) END`
		}
		people = ` AND ` + principalHoldsSQL(label, `CASE WHEN `+shown+` THEN `+principalEmailSQL+` ELSE '' END`)
	}
	if !among.Named {
		return groups, people, nil
	}
	groupIDs, err := json.Marshal(append([]string{}, among.Groups...))
	if err != nil {
		return nil, "", err
	}
	userIDs, err := json.Marshal(append([]string{}, among.Users...))
	if err != nil {
		return nil, "", err
	}
	params["namedGroups"], params["namedUsers"] = string(groupIDs), string(userIDs)
	held := groups
	return func(id, name string) string {
			return held(id, name) + ` AND ` + id + ` IN (SELECT [[value]] FROM json_each({:namedGroups}))`
		},
		people + ` AND [[user]].[[id]] IN (SELECT [[value]] FROM json_each({:namedUsers}))`, nil
}

func loadWorkspacePrincipalDirectory(
	ctx context.Context, app core.App, workspaceID, readerID, afterID string, limit int, includeGuests bool,
) ([]storedWorkspacePrincipalOption, error) {
	return readWorkspacePrincipalDirectory(ctx, app, workspaceID, readerID, afterID, limit, includeGuests, workspacePrincipalsAmong{})
}

func readWorkspacePrincipalDirectory(
	ctx context.Context, app core.App, workspaceID, readerID, afterID string, limit int, includeGuests bool,
	among workspacePrincipalsAmong,
) ([]storedWorkspacePrincipalOption, error) {
	includeGroups, groupAfter, userAfter, err := splitWorkspacePrincipalDirectoryAfterID(afterID)
	if err != nil {
		return nil, err
	}
	restricted, err := workspaceMemberRestricted(app, workspaceID, readerID)
	if err != nil {
		return nil, err
	}
	if restricted {
		includeGroups = 0
	}
	params := dbx.Params{
		"workspaceId": workspaceID, "includeGroups": includeGroups, "includeGuests": includeGuests, "readerId": readerID,
		"groupAfter": groupAfter, "userAfter": userAfter, "limit": limit, "activeAccount": administratorAccountStatusActive,
	}
	if params["addressed"], err = principalsAddressed(app, workspaceID, readerID, includeGuests); err != nil {
		return nil, err
	}
	groupsAmong, peopleAmong, err := among.terms(params, readerID)
	if err != nil {
		return nil, err
	}
	// No one being deleted is offered a place (account_new_places.go).
	peopleFilter := ` AND ` + accountTakesNewPlacesSQL("[[user]].[[id]]") + peopleAmong
	visible, err := restrictedPeopleFilter(app, params, restricted)
	if err != nil {
		return nil, err
	}
	peopleFilter += visible
	params["guests"] = "[]"
	if includeGuests {
		if params["guests"], err = workspaceGuestWindow(ctx, app, params, peopleFilter, limit); err != nil {
			return nil, err
		}
	}
	rows := []storedWorkspacePrincipalOption{}
	// The members come by their memberships' own order, which the window's
	// order is, so a window reads its own and stops; named by their accounts,
	// they were all read and sorted for each window (2026-12-14: the first
	// 101 of 5,000 members read and sorted all 5,000). The guests are the
	// window's, found before (workspaceGuestWindow), and the colleagues a
	// window of them in the same order (workspaceColleaguesSQL).
	err = app.DB().NewQuery(`
		SELECT 'group' AS [[principal_type]], [[group]].[[id]] AS [[principal_id]],
			[[group]].[[name]] AS [[label]], '' AS [[email]], 0 AS [[workspace_owner]], 0 AS [[guest]], 0 AS [[colleague]]
		FROM (` + workspaceGroupRowsSQL("{:workspaceId}", func(id, name string) string {
		return `{:includeGroups}=1 AND ` + id + `>{:groupAfter}` + groupsAmong(id, name)
	}) + `) [[group]]
		UNION ALL
		SELECT 'user', [[user]].[[id]],
			` + principalLabelSQL + `,
			` + principalEmailSQL + `, 1, 0, 0
		FROM {{leafen_workspaces}} [[workspace]]
		JOIN {{users}} [[user]] ON [[user]].[[id]]=[[workspace]].[[workspace_owner]]
		WHERE [[workspace]].[[id]]={:workspaceId} AND [[user]].[[id]]>{:userAfter}
			AND ` + accountTakesNewPlacesSQL("[[user]].[[id]]") + peopleAmong + `
		UNION ALL
		SELECT 'user', [[membership]].[[user_id]],
			` + principalLabelSQL + `,
			` + principalEmailSQL + `, ` + workspaceOwnerMemberSQL("[[membership]].[[workspace_id]]", "[[membership]].[[user_id]]") + `, 0, 0
		FROM {{leafen_workspace_memberships}} [[membership]]
		JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]]=[[membership]].[[workspace_id]]
		JOIN {{users}} [[user]] ON [[user]].[[id]]=[[membership]].[[user_id]]
		WHERE [[membership]].[[workspace_id]]={:workspaceId}
			AND [[membership]].[[user_id]]!=[[workspace]].[[workspace_owner]]
			AND [[membership]].[[user_id]]>{:userAfter}` + peopleFilter + `
		UNION
		` + workspaceGuestsSQL + `
		UNION
		` + workspaceColleaguesSQL(app, peopleFilter) + `
		ORDER BY [[principal_type]],[[principal_id]] LIMIT {:limit}
	`).WithContext(ctx).Bind(params).All(&rows)
	return rows, err
}
