package app

import (
	"encoding/json"
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
	"github.com/reearth/ygo/crdt"
)

// A change of people — who is in a permission group, the group gone, who is
// in a teamspace or what it gives, a person joining or leaving a workspace or
// made restricted there — changes what they see without changing any page.
// The pages and rows' own pages open to them follow through their sockets
// (ygo_access_recheck.go) and their access read again
// (useLocalFirstContentGraph). A database's views read rows, and two kinds
// of them read by who reads them: an item whose sharing is unlinked from its
// database's shows to each reader by their own role in it — its shares, a
// group's among them, its teamspace's role, their place in the workspace
// (database_row_unlinked_access.go) — and a property access rule may name a
// group (database_property_access.go). Nothing told the open views of such
// a change: a table kept an item someone was taken out of the group it was
// shared to until a reload or its next change, and someone added saw it
// only after a reload (2026-11-25). The change now records a change on the
// pages holding those databases, as another person's change is taken up:
// the items it reaches read again alone (recordServerGraphRowsChange) — one
// closed to its reader now leaves their views as gone
// (redactGraphReadForReader), one open to them now joins them — and a
// database whose rule names a changed group reads whole, its properties'
// access with it, as a rule's own change does. The pages showing those
// databases elsewhere follow (announceGraphReadersAfterCommit).

// announcePeopleChange records a change of people of a workspace on the
// pages holding its databases whose reads it changes: with groups, those
// the groups reach — items shared to one or in a teamspace one is in, and
// databases whose rules name one — and without, every item of the
// workspace whose sharing is unlinked, which a change of a teamspace's
// people or of a person's place there (advanceWorkspacePermissionCursor)
// may reach; only those items read again. Run in the change's transaction,
// the open views hear of it once that is committed.
func announcePeopleChange(app core.App, workspaceID string, groups ...string) error {
	if workspaceID == "" {
		return nil
	}
	encoded, err := json.Marshal(append([]string{}, groups...))
	if err != nil {
		return err
	}
	params := dbx.Params{"workspaceId": workspaceID, "groups": string(encoded)}
	reached := ""
	if len(groups) > 0 {
		reached = `AND (EXISTS (SELECT 1 FROM {{leafen_page_permissions}} [[share]]
				WHERE [[share]].[[page_id]] = [[unlink]].[[page_id]] AND [[share]].[[principal_type]] = 'group'
					AND [[share]].[[principal_id]] IN (SELECT [[value]] FROM json_each({:groups})))
			OR COALESCE([[page]].[[teamspace_id]], '') != '' AND EXISTS (SELECT 1 FROM {{leafen_teamspace_members}} [[seat]]
				WHERE [[seat]].[[teamspace_id]] = [[page]].[[teamspace_id]] AND [[seat]].[[principal_type]] = 'group'
					AND [[seat]].[[deleted_at]] = 0 AND [[seat]].[[principal_id]] IN (SELECT [[value]] FROM json_each({:groups}))))`
	}
	items := []struct {
		Owner string `db:"owner"`
		Page  string `db:"page_id"`
		Row   string `db:"row_id"`
	}{}
	// From the workspace's unlinked items to the pages holding their
	// databases, as databaseRowPageContainer finds them.
	if err := app.DB().NewQuery(`
		SELECT [[source]].[[owner]], [[source]].[[page_id]], [[unlink]].[[page_id]] AS [[row_id]]
		FROM {{leafen_page_share_unlinks}} [[unlink]]
		CROSS JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[unlink]].[[page_id]]
		CROSS JOIN {{leafen_data_sources}} [[source]] ON [[source]].[[id]] = [[page]].[[data_source_id]]
			AND [[source]].[[owner]] = [[page]].[[owner]] AND [[source]].[[workspace_id]] = [[unlink]].[[workspace_id]]
		WHERE [[unlink]].[[workspace_id]] = {:workspaceId} AND [[source]].[[page_id]] != '' ` + reached + `
		ORDER BY [[source]].[[page_id]], [[unlink]].[[page_id]]
	`).Bind(params).All(&items); err != nil {
		return err
	}
	type holder struct{ owner, page string }
	whole := map[holder]bool{}
	order := []holder{}
	if len(groups) > 0 {
		ruled := []struct {
			Owner string `db:"owner"`
			Page  string `db:"page_id"`
		}{}
		if err := app.DB().NewQuery(`
			SELECT DISTINCT [[source]].[[owner]], [[source]].[[page_id]]
			FROM {{leafen_database_property_access_exceptions}} [[exception]]
			CROSS JOIN {{leafen_data_sources}} [[source]] ON [[source]].[[id]] = [[exception]].[[data_source_id]]
			WHERE [[exception]].[[workspace_id]] = {:workspaceId} AND [[exception]].[[principal_type]] = 'group'
				AND [[exception]].[[principal_id]] IN (SELECT [[value]] FROM json_each({:groups}))
				AND [[source]].[[page_id]] != ''
			ORDER BY [[source]].[[page_id]]
		`).Bind(params).All(&ruled); err != nil {
			return err
		}
		for _, database := range ruled {
			key := holder{database.Owner, database.Page}
			if !whole[key] {
				whole[key] = true
				order = append(order, key)
			}
		}
	}
	rows := map[holder][]string{}
	for _, item := range items {
		key := holder{item.Owner, item.Page}
		if whole[key] {
			continue
		}
		if rows[key] == nil {
			order = append(order, key)
		}
		rows[key] = append(rows[key], item.Row)
	}
	for _, key := range order {
		mutationID := "people-access:" + security.RandomString(20)
		// Past what a page reads as its changes, it reads whole in any case.
		if changed := rows[key]; !whole[key] && len(changed) <= maxGraphChangedRows {
			err = recordServerGraphRowsChange(app, key.owner, key.page, mutationID, changed)
		} else {
			err = recordServerGraphChange(app, key.owner, key.page, mutationID,
				crdt.EncodeStateAsUpdateV1(crdt.New(), nil), graphMutationCounts{})
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// announceCompanyGroupsChange is announcePeopleChange for a change of who is
// on some of the company's groups, or of those groups: in each workspace of
// an organization the change reaches, for those of the groups something
// there is shared with or a property's rule names. They are found by what
// names them, so a group deleted, or gone with its connection, is told of
// too. A company group reaches only a workspace's own people there, so with
// the people the change moved known, only their workspaces are looked in;
// without (a directory's new list put in use, read a turn at a time), every
// workspace of the organization is.
func announceCompanyGroupsChange(app core.App, organizationID string, groups, people []string) error {
	if len(groups) == 0 {
		return nil
	}
	encodedGroups, err := json.Marshal(groups)
	if err != nil {
		return err
	}
	encodedPeople, err := json.Marshal(people)
	if err != nil {
		return err
	}
	places := `SELECT [[id]] FROM {{leafen_workspaces}} WHERE [[organization]] = {:organizationId} AND [[deletion_job_id]] = ''`
	if people != nil {
		places = `SELECT [[their_place]].[[id]] FROM (
				SELECT [[workspace_id]] AS [[id]] FROM {{leafen_workspace_memberships}} WHERE [[user_id]] IN (SELECT [[value]] FROM json_each({:people}))
				UNION SELECT [[id]] FROM {{leafen_workspaces}} WHERE [[workspace_owner]] IN (SELECT [[value]] FROM json_each({:people}))
			) [[theirs]]
			CROSS JOIN {{leafen_workspaces}} [[their_place]] ON [[their_place]].[[id]] = [[theirs]].[[id]]
			WHERE [[their_place]].[[organization]] = {:organizationId} AND [[their_place]].[[deletion_job_id]] = ''`
	}
	named := []struct {
		WorkspaceID string `db:"workspace_id"`
		GroupID     string `db:"group_id"`
	}{}
	if err := app.DB().NewQuery(`
		WITH [[place]]([[id]]) AS MATERIALIZED (` + places + `)
		SELECT [[named]].[[workspace_id]], [[named]].[[group_id]] FROM (
			SELECT [[place]].[[id]] AS [[workspace_id]], [[share]].[[principal_id]] AS [[group_id]]
			FROM [[place]] CROSS JOIN {{leafen_page_permissions}} [[share]]
				ON [[share]].[[workspace_id]] = [[place]].[[id]] AND [[share]].[[principal_type]] = 'group'
					AND [[share]].[[principal_id]] IN (SELECT [[value]] FROM json_each({:groups}))
			UNION
			SELECT [[place]].[[id]], [[seat]].[[principal_id]]
			FROM [[place]] CROSS JOIN {{leafen_teamspace_members}} [[seat]]
				ON [[seat]].[[workspace_id]] = [[place]].[[id]] AND [[seat]].[[principal_type]] = 'group'
					AND [[seat]].[[principal_id]] IN (SELECT [[value]] FROM json_each({:groups})) AND [[seat]].[[deleted_at]] = 0
			UNION
			SELECT [[place]].[[id]], [[exception]].[[principal_id]]
			FROM [[place]] CROSS JOIN {{leafen_database_property_access_exceptions}} [[exception]]
				ON [[exception]].[[workspace_id]] = [[place]].[[id]] AND [[exception]].[[principal_type]] = 'group'
					AND [[exception]].[[principal_id]] IN (SELECT [[value]] FROM json_each({:groups}))
		) [[named]]
		WHERE NOT EXISTS (SELECT 1 FROM {{leafen_workspace_permission_groups}} [[own]] WHERE [[own]].[[id]] = [[named]].[[group_id]])
		ORDER BY 1, 2
	`).Bind(dbx.Params{"organizationId": organizationID, "groups": string(encodedGroups), "people": string(encodedPeople)}).All(&named); err != nil {
		return err
	}
	byPlace := map[string][]string{}
	for _, one := range named {
		byPlace[one.WorkspaceID] = append(byPlace[one.WorkspaceID], one.GroupID)
	}
	for _, workspaceID := range slices.Sorted(maps.Keys(byPlace)) {
		if err := announcePeopleChange(app, workspaceID, byPlace[workspaceID]...); err != nil {
			return err
		}
	}
	return nil
}
