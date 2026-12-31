package app

import (
	"encoding/json"
	"maps"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A database moved to another page once left its page rules behind, and with
// them what they gave as its rows changed. The update that puts them back
// where the database is (database_page_rules_follow_source_schema.go) opens
// nothing by it: whoever the rows named while the rule was out of sight
// wasn't given them by whoever wrote the name. Whom a rule would let in now,
// or let do more than they do, waits for the workspace's owner beside those
// who wait to be named as who they are (people_rule_waits.go), a line for a
// person and a database.
//
// Until the owner chooses, the rows that name them are closed to them one by
// one (page_rule_closings.go), Role what the rule would give, so the rule
// works as ever for the rest: whoever is named on a row from then on opens
// it, they too, and a row that names them no more has nothing to ask about.
// The owner opens them or leaves them closed, and can open them later in the
// same place. What a rule gives them already stays as it is meanwhile.
//
// Someone who left the workspace is named on rows closed to them as they went
// (workspace_left_members.go), and these are closed alike, with no question.

// askBeforeRulesPutBackOpen closes the rows of a data source its rules, back
// where it is, would open to someone, and has the owner asked.
func askBeforeRulesPutBackOpen(app core.App, sourceID string) error {
	wanted, workspaceID, err := databasePageRuleGrantsWanted(app, sourceID, databasePageRuleScope{}, nil)
	if err != nil || len(wanted) == 0 {
		return err
	}
	if wanted, err = withoutClosedPageRuleRows(app, sourceID, databasePageRuleScope{}, wanted); err != nil {
		return err
	}
	rows := map[string]map[string]pageAccessRole{}
	for key, want := range wanted {
		if rows[key.PrincipalID] == nil {
			rows[key.PrincipalID] = map[string]pageAccessRole{}
		}
		rows[key.PrincipalID][key.PageID] = pageAccessRoleFromTeamspaceRole(want.role)
	}
	people := slices.Sorted(maps.Keys(rows))
	reached, err := ruleReachedAccounts(app, workspaceID, people)
	if err != nil {
		return err
	}
	records, err := leftRecordsOf(app, workspaceID, people)
	if err != nil {
		return err
	}
	now, closings := time.Now().UTC().UnixMilli(), []pageRuleClosing{}
	for _, person := range people {
		if !reached[person] {
			continue
		}
		opened, err := pagesOpened(app, person, rows[person], false)
		if err != nil {
			if storageFailure(err) {
				return err
			}
			// What isn't known opens nothing either.
			app.Logger().Warn("page rules put back: what they open to someone couldn't be read, so all of it waits", "dataSourceId", sourceID, "error", err)
			opened = slices.Sorted(maps.Keys(rows[person]))
		}
		if len(opened) == 0 {
			continue
		}
		record, left := records[person]
		asks := !left || record.Way == workspaceMovedClosed
		for _, pageID := range opened {
			closing := pageRuleClosing{PageID: pageID, PersonID: person}
			if asks {
				closing.Role = wanted[databasePageRuleGrant{PageID: pageID, PrincipalID: person}].role
			}
			closings = append(closings, closing)
		}
		switch {
		case !asks:
		case record.Asks == workspaceLeftAsksClosed:
			// Asked about already, of rows a move of the workspace left closed.
			if _, err := app.DB().NewQuery(`UPDATE {{leafen_workspace_left_members}} SET [[chosen_by]] = '', [[chosen_at]] = 0
				WHERE [[workspace_id]] = {:workspaceId} AND [[user_id]] = {:userId}`).
				Bind(dbx.Params{"workspaceId": workspaceID, "userId": person}).Execute(); err != nil {
				return err
			}
		default:
			if err := keepPeopleRuleWait(app, workspaceID, peopleRuleOpening{DataSourceID: sourceID, AccountID: person}, now); err != nil {
				return err
			}
		}
	}
	return keepPageRuleClosings(app, workspaceID, closings, now)
}

// leftRecordsOf are what the workspace keeps of these people having left it.
func leftRecordsOf(app core.App, workspaceID string, people []string) (map[string]storedLeftMember, error) {
	encoded, err := json.Marshal(people)
	if err != nil {
		return nil, err
	}
	kept := []storedLeftMember{}
	if err := app.DB().NewQuery(`SELECT [[user_id]], [[left_at]], [[way]], [[asks]], [[chosen_at]], [[brought]] FROM {{leafen_workspace_left_members}}
		WHERE [[workspace_id]] = {:workspaceId} AND [[user_id]] IN (SELECT [[value]] FROM json_each({:people}))`).
		Bind(dbx.Params{"workspaceId": workspaceID, "people": string(encoded)}).All(&kept); err != nil {
		return nil, err
	}
	records := make(map[string]storedLeftMember, len(kept))
	for _, record := range kept {
		records[record.UserID] = record
	}
	return records, nil
}

// rowsRulesPutBackAskSQL are the rows closed to someone a data source's owner
// is asked about, of whoever hasn't left since.
const rowsRulesPutBackAskSQL = ` FROM {{leafen_people_rule_waits}} [[wait]]
	JOIN {{leafen_page_rule_closings}} [[closing]] ON [[closing]].[[person_id]] = [[wait]].[[account_id]]
		AND [[closing]].[[workspace_id]] = [[wait]].[[workspace_id]] AND [[closing]].[[role]] != ''
	JOIN {{leafen_database_rows}} [[row]] ON [[row]].[[id]] = [[closing]].[[page_id]] AND [[row]].[[data_source_id]] = [[wait]].[[data_source_id]]
	WHERE NOT EXISTS (SELECT 1 FROM {{leafen_workspace_left_members}} [[left]] WHERE [[left]].[[workspace_id]] = [[wait]].[[workspace_id]]
		AND [[left]].[[user_id]] = [[wait]].[[account_id]] AND ([[left]].[[way]] != '` + workspaceMovedClosed + `' OR [[left]].[[asks]] = '` + workspaceLeftAsksClosed + `'))`

// rowRulesPutBackAsk is one of them.
type rowRulesPutBackAsk struct {
	pageRuleClosing
	KeptAt int64 `db:"kept_at"`
	// Trashed is whether the row itself is in the trash.
	Trashed bool `db:"trashed"`
}

// rowsRulesPutBackAsk are those of a workspace, of one of its databases or of
// one person there.
func rowsRulesPutBackAsk(app core.App, workspaceID, sourceID, personID string) ([]rowRulesPutBackAsk, error) {
	rows := []rowRulesPutBackAsk{}
	err := app.DB().NewQuery(`SELECT [[closing]].[[page_id]], [[closing]].[[person_id]], [[closing]].[[role]], [[wait]].[[kept_at]],
			NOT (` + databaseRowNotTrashedSQL("[[closing]].[[page_id]]") + `) AS [[trashed]]` + rowsRulesPutBackAskSQL + `
			AND [[wait]].[[workspace_id]] = {:workspaceId} AND ({:sourceId} = '' OR [[wait]].[[data_source_id]] = {:sourceId})
			AND ({:personId} = '' OR [[wait]].[[account_id]] = {:personId})
		ORDER BY [[closing]].[[person_id]], [[closing]].[[page_id]]`).
		Bind(dbx.Params{"workspaceId": workspaceID, "sourceId": sourceID, "personId": personID}).All(&rows)
	return rows, err
}

// peopleRulesPutBackAsk are, of a workspace's waits, those with a row of
// theirs closed to someone by them, and whether one is out of the trash.
func peopleRulesPutBackAsk(app core.App, workspaceID string) (map[peopleRuleWaitKey]bool, error) {
	asks := map[peopleRuleWaitKey]bool{}
	some := []struct {
		SourceID  string `db:"data_source_id"`
		AccountID string `db:"account_id"`
		Out       bool   `db:"out"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[wait]].[[data_source_id]], [[wait]].[[account_id]],
			MAX(` + databaseRowNotTrashedSQL("[[closing]].[[page_id]]") + `) AS [[out]]` + rowsRulesPutBackAskSQL + `
			AND [[wait]].[[workspace_id]] = {:workspaceId} GROUP BY [[wait]].[[data_source_id]], [[wait]].[[account_id]]`).
		Bind(dbx.Params{"workspaceId": workspaceID}).All(&some); err != nil {
		return nil, err
	}
	trashed := map[string]bool{}
	for _, one := range some {
		if _, known := trashed[one.SourceID]; !known {
			var err error
			if trashed[one.SourceID], err = databaseOfSourceInTrash(app, one.SourceID); err != nil {
				return nil, err
			}
		}
		asks[peopleRuleWaitKey{one.SourceID, one.AccountID}] = one.Out && !trashed[one.SourceID]
	}
	return asks, nil
}

type peopleRuleWaitKey struct{ sourceID, accountID string }

// databaseOfSourceInTrash is whether a data source's rows are in the trash
// with it, or with the page it is on.
func databaseOfSourceInTrash(app core.App, sourceID string) (bool, error) {
	source, found, err := loadDatabasePageRuleSource(app, sourceID)
	if err != nil || !found {
		return !found, err
	}
	trashed := false
	if err := app.DB().NewQuery(`SELECT ` + dataSourceInTrashSQL("{:sourceId}")).Bind(dbx.Params{"sourceId": sourceID}).Row(&trashed); err != nil || trashed {
		return trashed, err
	}
	return pageInTrashPath(app, source.PageID)
}

// countRulesPutBackOpen adds what a database's rules open to those who wait
// over it, of the rows closed to them. One in the trash is counted once it is
// out of it, and waits meanwhile.
func countRulesPutBackOpen(app core.App, workspaceID, sourceID string, turned peopleTurnedHere, accounts map[string]bool, of func(string) *peopleRuleOpening) error {
	if len(turned.waiting) == 0 {
		return nil
	}
	closed, err := rowsRulesPutBackAsk(app, workspaceID, sourceID, "")
	if err != nil || len(closed) == 0 {
		return err
	}
	trashed, err := databaseOfSourceInTrash(app, sourceID)
	if err != nil {
		return err
	}
	wanted, _, err := databasePageRuleGrantsWanted(app, sourceID, databasePageRuleScope{people: turned.waiting}, nil)
	if err != nil {
		return err
	}
	rows := map[string]map[string]pageAccessRole{}
	for _, row := range closed {
		want, named := wanted[databasePageRuleGrant{PageID: row.PageID, PrincipalID: row.PersonID}]
		switch {
		case !named || !accounts[row.PersonID]:
		case row.Trashed || trashed:
			of(row.PersonID).Trashed = true
		default:
			if rows[row.PersonID] == nil {
				rows[row.PersonID] = map[string]pageAccessRole{}
			}
			rows[row.PersonID][row.PageID] = pageAccessRoleFromTeamspaceRole(want.role)
		}
	}
	for person, pages := range rows {
		opened, err := pagesOpened(app, person, pages, turned.asked)
		if err != nil {
			return err
		}
		of(person).Pages += len(opened)
		of(person).PutBack += len(opened)
	}
	return nil
}

// openRulesPutBack has a database's rules give someone what they do on the
// rows that waited: the owner said so, or it opens nothing any more.
func openRulesPutBack(app core.App, wait peopleRuleWait) error {
	rows, err := rowsRulesPutBackAsk(app, wait.WorkspaceID, wait.DataSourceID, wait.AccountID)
	if err != nil || len(rows) == 0 {
		return err
	}
	pages := make([]string, 0, len(rows))
	for _, row := range rows {
		pages = append(pages, row.PageID)
	}
	encoded, err := json.Marshal(pages)
	if err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`DELETE FROM {{leafen_page_rule_closings}}
		WHERE [[person_id]] = {:person} AND [[page_id]] IN (SELECT [[value]] FROM json_each({:pages}))`).
		Bind(dbx.Params{"person": wait.AccountID, "pages": string(encoded)}).Execute(); err != nil {
		return err
	}
	if err := reconcileDatabasePageRuleGrantsWithin(app, wait.DataSourceID, databasePageRuleScope{people: []string{wait.AccountID}}); err != nil {
		return err
	}
	notePageSharingChangedAfterCommit(app, wait.WorkspaceID)
	return recordDatabasePageRulesChange(app, wait.DataSourceID)
}

// databasePropertiesNamingWhoWaits are, of the data sources, the properties a
// page rule goes by that name someone on a row still closed to them, as the
// property's key then says (databasePropertiesGivingAccess).
func databasePropertiesNamingWhoWaits(app core.App, dataSourceIDs string) (map[string]map[string]bool, error) {
	named := []struct {
		SourceID   string `db:"data_source_id"`
		PropertyID string `db:"property_id"`
	}{}
	if err := app.DB().NewQuery(`SELECT DISTINCT [[rule]].[[data_source_id]], [[rule]].[[property_id]] FROM {{leafen_database_page_rules}} [[rule]]
		JOIN {{leafen_database_properties}} [[property]] ON [[property]].[[id]] = [[rule]].[[property_id]]
		WHERE [[rule]].[[data_source_id]] IN (SELECT [[value]] FROM json_each({:ids})) AND EXISTS (SELECT 1` + rowsRulesPutBackAskSQL + `
			AND [[wait]].[[data_source_id]] = [[rule]].[[data_source_id]] AND ([[property]].[[type]] != '` + graphValueTypePerson + `'
				OR EXISTS (SELECT 1 FROM {{leafen_database_row_values}} [[cell]] JOIN json_each([[cell]].[[value]]) [[person]]
					WHERE [[cell]].[[row_id]] = [[row]].[[id]] AND [[cell]].[[property_id]] = [[rule]].[[property_id]]
						AND json_valid([[cell]].[[value]]) AND [[person]].[[value]] = [[wait]].[[account_id]])))`).
		Bind(dbx.Params{"ids": dataSourceIDs}).All(&named); err != nil {
		return nil, err
	}
	waits := map[string]map[string]bool{}
	for _, one := range named {
		if waits[one.SourceID] == nil {
			waits[one.SourceID] = map[string]bool{}
		}
		waits[one.SourceID][one.PropertyID] = true
	}
	return waits, nil
}
