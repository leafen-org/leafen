package app

import (
	"encoding/json"
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The page rules of a moved page's databases go with them to the other
// workspace (page_workspace_move_tables.go), and give there at once what they
// say: their shares were the old workspace's, which the move ends, and the
// rows stayed closed to everyone they name until each was next changed.
//
// They reach the new workspace's people alone, as rules do, and open no more
// than was open where it came from: whoever someone had lowered on a row by
// hand keeps that share in place of the rule's wider one, and a row closed to
// someone as they left the old workspace stays closed to them where they are
// a guest, a member being let in as one is. The rows a workspace's owner is
// asked about (page_rules_put_back.go) go on waiting as they did, for the new
// one's.

// pageWorkspaceMoveRules is what the moved databases' page rules give in the
// workspace they go to.
type pageWorkspaceMoveRules struct {
	sources []string
	// people are those the rules reach there.
	people map[string]bool
	// lowered are the shares by hand that stay in place of a rule's.
	lowered []pageRuleShare
}

// readPageWorkspaceMoveRules reads it once every row is in the new workspace
// and the old one's shares still stand.
func readPageWorkspaceMoveRules(app core.App, move storedPageWorkspaceMove) (pageWorkspaceMoveRules, error) {
	rules := pageWorkspaceMoveRules{people: map[string]bool{}}
	if err := app.DB().NewQuery(`SELECT DISTINCT [[data_source_id]] FROM {{leafen_database_page_rules}}
		WHERE [[page_id]] IN ` + pageWorkspaceMoveInBundle(pageWorkspaceMoveItemPage) + ` ORDER BY [[data_source_id]]`).
		Bind(dbx.Params{"jobId": move.JobID}).Column(&rules.sources); err != nil {
		return rules, err
	}
	for _, sourceID := range rules.sources {
		wanted, _, err := databasePageRuleGrantsWanted(app, sourceID, databasePageRuleScope{}, nil)
		if err != nil {
			return rules, err
		}
		named := map[string][]string{}
		for key := range wanted {
			named[key.PrincipalID] = append(named[key.PrincipalID], key.PageID)
		}
		reached, err := ruleReachedAccounts(app, move.TargetWorkspaceID, slices.Collect(maps.Keys(named)))
		if err != nil {
			return rules, err
		}
		maps.Copy(rules.people, reached)
		for _, person := range slices.Sorted(maps.Keys(reached)) {
			lowered, err := pageSharesUnderRules(app, person, named[person], wanted)
			if err != nil {
				return rules, err
			}
			rules.lowered = append(rules.lowered, lowered...)
		}
	}
	return rules, nil
}

// pageRuleShareStandsSQL says a share is by a rule of the database its row is
// in.
const pageRuleShareStandsSQL = `EXISTS (SELECT 1 FROM {{leafen_database_page_rules}} [[given]]
	JOIN {{leafen_database_rows}} [[row]] ON [[row]].[[id]] = {{leafen_page_permissions}}.[[page_id]] AND [[row]].[[data_source_id]] = [[given]].[[data_source_id]]
	WHERE [[given]].[[id]] = {{leafen_page_permissions}}.[[rule_id]])`

// pageSharesUnderRules are the shares by hand of these pages, or left by the
// rules of a database the row was in before (page_rule_strays.go), that give
// someone less than the rules would, the widest of each page.
func pageSharesUnderRules(
	app core.App, person string, pageIDs []string, wanted map[databasePageRuleGrant]databasePageRuleWanted,
) ([]pageRuleShare, error) {
	pages, err := json.Marshal(pageIDs)
	if err != nil {
		return nil, err
	}
	shares := []pageRuleShare{}
	if err := app.DB().NewQuery(`SELECT [[id]], [[page_id]], [[role]] FROM {{leafen_page_permissions}}
		WHERE [[page_id]] IN (SELECT [[value]] FROM json_each({:pages})) AND NOT ` + pageRuleShareStandsSQL + ` AND ` + pageShareNamesAccountSQL("principalId")).
		Bind(dbx.Params{"pages": string(pages), "principalId": person}).All(&shares); err != nil {
		return nil, err
	}
	// One who has a share by their account and one by an address has the wider.
	widest := map[string]pageAccessRole{}
	for _, share := range shares {
		widest[share.PageID] = max(widest[share.PageID], pageAccessRoleFromTeamspaceRole(share.Role))
	}
	under := []pageRuleShare{}
	for _, share := range shares {
		rule, role := wanted[databasePageRuleGrant{PageID: share.PageID, PrincipalID: person}], pageAccessRoleFromTeamspaceRole(share.Role)
		if role == widest[share.PageID] && role < pageAccessRoleFromTeamspaceRole(rule.role) {
			share.UserID = person
			under = append(under, share)
			delete(widest, share.PageID)
		}
	}
	return under, nil
}

// keep has what goes along in the new workspace before the move ends the old
// one's shares and closings.
func (rules pageWorkspaceMoveRules) keep(app core.App, move storedPageWorkspaceMove) error {
	if len(rules.sources) == 0 {
		return nil
	}
	for _, share := range rules.lowered {
		// By their account: the new workspace may not trust the address one was
		// shared with.
		if _, err := app.DB().NewQuery(`UPDATE OR REPLACE {{leafen_page_permissions}}
			SET [[workspace_id]] = {:targetId}, [[principal_type]] = 'user', [[principal_id]] = {:person}, [[rule_id]] = '' WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": share.ID, "person": share.UserID, "targetId": move.TargetWorkspaceID}).Execute(); err != nil {
			return err
		}
	}
	// The rules' own shares go along as they are to whom they reach there: given
	// anew, each on its own, twenty thousand of them held every other write of
	// the server for seconds.
	people, err := json.Marshal(slices.Collect(maps.Keys(rules.people)))
	if err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`UPDATE {{leafen_page_permissions}} SET [[workspace_id]] = {:targetId}
		WHERE [[page_id]] IN ` + pageWorkspaceMoveInBundle(pageWorkspaceMoveItemPage) + ` AND [[workspace_id]] = {:workspaceId}
			AND [[rule_id]] != '' AND [[principal_type]] = 'user' AND [[principal_id]] IN (SELECT [[value]] FROM json_each({:people})) AND ` + pageRuleShareStandsSQL).
		Bind(dbx.Params{"jobId": move.JobID, "workspaceId": move.SourceWorkspaceID, "targetId": move.TargetWorkspaceID, "people": string(people)}).Execute(); err != nil {
		return err
	}
	if err := rules.keepAsked(app, move); err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`UPDATE {{leafen_page_rule_closings}} SET [[workspace_id]] = {:targetId}, [[role]] = ''
		WHERE [[page_id]] IN ` + pageWorkspaceMoveInBundle(pageWorkspaceMoveItemPage) + ` AND [[workspace_id]] = {:workspaceId}
			AND NOT ` + workspacePersonSQL("{:targetId}", "{{leafen_page_rule_closings}}.[[person_id]]")).
		Bind(dbx.Params{"jobId": move.JobID, "workspaceId": move.SourceWorkspaceID, "targetId": move.TargetWorkspaceID}).Execute()
	return err
}

// keepAsked takes along what the old workspace's owner is asked about these
// databases, or left closed, of whom the rules reach in the new one.
func (rules pageWorkspaceMoveRules) keepAsked(app core.App, move storedPageWorkspaceMove) error {
	for _, sourceID := range rules.sources {
		rows, err := rowsRulesPutBackAsk(app, move.SourceWorkspaceID, sourceID, "")
		if err != nil {
			return err
		}
		pages := map[string][]string{}
		for _, row := range rows {
			if rules.people[row.PersonID] {
				pages[row.PersonID] = append(pages[row.PersonID], row.PageID)
			}
		}
		for _, person := range slices.Sorted(maps.Keys(pages)) {
			encoded, err := json.Marshal(pages[person])
			if err != nil {
				return err
			}
			params := dbx.Params{"workspaceId": move.SourceWorkspaceID, "targetId": move.TargetWorkspaceID, "sourceId": sourceID, "person": person, "pages": string(encoded)}
			for _, statement := range []string{
				`UPDATE {{leafen_page_rule_closings}} SET [[workspace_id]] = {:targetId}
					WHERE [[person_id]] = {:person} AND [[page_id]] IN (SELECT [[value]] FROM json_each({:pages}))`,
				`UPDATE OR REPLACE {{leafen_people_rule_waits}} SET [[workspace_id]] = {:targetId}
					WHERE [[workspace_id]] = {:workspaceId} AND [[data_source_id]] = {:sourceId} AND [[account_id]] = {:person}`,
			} {
				if _, err := app.DB().NewQuery(statement).Bind(params).Execute(); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// give has the rules give what they do there besides, once the old
// workspace's shares are gone, and what waited in the old one over a rule that left it
// looked at again.
func (rules pageWorkspaceMoveRules) give(app core.App, move storedPageWorkspaceMove) error {
	for _, sourceID := range rules.sources {
		if err := reconcileDatabasePageRuleGrants(app, sourceID, ""); err != nil {
			return err
		}
	}
	if len(rules.sources) == 0 {
		return nil
	}
	notePageSharingChangedAfterCommit(app, move.TargetWorkspaceID)
	return notePeopleRuleWaitsMayEnd(app, move.SourceWorkspaceID)
}
