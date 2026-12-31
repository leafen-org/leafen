package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a data source's page rules (database_page_rules.go) give, and the
// shares that carry it.

// reconcileDatabasePageRuleGrantsOfPage keeps a row page's rule shares in
// step, for a page whose own shares changed.
func reconcileDatabasePageRuleGrantsOfPage(app core.App, pageID string) error {
	var sourceID string
	err := app.DB().NewQuery(`SELECT [[data_source_id]] FROM {{leafen_pages}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": pageID}).Row(&sourceID)
	if errors.Is(err, sql.ErrNoRows) || err == nil && sourceID == "" {
		return nil
	}
	if err != nil {
		return err
	}
	return reconcileDatabasePageRuleGrants(app, sourceID, pageID)
}

// databasePageRuleScope is whose and which of a data source's rule shares are
// meant: one row's, and these people's alone where any are given.
type databasePageRuleScope struct {
	rowID  string
	people []string
}

// params binds the scope for the statements that narrow to it.
func (scope databasePageRuleScope) params(params dbx.Params) dbx.Params {
	encoded, _ := json.Marshal(append([]string{}, scope.people...))
	params["rowId"], params["anyone"], params["people"] = scope.rowID, len(scope.people) == 0, string(encoded)
	return params
}

// inScope keeps a statement to the scope's people, named by a column.
func inScope(person string) string {
	return ` AND ({:anyone} OR ` + person + ` IN (SELECT [[value]] FROM json_each({:people})))`
}

type databasePageRuleGrant struct {
	PageID      string `db:"page_id"`
	PrincipalID string `db:"principal_id"`
}

// reconcileDatabasePageRuleGrants makes the rule shares of a data source's
// rows — or of one row — what its rules give now: each person named gets
// the widest role the rules give, unless a share given by hand is theirs or
// the row closed to them as they left the workspace (page_rule_closings.go).
func reconcileDatabasePageRuleGrants(app core.App, dataSourceID, rowID string) error {
	return reconcileDatabasePageRuleGrantsWithin(app, dataSourceID, databasePageRuleScope{rowID: rowID})
}

func reconcileDatabasePageRuleGrantsWithin(app core.App, dataSourceID string, scope databasePageRuleScope) error {
	if dataSourceID == "" {
		return nil
	}
	desired, workspaceID, err := databasePageRuleGrantsWanted(app, dataSourceID, scope, nil)
	if err != nil {
		return err
	}
	if desired, err = withoutClosedPageRuleRows(app, dataSourceID, scope, desired); err != nil || desired == nil {
		return err
	}
	existing := []struct {
		ID          string `db:"id"`
		PageID      string `db:"page_id"`
		PrincipalID string `db:"principal_id"`
		Role        string `db:"role"`
		RuleID      string `db:"rule_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[permission]].[[id]],[[permission]].[[page_id]],[[permission]].[[principal_id]],[[permission]].[[role]],[[permission]].[[rule_id]]
		FROM {{leafen_page_permissions}} [[permission]]
		JOIN {{leafen_database_page_rules}} [[rule]] ON [[rule]].[[id]]=[[permission]].[[rule_id]]
		WHERE [[permission]].[[rule_id]]!='' AND [[rule]].[[data_source_id]]={:sourceId}
			AND ({:rowId}='' OR [[permission]].[[page_id]]={:rowId})` + inScope("[[permission]].[[principal_id]]")).
		Bind(scope.params(dbx.Params{"sourceId": dataSourceID})).All(&existing); err != nil {
		return err
	}
	now, gone := time.Now().UTC().UnixMilli(), []string{}
	for _, share := range existing {
		key := databasePageRuleGrant{PageID: share.PageID, PrincipalID: share.PrincipalID}
		want, kept := desired[key]
		delete(desired, key)
		if !kept {
			gone = append(gone, share.ID)
			continue
		}
		if want.role != share.Role || want.ruleID != share.RuleID {
			if _, err := app.DB().NewQuery(`
				UPDATE {{leafen_page_permissions}} SET [[role]]={:role},[[rule_id]]={:ruleId},[[updated_at]]={:now} WHERE [[id]]={:id}
			`).Bind(dbx.Params{"role": want.role, "ruleId": want.ruleID, "now": now, "id": share.ID}).Execute(); err != nil {
				return err
			}
		}
	}
	if err := takePageRuleShares(app, gone); err != nil {
		return err
	}
	opened := []string{}
	for key, want := range desired {
		result, err := app.DB().NewQuery(`
			INSERT INTO {{leafen_page_permissions}}
				([[id]],[[workspace_id]],[[page_id]],[[principal_type]],[[principal_id]],[[role]],
				 [[created_by]],[[created_at]],[[updated_at]],[[rule_id]])
			SELECT {:id},{:workspaceId},{:pageId},'user',{:principalId},{:role},{:createdBy},{:now},{:now},{:ruleId}
			WHERE EXISTS (SELECT 1 FROM {{users}} WHERE [[id]]={:principalId}) AND ` + databasePageRuleReachesSQL + `
				AND NOT ` + databasePageSharedByHandSQL + `
			ON CONFLICT ([[page_id]],[[principal_type]],[[principal_id]]) DO NOTHING
		`).Bind(dbx.Params{
			"id": securityRandomID(), "workspaceId": workspaceID, "pageId": key.PageID, "principalId": key.PrincipalID,
			"role": want.role, "createdBy": want.createdBy, "now": now, "ruleId": want.ruleID,
		}).Execute()
		if err != nil {
			return err
		}
		if given, err := result.RowsAffected(); err != nil {
			return err
		} else if given > 0 {
			opened = append(opened, key.PrincipalID)
		}
	}
	return refuseRuleOpeningOutside(app, workspaceID, opened)
}

// leavePageRules takes from rows' pages what the page rules of the database
// they leave gave: the one they go to gives by its own as it writes them, and
// a rule's share left behind stayed, wider than the new database's at times,
// until someone took away a rule of a database the row wasn't in.
func leavePageRules(app core.App, rowIDs []string) error {
	encoded, err := json.Marshal(rowIDs)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`DELETE FROM {{leafen_page_permissions}}
		WHERE [[page_id]] IN (SELECT [[value]] FROM json_each({:rows})) AND [[rule_id]]!=''`).
		Bind(dbx.Params{"rows": string(encoded)}).Execute()
	return err
}

// databasePageSharedByHandSQL says someone gave {:principalId} a share of
// {:pageId} by hand, by their account or by an address of theirs, which the
// rules don't widen: one invited by an address to view a page went on to
// edit it as they came in, the rule's share beside the one they were given.
var databasePageSharedByHandSQL = `EXISTS (SELECT 1 FROM {{leafen_page_permissions}}
	WHERE [[page_id]]={:pageId} AND [[rule_id]]='' AND ` + pageShareNamesAccountSQL("principalId") + `)`

// databasePageRuleWanted is the share a rule gives someone on a row's page.
type databasePageRuleWanted struct{ role, ruleID, createdBy string }

// peopleTurnedHere are people about to be named as who they are here: people
// by the ID content names them by, makers the members by whom an import
// kept as who made or last changed a page (mapImportedPeoplePairs).
type peopleTurnedHere struct {
	people peopleNamedHere
	makers map[string]string
	// asked is whether there is anything to open, not how much of it.
	asked bool
	// waiting are accounts databases wait over, named there as who they are
	// already or not (page_rules_put_back.go).
	waiting []string
}

// databasePageRuleGrantsWanted is what the rules of a data source give on
// its rows' pages, within the scope, by the values and records as they are,
// the widest role for each person; nil where it has no rules. With turned,
// it is what they would give besides, to those people alone, once they are
// named so. Whatever shares by a rule, or asks what one would share, reads
// it here.
func databasePageRuleGrantsWanted(
	app core.App, dataSourceID string, scope databasePageRuleScope, turned *peopleTurnedHere,
) (map[databasePageRuleGrant]databasePageRuleWanted, string, error) {
	rules, err := loadDatabasePageRulesOfSource(app, dataSourceID)
	if err != nil || len(rules) == 0 {
		// A rule taken away took its shares with it.
		return nil, "", err
	}
	desired := map[databasePageRuleGrant]databasePageRuleWanted{}
	source, found, err := loadDatabasePageRuleSource(app, dataSourceID)
	if err != nil || !found {
		return nil, "", err
	}
	for _, rule := range rules {
		propertyType := "created_by"
		if rule.PropertyID != databasePageRuleCreator {
			if err := app.DB().NewQuery(`SELECT [[type]] FROM {{leafen_database_properties}} WHERE [[id]]={:id} AND [[data_source_id]]={:sourceId}`).
				Bind(dbx.Params{"id": rule.PropertyID, "sourceId": dataSourceID}).Row(&propertyType); errors.Is(err, sql.ErrNoRows) {
				continue
			} else if err != nil {
				return nil, "", err
			}
		}
		named, err := databasePageRuleNames(app, rule, propertyType, source, scope, turned)
		if err != nil {
			return nil, "", err
		}
		for _, key := range named {
			if _, taken := desired[key]; !taken {
				desired[key] = databasePageRuleWanted{role: rule.Role, ruleID: rule.ID, createdBy: rule.CreatedBy}
			}
		}
	}
	return desired, source.WorkspaceID, nil
}

// databasePageRuleSource is a data source as its rules give on its rows,
// where it is now.
type databasePageRuleSource struct{ ID, Owner, WorkspaceID, PageID string }

func loadDatabasePageRuleSource(app core.App, dataSourceID string) (databasePageRuleSource, bool, error) {
	source := databasePageRuleSource{ID: dataSourceID}
	found, err := queryRow(app.DB().NewQuery(`SELECT [[owner]],[[workspace_id]],[[page_id]] FROM {{leafen_data_sources}} WHERE [[id]]={:sourceId}`).
		Bind(dbx.Params{"sourceId": dataSourceID}), &source.Owner, &source.WorkspaceID, &source.PageID)
	return source, found, err
}

// databasePageRuleRowsSQL are the rows of the data source within the scope.
// They are on its page, and while a move takes the database from one page to
// another over several turns (block_move_database_transfer.go) on either:
// read by its page alone, the rows still on their way were no one's, and
// their people lost them.
const databasePageRuleRowsSQL = `[[row]].[[owner]]={:owner} AND [[row]].[[data_source_id]]={:sourceId}
	AND [[row]].[[page_id]] IN (SELECT {:pageId}
		UNION SELECT [[source_page_id]] FROM {{leafen_block_move_jobs}}
			WHERE [[destination_page_id]]={:pageId} AND [[phase]] IN ('moving','rolling_back') AND [[operation]]='move'
		UNION SELECT [[destination_page_id]] FROM {{leafen_block_move_jobs}}
			WHERE [[source_page_id]]={:pageId} AND [[phase]] IN ('moving','rolling_back') AND [[operation]]='move')`

// databasePageRuleRowSQL is the one row of a scope that names one.
const databasePageRuleRowSQL = `[[row]].[[id]]={:rowId} AND [[row]].[[data_source_id]]={:sourceId}`

// databasePageRuleNames are whom a rule's property names on the rows' pages,
// or, with turned, whom it would name besides.
func databasePageRuleNames(
	app core.App, rule storedDatabasePageRule, propertyType string, source databasePageRuleSource, scope databasePageRuleScope, turned *peopleTurnedHere,
) ([]databasePageRuleGrant, error) {
	named := []databasePageRuleGrant{}
	params := scope.params(dbx.Params{"owner": source.Owner, "pageId": source.PageID, "sourceId": source.ID, "propertyId": rule.PropertyID})
	rows := databasePageRuleRowsSQL
	if scope.rowID != "" {
		rows = databasePageRuleRowSQL
	}
	made := propertyType == "created_by" || propertyType == "last_edited_by"
	switch {
	case made && turned == nil:
		err := app.DB().NewQuery(`
				SELECT [[row]].[[id]] AS [[page_id]],[[page]].[[` + propertyType + `]] AS [[principal_id]]
				FROM {{leafen_database_rows}} [[row]] JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]]=[[row]].[[id]]
				WHERE ` + rows + ` AND [[page]].[[` + propertyType + `]]!=''` + inScope("[[page]].[["+propertyType+"]]")).Bind(params).All(&named)
		return named, err
	case made:
		return databasePageRuleMakersTurned(app, propertyType, rows, params, turned.makers)
	case propertyType != "person":
		return named, nil
	case turned == nil:
		err := app.DB().NewQuery(`
			SELECT [[row]].[[id]] AS [[page_id]],[[person]].[[value]] AS [[principal_id]]
			FROM {{leafen_database_rows}} [[row]]
			JOIN {{leafen_database_row_values}} [[cell]] ON [[cell]].[[row_id]]=[[row]].[[id]] AND [[cell]].[[property_id]]={:propertyId}
				AND json_valid([[cell]].[[value]]) AND json_type([[cell]].[[value]])='array'
			JOIN json_each([[cell]].[[value]]) [[person]]
			WHERE ` + rows + ` AND [[person]].[[type]]='text'` + inScope("[[person]].[[value]]")).Bind(params).All(&named)
		return named, err
	case len(turned.people) == 0:
		return named, nil
	}
	cells := []struct {
		PageID string `db:"page_id"`
		Value  string `db:"value"`
	}{}
	if err := app.DB().NewQuery(`
			SELECT [[row]].[[id]] AS [[page_id]],[[cell]].[[value]] FROM {{leafen_database_rows}} [[row]]
			JOIN {{leafen_database_row_values}} [[cell]] ON [[cell]].[[row_id]]=[[row]].[[id]] AND [[cell]].[[property_id]]={:propertyId}
			WHERE ` + rows + ` AND [[cell]].[[type]]='` + graphValueTypePerson + `' AND ` + turned.people.markedSQL("[[cell]].[[value]]")).Bind(params).All(&cells); err != nil {
		return nil, err
	}
	for _, cell := range cells {
		written, err := turned.people.stored("", cell.Value, false)
		if err != nil {
			return nil, err
		}
		before := storedPersonIDs(cell.Value)
		for _, id := range storedPersonIDs(written) {
			if !slices.Contains(before, id) {
				named = append(named, databasePageRuleGrant{PageID: cell.PageID, PrincipalID: id})
			}
		}
	}
	return named, nil
}

// databasePageRuleMakersTurned are the rows' pages an import kept someone as
// the maker or the last editor of, by who they are here: the last editor
// while that edit stands.
func databasePageRuleMakersTurned(app core.App, propertyType, rows string, params dbx.Params, makers map[string]string) ([]databasePageRuleGrant, error) {
	named := []databasePageRuleGrant{}
	if len(makers) == 0 {
		return named, nil
	}
	encoded, err := json.Marshal(makers)
	if err != nil {
		return nil, err
	}
	params["makers"] = string(encoded)
	source, stands := "created_source", ""
	if propertyType == "last_edited_by" {
		source, stands = "edited_source", " AND "+importedPersonEditStandsSQL
	}
	err = app.DB().NewQuery(`
		SELECT [[row]].[[id]] AS [[page_id]],[[maker]].[[value]] AS [[principal_id]]
		FROM {{leafen_database_rows}} [[row]] JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]]=[[row]].[[id]]
		JOIN {{leafen_notion_imported_authors}} [[authors]] ON [[authors]].[[page_id]]=[[row]].[[id]]
		JOIN json_each({:makers}) [[maker]] ON [[maker]].[[key]]=[[authors]].[[` + source + `]]
		WHERE ` + rows + stands).Bind(params).All(&named)
	return named, err
}

// storedPersonIDs are the IDs a stored person value holds as such.
func storedPersonIDs(value string) []string {
	items, ids := []any{}, []string{}
	if json.Unmarshal([]byte(value), &items) != nil {
		return ids
	}
	for _, item := range items {
		if id, ok := item.(string); ok {
			ids = append(ids, id)
		}
	}
	return ids
}
