package app

import (
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

// A moved workspace's page rules, on the new server
// (workspace_move_rules_out.go). Everyone opens by them what they did where
// it moved from, and no more: a rule's share goes in as the rule's to whoever
// the move matched with an account here, and a row that wasn't open to
// someone is closed to them here (page_rule_closings.go), by the ID they go
// by until they are matched. The rules come last: until then a row's change
// gives no one anything by them.

// workspaceMoveRulesIn puts a move's rules and what they open in.
type workspaceMoveRulesIn struct {
	app                  core.App
	workspaceID, ownerID string
	// here is who each person the move sent is here: an account, or the ID
	// the workspace names them by.
	here     map[string]string
	accounts map[string]bool
	// guests are the emails of those not paired, as their shares go by.
	guests map[string]string
	now    int64
}

func newWorkspaceMoveRulesIn(app core.App, workspaceID, ownerID string, people []workspaceImportPerson, now int64) *workspaceMoveRulesIn {
	rules := &workspaceMoveRulesIn{app: app, workspaceID: workspaceID, ownerID: ownerID, here: map[string]string{}, accounts: map[string]bool{},
		guests: workspaceMoveGuestAddresses(people), now: now}
	for _, person := range people {
		if person.PairOf != "" {
			continue
		}
		if rules.here[person.SourceID] = person.TargetID; person.TargetID == "" {
			rules.here[person.SourceID] = workspaceImportStandInID(person.SourceID)
		} else if !person.Invitee {
			rules.accounts[person.TargetID] = true
		}
	}
	return rules
}

// left has the workspace's owner asked here too about someone who left it
// before it moved with rows a rule opens to them still, where they have an
// account here and aren't in the workspace. Their line comes before their
// rows, which put gives the time they are asked from.
func (rules *workspaceMoveRulesIn) left(left workspaceMoveLeftPerson) error {
	person := rules.here[left.PersonID]
	if !rules.accounts[person] || !slices.Contains([]string{"", workspaceLeftRemoved, workspaceLeftBySelf, workspaceLeftDemoted}, left.Way) {
		return nil
	}
	_, err := rules.app.DB().NewQuery(`
		INSERT INTO {{leafen_workspace_left_members}} ([[workspace_id]], [[user_id]], [[left_at]], [[way]], [[asks]], [[brought]])
		SELECT {:workspace}, [[id]], {:now}, {:way}, {:asks}, 1 FROM {{users}}
		WHERE [[id]] = {:person} AND NOT ` + workspacePersonSQL("{:workspace}", "{:person}") + `
		ON CONFLICT ([[workspace_id]], [[user_id]]) DO NOTHING
	`).Bind(dbx.Params{"workspace": rules.workspaceID, "person": person, "now": rules.now, "way": left.Way, "asks": workspaceLeftAsksOpen}).Execute()
	return err
}

// put puts one line in.
func (rules *workspaceMoveRulesIn) put(share workspaceMoveRuleShare) error {
	person := rules.here[share.PersonID]
	if person == "" || !databasePageRuleRoles[share.Role] && (share.Role != "" || !share.Closed) || share.ByHand && rules.accounts[person] {
		return nil
	}
	params := dbx.Params{"id": security.RandomString(15), "workspace": rules.workspaceID, "page": share.PageID, "person": person,
		"role": share.Role, "rule": share.RuleID, "owner": rules.ownerID, "now": rules.now}
	if share.Closed {
		if params["named"] = person; rules.accounts[person] {
			params["named"] = ""
		}
		_, err := rules.app.DB().NewQuery(`
			INSERT INTO {{leafen_page_rule_closings}} ([[page_id]], [[person_id]], [[workspace_id]], [[role]], [[named_by]], [[closed_at]])
			SELECT [[id]], {:person}, {:workspace}, {:role}, {:named}, {:now} FROM {{leafen_pages}} WHERE [[id]] = {:page} AND [[workspace]] = {:workspace}
			ON CONFLICT ([[page_id]], [[person_id]]) DO NOTHING`).Bind(params).Execute()
		return err
	}
	if !rules.accounts[person] || share.RuleID == "" {
		return nil
	}
	if params["since"] = 0; share.Since {
		params["since"] = 1
	}
	_, err := rules.app.DB().NewQuery(`
		INSERT INTO {{leafen_page_permissions}}
			([[id]], [[workspace_id]], [[page_id]], [[principal_type]], [[principal_id]], [[role]], [[created_by]], [[created_at]], [[updated_at]], [[rule_id]])
		SELECT {:id}, {:workspace}, [[id]], 'user', {:person}, {:role}, {:owner},
			COALESCE((SELECT [[left_at]] + {:since} FROM {{leafen_workspace_left_members}}
				WHERE [[workspace_id]] = {:workspace} AND [[user_id]] = {:person} AND [[brought]] = 1), {:now}), {:now} + {:since}, {:rule}
		FROM {{leafen_pages}} WHERE [[id]] = {:page} AND [[workspace]] = {:workspace}
		ON CONFLICT ([[page_id]], [[principal_type]], [[principal_id]]) DO NOTHING`).Bind(params).Execute()
	return err
}

// rule puts one rule in, on the property it names; one the move left out
// takes what it gave with it.
func (rules *workspaceMoveRulesIn) rule(rule workspaceMovePageRule) error {
	if !databasePageRuleRoles[rule.Role] || rule.ID == "" {
		return nil
	}
	params := dbx.Params{"id": rule.ID, "source": rule.DataSourceID, "property": rule.PropertyID, "role": rule.Role,
		"workspace": rules.workspaceID, "owner": rules.ownerID, "now": rules.now, "creator": databasePageRuleCreator}
	result, err := rules.app.DB().NewQuery(`
		INSERT INTO {{leafen_database_page_rules}}
			([[id]], [[owner]], [[workspace_id]], [[page_id]], [[data_source_id]], [[property_id]], [[role]], [[created_by]], [[created_at]], [[updated_at]])
		SELECT {:id}, [[source]].[[owner]], [[source]].[[workspace_id]], [[source]].[[page_id]], [[source]].[[id]], {:property}, {:role}, {:owner}, {:now}, {:now}
		FROM {{leafen_data_sources}} [[source]] WHERE [[source]].[[id]] = {:source} AND [[source]].[[workspace_id]] = {:workspace}
			AND ({:property} = {:creator} OR EXISTS (SELECT 1 FROM {{leafen_database_properties}} [[property]]
				WHERE [[property]].[[id]] = {:property} AND [[property]].[[data_source_id]] = [[source]].[[id]]
					AND [[property]].[[type]] IN ('person', 'created_by', 'last_edited_by')))
		ON CONFLICT DO NOTHING`).Bind(params).Execute()
	if err != nil {
		return err
	}
	if put, err := result.RowsAffected(); err != nil || put > 0 {
		return err
	}
	_, err = rules.app.DB().NewQuery(`DELETE FROM {{leafen_page_permissions}} WHERE [[workspace_id]] = {:workspace}
		AND ` + partialIndexKey(`[[rule_id]]`, `={:id}`)).Bind(params).Execute()
	return err
}

// finish closes what the rules would open here beyond that, once all of it
// is in, or open wider: a row made by someone the move brought by name reads
// as made by whoever moved the workspace, whom its rule didn't name; and an
// older server's rule left behind by its moved database
// (page_rules_put_back.go) gave nothing there and is on the database here.
// The new workspace's owner is asked about whom that names.
func (rules *workspaceMoveRulesIn) finish() error {
	databases, err := ruledDatabases(rules.app, rules.workspaceID)
	if err != nil || len(databases) == 0 {
		return err
	}
	said, open, known := []struct {
		databasePageRuleGrant
		Role   string `db:"role"`
		Closed bool   `db:"closed"`
	}{}, map[databasePageRuleGrant]pageAccessRole{}, map[databasePageRuleGrant]bool{}
	if err := rules.app.DB().NewQuery(`
		SELECT [[page_id]], [[principal_id]], [[role]], 0 AS [[closed]] FROM {{leafen_page_permissions}}
		WHERE [[workspace_id]] = {:workspace} AND [[principal_type]] = 'user' AND [[rule_id]] != ''
		UNION ALL SELECT [[page_id]], [[person_id]], '', 1 FROM {{leafen_page_rule_closings}} WHERE [[workspace_id]] = {:workspace}
	`).Bind(dbx.Params{"workspace": rules.workspaceID}).All(&said); err != nil {
		return err
	}
	for _, one := range said {
		if one.Closed {
			known[one.databasePageRuleGrant] = true
		} else {
			open[one.databasePageRuleGrant] = pageAccessRoleFromTeamspaceRole(one.Role)
		}
	}
	for _, database := range databases {
		wanted, _, err := databasePageRuleGrantsWanted(rules.app, database.id, databasePageRuleScope{}, nil)
		if err != nil {
			return err
		}
		for key, want := range wanted {
			if role, has := open[key]; has && role >= pageAccessRoleFromTeamspaceRole(want.role) {
				known[key] = true
			}
		}
		beyond := []pageRuleClosing{}
		if err := eachPageRuleNotOpening(rules.app, rules.workspaceID, wanted, known, func(key databasePageRuleGrant, byHand bool) {
			if !byHand {
				closing := pageRuleClosing{PageID: key.PageID, PersonID: key.PrincipalID}
				if key.PrincipalID != rules.ownerID {
					closing.Role = wanted[key].role
				}
				beyond = append(beyond, closing)
			}
		}); err != nil {
			return err
		}
		if err := keepPageRuleClosings(rules.app, rules.workspaceID, beyond, rules.now); err != nil {
			return err
		}
	}
	if err := askAboutMovedClosings(rules.app, rules.workspaceID, rules.now); err != nil {
		return err
	}
	notePageSharingChangedAfterCommit(rules.app, rules.workspaceID)
	return nil
}

// askAboutMovedClosings has the workspace's owner asked here what they had yet
// to choose where it moved from, of whoever has an account here: whether the
// rows a rule names them on open to them.
func askAboutMovedClosings(app core.App, workspaceID string, now int64) error {
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_workspace_left_members}} ([[workspace_id]], [[user_id]], [[left_at]], [[way]], [[asks]], [[brought]])
		SELECT DISTINCT {:workspace}, [[account]].[[id]], {:now}, {:way}, {:asks}, 1 FROM {{leafen_page_rule_closings}} [[closing]]
		JOIN {{users}} [[account]] ON [[account]].[[id]] = [[closing]].[[person_id]]
		WHERE [[closing]].[[workspace_id]] = {:workspace} AND [[closing]].[[role]] != ''
		ON CONFLICT ([[workspace_id]], [[user_id]]) DO NOTHING
	`).Bind(dbx.Params{"workspace": workspaceID, "now": now, "way": workspaceMovedClosed, "asks": workspaceLeftAsksClosed}).Execute()
	return err
}

// carryClosingsToAccounts keeps the rows a move brought closed to people it
// brought by name closed to who they are here, in the write that names them
// so or before it. A row still names them by that name meanwhile
// (pageRuleClosing.NamedBy).
func carryClosingsToAccounts(app core.App, workspaceID string, people map[string]string, now int64) error {
	if len(people) == 0 {
		return nil
	}
	encoded, err := json.Marshal(people)
	if err != nil {
		return err
	}
	params := dbx.Params{"workspace": workspaceID, "people": string(encoded)}
	carried, err := app.DB().NewQuery(`
		UPDATE OR REPLACE {{leafen_page_rule_closings}}
		SET [[person_id]] = (SELECT [[value]] FROM json_each({:people}) WHERE [[key]] = {{leafen_page_rule_closings}}.[[person_id]])
		WHERE [[workspace_id]] = {:workspace} AND [[named_by]] = [[person_id]] AND [[person_id]] IN (
			SELECT [[key]] FROM json_each({:people}) WHERE [[value]] IN (SELECT [[id]] FROM {{users}}))`).Bind(params).Execute()
	if err != nil {
		return err
	}
	if rows, err := carried.RowsAffected(); err != nil || rows == 0 {
		return err
	}
	return askAboutMovedClosings(app, workspaceID, now)
}
