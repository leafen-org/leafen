package app

import (
	"encoding/json"
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A row that went to another database, or out of any, once kept what the
// page rules of the one it left had given (leavePageRules), and those shares
// stand still: wider than the rules of where the row is at times, and gone
// without a word as soon as a rule of the database it isn't in any more
// changes. No update takes them, for whoever they open the row to is in the
// workspace and may be at work there. The workspace's owner is shown them
// beside the pages of those who left (left_people_pages.go) and closes them
// or makes them shares given by hand, which no rule takes.
//
// Whatever ends such a share, the owner's choice or the old rule, the rules
// of the database the row is in now stand in its place at once where they
// name the person too, and open it no wider than it was.

// leftPersonRowsMoved is the way of a line the owner is shown about someone
// who hasn't left (leftPersonPagesWire.Way).
const leftPersonRowsMoved = "rows"

const (
	strayPageRuleSharesClosedAction = "database.page_rule.rows_closed"
	strayPageRuleSharesKeptAction   = "database.page_rule.rows_kept"
)

// strayPageRuleSharesSQL are the shares by a rule of a database the row isn't
// in, but for whoever left and is asked about for all their shares by rules.
const strayPageRuleSharesSQL = ` FROM {{leafen_page_permissions}} [[share]]
	JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[share]].[[page_id]]
	LEFT JOIN {{leafen_database_page_rules}} [[given]] ON [[given]].[[id]] = [[share]].[[rule_id]]
	WHERE [[share]].[[rule_id]] != '' AND [[share]].[[principal_type]] = 'user' AND [[page]].[[data_source_id]] != COALESCE([[given]].[[data_source_id]], '-')
		AND NOT EXISTS (SELECT 1 FROM {{leafen_database_rows}} [[row]]
			WHERE [[row]].[[id]] = [[share]].[[page_id]] AND [[row]].[[data_source_id]] = [[given]].[[data_source_id]])`

const strayPageRuleSharesAskedSQL = strayPageRuleSharesSQL + ` AND [[share]].[[workspace_id]] = {:workspaceId}
	AND NOT EXISTS (SELECT 1 FROM {{leafen_workspace_left_members}} [[left]] WHERE [[left]].[[workspace_id]] = {:workspaceId}
		AND [[left]].[[user_id]] = [[share]].[[principal_id]] AND [[left]].[[asks]] = 'open')`

// strayPageRuleShare is one, with the database its row is in now, "" for
// none.
type strayPageRuleShare struct {
	pageRuleShare
	SourceID string `db:"source_id"`
}

const strayPageRuleShareColumns = `SELECT [[share]].[[id]], [[share]].[[page_id]], [[share]].[[principal_id]], [[share]].[[role]], [[share]].[[created_at]],
	[[page]].[[data_source_id]] AS [[source_id]]`

// countPeopleWithStrayRuleShares is how many people the owner has yet to
// choose about.
func countPeopleWithStrayRuleShares(app core.App, workspaceID string) (int, error) {
	count := 0
	err := app.DB().NewQuery(`SELECT COUNT(DISTINCT [[share]].[[principal_id]])` + strayPageRuleSharesAskedSQL).
		Bind(dbx.Params{"workspaceId": workspaceID}).Row(&count)
	return count, err
}

// strayPageRuleShareCounts are those people and their pages.
func strayPageRuleShareCounts(app core.App, workspaceID string) ([]storedStrayPeople, error) {
	people := []storedStrayPeople{}
	err := app.DB().NewQuery(`SELECT [[share]].[[principal_id]] AS [[user_id]], COUNT(*) AS [[pages]]` + strayPageRuleSharesAskedSQL + `
		GROUP BY [[share]].[[principal_id]] ORDER BY COUNT(*) DESC, [[share]].[[principal_id]]`).
		Bind(dbx.Params{"workspaceId": workspaceID}).All(&people)
	return people, err
}

type storedStrayPeople struct {
	UserID string `db:"user_id"`
	Pages  int    `db:"pages"`
}

// chooseStrayPageRuleShares does what the owner chose about someone's, and
// says how many pages it was.
func chooseStrayPageRuleShares(app core.App, workspaceID, userID, action string, shown *int) (int, error) {
	shares := []strayPageRuleShare{}
	if err := app.DB().NewQuery(strayPageRuleShareColumns + strayPageRuleSharesAskedSQL + ` AND [[share]].[[principal_id]] = {:userId}`).
		Bind(dbx.Params{"workspaceId": workspaceID, "userId": userID}).All(&shares); err != nil {
		return 0, err
	}
	if len(shares) == 0 {
		return 0, refuse(errImportedPeopleMappingFailed, "userId names no one with pages to choose about: the list of waits gives who does, under left")
	}
	if shown == nil || *shown != len(shares) {
		return 0, errLeftPersonPagesChanged
	}
	defer notePageSharingChangedAfterCommit(app, workspaceID)
	if action == leftPersonPagesClose {
		return len(shares), endStrayPageRuleShares(app, shares)
	}
	ids := make([]string, 0, len(shares))
	for _, share := range shares {
		ids = append(ids, share.ID)
	}
	return len(shares), keepPageRuleSharesByHand(app, ids)
}

// keepPageRuleSharesByHand makes shares a rule gave ones given by hand.
func keepPageRuleSharesByHand(app core.App, ids []string) error {
	for part := range slices.Chunk(ids, pageRuleRowsAtOnce) {
		encoded, err := json.Marshal(part)
		if err != nil {
			return err
		}
		if _, err := app.DB().NewQuery(`UPDATE {{leafen_page_permissions}} SET [[rule_id]] = '' WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))`).
			Bind(dbx.Params{"ids": string(encoded)}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// takePageRuleShares takes back shares a rule gave that it gives no more.
func takePageRuleShares(app core.App, ids []string) error {
	strays := []strayPageRuleShare{}
	for part := range slices.Chunk(ids, pageRuleRowsAtOnce) {
		encoded, err := json.Marshal(part)
		if err != nil {
			return err
		}
		some := []strayPageRuleShare{}
		if err := app.DB().NewQuery(strayPageRuleShareColumns + strayPageRuleSharesSQL + ` AND [[share]].[[id]] IN (SELECT [[value]] FROM json_each({:ids}))`).
			Bind(dbx.Params{"ids": string(encoded)}).All(&some); err != nil {
			return err
		}
		strays = append(strays, some...)
	}
	if len(strays) > 0 {
		stray := map[string]bool{}
		for _, share := range strays {
			stray[share.ID] = true
		}
		ids = slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return stray[id] })
		if err := endStrayPageRuleShares(app, strays); err != nil {
			return err
		}
	}
	return deletePageRuleShares(app, ids)
}

// endStrayPageRuleShares ends these: a row's own database's rules give in
// their place what they do, or as much of it as was open, by hand.
func endStrayPageRuleShares(app core.App, strays []strayPageRuleShare) error {
	bySource := map[string][]strayPageRuleShare{}
	for _, share := range strays {
		bySource[share.SourceID] = append(bySource[share.SourceID], share)
	}
	gone, byHand := []string{}, []string{}
	for _, sourceID := range slices.Sorted(maps.Keys(bySource)) {
		scope, wanted := databasePageRuleScope{}, map[databasePageRuleGrant]databasePageRuleWanted{}
		for _, share := range bySource[sourceID] {
			if !slices.Contains(scope.people, share.UserID) {
				scope.people = append(scope.people, share.UserID)
			}
		}
		if sourceID != "" {
			var err error
			if wanted, _, err = databasePageRuleGrantsWanted(app, sourceID, scope, nil); err != nil {
				return err
			}
			if wanted, err = withoutClosedPageRuleRows(app, sourceID, scope, wanted); err != nil {
				return err
			}
		}
		for _, share := range bySource[sourceID] {
			want, named := wanted[databasePageRuleGrant{PageID: share.PageID, PrincipalID: share.UserID}]
			switch {
			case !named:
				gone = append(gone, share.ID)
			case pageAccessRoleFromTeamspaceRole(want.role) > pageAccessRoleFromTeamspaceRole(share.Role):
				byHand = append(byHand, share.ID)
			default:
				if _, err := app.DB().NewQuery(`UPDATE {{leafen_page_permissions}} SET [[rule_id]] = {:ruleId}, [[role]] = {:role} WHERE [[id]] = {:id}`).
					Bind(dbx.Params{"id": share.ID, "ruleId": want.ruleID, "role": want.role}).Execute(); err != nil {
					return err
				}
			}
		}
	}
	if err := keepPageRuleSharesByHand(app, byHand); err != nil {
		return err
	}
	return deletePageRuleShares(app, gone)
}
