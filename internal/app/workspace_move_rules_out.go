package app

import (
	"encoding/json"
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database's page rules (database_page_rules.go) move with their
// workspace, and what they give goes as theirs, not as shares someone gave:
// a rule's shares sent as those stayed for good where no rule was, for no
// one to take back by the rule. The old server says of each row a rule names
// someone on whether it is open to them by it. One that isn't — they left,
// or the workspace's owner has yet to choose about them (people_rule_waits.go,
// page_rules_put_back.go) — isn't there either, whoever they are matched to.
// What the owner has yet to choose about those who left, or are named on rows
// closed to them, goes too, to be asked there.

// workspaceMovePageRule is a database's page rule.
type workspaceMovePageRule struct {
	ID           string `json:"id"`
	DataSourceID string `json:"dataSourceId"`
	PropertyID   string `json:"propertyId"`
	Role         string `json:"role"`
}

// workspaceMoveRuleShare is a row a rule names someone on, by the ID the
// workspace names them by: open to them by the rule, or Closed, a role then
// saying the owner has yet to choose whether it opens to them so. One that is
// both opens by a rule no wider than that says (page_rules_put_back.go).
// ByHand is a row someone shared with them, which their share opens as it
// says.
type workspaceMoveRuleShare struct {
	PageID   string `db:"page_id" json:"pageId"`
	PersonID string `db:"principal_id" json:"personId"`
	Role     string `db:"role" json:"role,omitempty"`
	RuleID   string `db:"rule_id" json:"ruleId,omitempty"`
	Closed   bool   `db:"-" json:"closed,omitempty"`
	ByHand   bool   `db:"-" json:"byHand,omitempty"`
	// Since says a row was opened to someone after they had left, which isn't
	// what the owner is asked about them (workspaceMoveLeftPerson).
	Since     bool  `db:"-" json:"since,omitempty"`
	CreatedAt int64 `db:"created_at" json:"-"`
}

// workspaceMoveLeftPerson is someone who left the workspace, and how, with
// rows a rule opens to them still, of whom its owner has yet to choose
// whether those close (left_people_pages.go).
type workspaceMoveLeftPerson struct {
	PersonID string `json:"personId"`
	Way      string `json:"way,omitempty"`
}

// writeWorkspaceMoveRules writes what the rules open and don't, then the
// rules: the new server puts the rules in once it knows both.
func writeWorkspaceMoveRules(app core.App, workspaceID string, write func(workspaceMoveAccessLine) error) error {
	databases, err := ruledDatabases(app, workspaceID)
	if err != nil || len(databases) == 0 {
		return err
	}
	waits, err := loadPeopleRuleWaits(app, workspaceID)
	if err != nil {
		return err
	}
	waiting := peopleTurnedHere{}
	if len(waits) > 0 {
		if waiting, err = peopleWhoWait(app, workspaceID, waits); err != nil {
			return err
		}
	}
	left, err := workspaceMoveLeftPeople(app, workspaceID)
	if err != nil {
		return err
	}
	for _, id := range slices.Sorted(maps.Keys(left.open)) {
		if err := write(workspaceMoveAccessLine{LeftPerson: &workspaceMoveLeftPerson{PersonID: id, Way: left.open[id].Way}}); err != nil {
			return err
		}
	}
	for _, database := range databases {
		if err := writeWorkspaceMoveRuleShares(app, workspaceID, database.id, waiting, left, write); err != nil {
			return err
		}
	}
	for _, database := range databases {
		rules, err := loadDatabasePageRulesOfSource(app, database.id)
		if err != nil {
			return err
		}
		for _, rule := range rules {
			if err := write(workspaceMoveAccessLine{PageRule: &workspaceMovePageRule{
				ID: rule.ID, DataSourceID: rule.DataSourceID, PropertyID: rule.PropertyID, Role: rule.Role,
			}}); err != nil {
				return err
			}
		}
	}
	return nil
}

// workspaceMoveLeft is what the workspace's owner has yet to choose about
// those who left it: whom rows are open to still, and by which role each row
// an update closed had been, or a rule it put back would open one.
type workspaceMoveLeft struct {
	open   map[string]storedLeftMember
	closed map[databasePageRuleGrant]string
	// putBack are the rows a rule an update put back is held at, chosen about
	// or not: what a rule gives there already is said beside it.
	putBack map[databasePageRuleGrant]bool
}

func workspaceMoveLeftPeople(app core.App, workspaceID string) (workspaceMoveLeft, error) {
	left := workspaceMoveLeft{open: map[string]storedLeftMember{}, closed: map[databasePageRuleGrant]string{}, putBack: map[databasePageRuleGrant]bool{}}
	people, err := loadLeftMembersAsked(app, workspaceID)
	if err != nil {
		return left, err
	}
	for _, person := range people {
		if person.Asks == workspaceLeftAsksOpen && person.ChosenAt == 0 {
			left.open[person.UserID] = person
		}
	}
	closed := []pageRuleClosing{}
	if err := app.DB().NewQuery(`SELECT [[closing]].[[page_id]], [[closing]].[[person_id]], [[closing]].[[role]] FROM {{leafen_workspace_left_members}} [[left]]
		JOIN {{leafen_page_rule_closings}} [[closing]] ON [[closing]].[[person_id]] = [[left]].[[user_id]] AND [[closing]].[[workspace_id]] = [[left]].[[workspace_id]]
		WHERE [[left]].[[workspace_id]] = {:workspaceId} AND [[left]].[[asks]] = 'closed' AND [[left]].[[chosen_at]] = 0 AND [[closing]].[[role]] != ''`).
		Bind(dbx.Params{"workspaceId": workspaceID}).All(&closed); err != nil {
		return left, err
	}
	for _, closing := range closed {
		left.closed[databasePageRuleGrant{PageID: closing.PageID, PrincipalID: closing.PersonID}] = closing.Role
	}
	putBack, err := rowsRulesPutBackAsk(app, workspaceID, "", "")
	for _, row := range putBack {
		key := databasePageRuleGrant{PageID: row.PageID, PrincipalID: row.PersonID}
		if left.putBack[key] = true; row.KeptAt == 0 {
			left.closed[key] = row.Role
		}
	}
	return left, err
}

func writeWorkspaceMoveRuleShares(
	app core.App, workspaceID, dataSourceID string, waiting peopleTurnedHere, left workspaceMoveLeft, write func(workspaceMoveAccessLine) error,
) error {
	shares, open := []workspaceMoveRuleShare{}, map[databasePageRuleGrant]bool{}
	if err := app.DB().NewQuery(`
		SELECT [[share]].[[page_id]], [[share]].[[principal_id]], [[share]].[[role]], [[share]].[[rule_id]], [[share]].[[created_at]]
		FROM {{leafen_database_page_rules}} [[rule]] JOIN {{leafen_page_permissions}} [[share]] ON [[share]].[[rule_id]] = [[rule]].[[id]]
		WHERE [[rule]].[[data_source_id]] = {:sourceId} AND [[share]].[[rule_id]] != '' AND [[share]].[[principal_type]] = 'user'
		ORDER BY [[share]].[[page_id]], [[share]].[[principal_id]]
	`).Bind(dbx.Params{"sourceId": dataSourceID}).All(&shares); err != nil {
		return err
	}
	for index := range shares {
		open[databasePageRuleGrant{PageID: shares[index].PageID, PrincipalID: shares[index].PersonID}] = true
		if person, asked := left.open[shares[index].PersonID]; asked {
			shares[index].Since = shares[index].CreatedAt > person.closesUntil()
		}
		if err := write(workspaceMoveAccessLine{RuleShare: &shares[index]}); err != nil {
			return err
		}
	}
	closed := map[databasePageRuleGrant]workspaceMoveRuleShare{}
	wanted, _, err := databasePageRuleGrantsWanted(app, dataSourceID, databasePageRuleScope{}, nil)
	if err != nil {
		return err
	}
	if err := eachPageRuleNotOpening(app, workspaceID, wanted, open, func(key databasePageRuleGrant, byHand bool) {
		closed[key] = workspaceMoveRuleShare{Role: left.closed[key], ByHand: byHand}
	}); err != nil {
		return err
	}
	// One that opens by a narrower rule goes as both, no wider there either.
	for key := range wanted {
		if open[key] && left.putBack[key] {
			closed[key] = workspaceMoveRuleShare{Role: left.closed[key]}
		}
	}
	if len(waiting.people)+len(waiting.makers) > 0 {
		// Whoever waits is named there by another ID yet, and by who they are
		// where the move matches them.
		if wanted, _, err = databasePageRuleGrantsWanted(app, dataSourceID, databasePageRuleScope{}, &waiting); err != nil {
			return err
		}
		named := map[string][]string{}
		for _, people := range []map[string]string{waiting.people, waiting.makers} {
			for id, account := range people {
				named[account] = append(named[account], id)
			}
		}
		if err := eachPageRuleNotOpening(app, workspaceID, wanted, open, func(key databasePageRuleGrant, byHand bool) {
			for _, id := range append(named[key.PrincipalID], key.PrincipalID) {
				closed[databasePageRuleGrant{PageID: key.PageID, PrincipalID: id}] = workspaceMoveRuleShare{Role: wanted[key].role, ByHand: byHand}
			}
		}); err != nil {
			return err
		}
	}
	for key, share := range closed {
		share.PageID, share.PersonID, share.Closed = key.PageID, key.PrincipalID, true
		if err := write(workspaceMoveAccessLine{RuleShare: &share}); err != nil {
			return err
		}
	}
	return nil
}

// eachPageRuleNotOpening gives each row the rules name an account on that
// they don't open to it, and whether a share by hand does.
func eachPageRuleNotOpening(
	app core.App, workspaceID string, wanted map[databasePageRuleGrant]databasePageRuleWanted, open map[databasePageRuleGrant]bool,
	each func(databasePageRuleGrant, bool),
) error {
	missing := map[string][]string{}
	for key := range wanted {
		if !open[key] {
			missing[key.PrincipalID] = append(missing[key.PrincipalID], key.PageID)
		}
	}
	for _, person := range slices.Sorted(maps.Keys(missing)) {
		pages, err := json.Marshal(missing[person])
		if err != nil {
			return err
		}
		rows := []struct {
			PageID string `db:"page_id"`
			ByHand bool   `db:"by_hand"`
		}{}
		if err := app.DB().NewQuery(`SELECT [[page]].[[value]] AS [[page_id]], [[page]].[[value]] IN (SELECT [[page_id]] FROM {{leafen_page_permissions}}
				WHERE +[[workspace_id]] = {:workspaceId} AND [[rule_id]] = '' AND ` + pageShareNamesAccountSQL("principalId") + `) AS [[by_hand]]
			FROM json_each({:pages}) [[page]] WHERE EXISTS (SELECT 1 FROM {{users}} WHERE [[id]] = {:principalId})`).
			Bind(dbx.Params{"pages": string(pages), "principalId": person, "workspaceId": workspaceID}).All(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			each(databasePageRuleGrant{PageID: row.PageID, PrincipalID: person}, row.ByHand)
		}
	}
	return nil
}
