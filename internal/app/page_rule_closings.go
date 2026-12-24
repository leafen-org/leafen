package app

import (
	"encoding/json"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a database's page rules gave someone closes as they leave the
// workspace or are taken out of it: their shares by a rule go, in the same
// write, and only what was shared with them by hand stays, as the window
// that asks says. The shares going isn't enough by itself. One who keeps a
// page shared by hand is a guest, whom rules reach, so whoever next changed
// a row naming them opened it to them again. So each row the rules name them
// on stays closed to them until something says otherwise: they are a member
// again, which gives them what the rules do at once; the row stops naming
// them, and naming them anew is someone's choice; or the workspace's owner
// opens the rows an update closed (left_people_pages.go). A row that names
// them only after they left was never closed. The rows a rule didn't open to
// someone where a workspace moved from are closed to them here alike, by the
// ID they go by until they are matched to an account
// (workspace_move_rules_in.go).

const pageRuleClosingsTable = "leafen_page_rule_closings"

// ensurePageRuleClosingsTable makes the table of rows closed to whom: Role is
// what a rule's share let them do there, "" where they had none, and NamedBy
// the ID the row names them by yet, for someone a move brought by name.
func ensurePageRuleClosingsTable(app core.App) error {
	for _, statement := range []string{
		`CREATE TABLE {{leafen_page_rule_closings}} (
			[[page_id]] TEXT NOT NULL REFERENCES {{leafen_pages}} ([[id]]) ON DELETE CASCADE,
			[[person_id]] TEXT NOT NULL CHECK (length([[person_id]]) BETWEEN 1 AND 255),
			[[workspace_id]] TEXT NOT NULL REFERENCES {{leafen_workspaces}} ([[id]]) ON DELETE CASCADE,
			[[role]] TEXT NOT NULL DEFAULT '' CHECK ([[role]] IN ('', 'view', 'comment', 'edit')),
			[[named_by]] TEXT NOT NULL DEFAULT '',
			[[closed_at]] INTEGER NOT NULL CHECK ([[closed_at]] > 0),
			PRIMARY KEY ([[page_id]], [[person_id]])
		)`,
		`CREATE INDEX {{idx_leafen_page_rule_closings_person}} ON {{leafen_page_rule_closings}} ([[person_id]], [[workspace_id]])`,
		`CREATE INDEX {{idx_leafen_page_rule_closings_workspace}} ON {{leafen_page_rule_closings}} ([[workspace_id]])`,
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	return trackInstanceProductExportSourceRevisions(app, pageRuleClosingsTable)
}

// pageRuleRowsAtOnce is how many rows one statement closes or opens.
const pageRuleRowsAtOnce = 2000

// pageRuleShare is a share a rule gave.
type pageRuleShare struct {
	ID        string `db:"id"`
	PageID    string `db:"page_id"`
	UserID    string `db:"principal_id"`
	Role      string `db:"role"`
	CreatedAt int64  `db:"created_at"`
}

// loadPageRuleShares are the shares a workspace's rules gave these people.
func loadPageRuleShares(app core.App, workspaceID string, people []string) ([]pageRuleShare, error) {
	encoded, err := json.Marshal(people)
	if err != nil {
		return nil, err
	}
	shares := []pageRuleShare{}
	err = app.DB().NewQuery(`SELECT [[id]], [[page_id]], [[principal_id]], [[role]], [[created_at]] FROM {{leafen_page_permissions}}
		WHERE [[workspace_id]] = {:workspaceId} AND [[principal_type]] = 'user'
			AND [[principal_id]] IN (SELECT [[value]] FROM json_each({:people})) AND [[rule_id]] != ''`).
		Bind(dbx.Params{"workspaceId": workspaceID, "people": string(encoded)}).All(&shares)
	return shares, err
}

// pageRuleRowsClosing are the rows to close to people who left: how many of
// each person's were open to them, the closings to keep and the shares to go.
type pageRuleRowsClosing struct {
	open     map[string]int
	closings []pageRuleClosing
	gone     []string
}

// closePageRuleRows closes to these people the rows a workspace's rules name
// them on (pageRuleRowsToClose).
func closePageRuleRows(app core.App, workspaceID string, left map[string]int64, now int64) error {
	rows, err := pageRuleRowsToClose(app, workspaceID, left)
	if err != nil {
		return err
	}
	if err := keepPageRuleClosings(app, workspaceID, rows.closings, now); err != nil {
		return err
	}
	return deletePageRuleShares(app, rows.gone)
}

// pageRuleRowsToClose are the rows a workspace's rules name these people on,
// but for one whose rule's share is later than when they left: it was named
// after.
func pageRuleRowsToClose(app core.App, workspaceID string, left map[string]int64) (pageRuleRowsClosing, error) {
	rows := pageRuleRowsClosing{open: map[string]int{}}
	people := make([]string, 0, len(left))
	for id := range left {
		people = append(people, id)
	}
	slices.Sort(people)
	shares, err := loadPageRuleShares(app, workspaceID, people)
	if err != nil {
		return rows, err
	}
	databases, err := ruledDatabases(app, workspaceID)
	if err != nil {
		return rows, err
	}
	held := map[databasePageRuleGrant]pageRuleShare{}
	for _, share := range shares {
		held[databasePageRuleGrant{PageID: share.PageID, PrincipalID: share.UserID}] = share
		if share.CreatedAt <= left[share.UserID] {
			rows.gone = append(rows.gone, share.ID)
			rows.open[share.UserID]++
		}
	}
	for _, database := range databases {
		wanted, _, err := databasePageRuleGrantsWanted(app, database.id, databasePageRuleScope{people: people}, nil)
		if err != nil {
			return rows, err
		}
		for key := range wanted {
			share, has := held[key]
			if has && share.CreatedAt > left[key.PrincipalID] {
				continue
			}
			rows.closings = append(rows.closings, pageRuleClosing{PageID: key.PageID, PersonID: key.PrincipalID, Role: share.Role})
		}
	}
	return rows, nil
}

// pageRuleClosing is a row closed to someone.
type pageRuleClosing struct {
	PageID   string `db:"page_id" json:"p"`
	PersonID string `db:"person_id" json:"u"`
	Role     string `db:"role" json:"r"`
	NamedBy  string `db:"named_by" json:"n"`
}

func keepPageRuleClosings(app core.App, workspaceID string, closings []pageRuleClosing, now int64) error {
	for part := range slices.Chunk(closings, pageRuleRowsAtOnce) {
		encoded, err := json.Marshal(part)
		if err != nil {
			return err
		}
		if _, err := app.DB().NewQuery(`
			INSERT INTO {{leafen_page_rule_closings}} ([[page_id]], [[person_id]], [[workspace_id]], [[role]], [[named_by]], [[closed_at]])
			SELECT json_extract([[value]], '$.p'), json_extract([[value]], '$.u'), {:workspaceId}, json_extract([[value]], '$.r'),
				json_extract([[value]], '$.n'), {:now}
			FROM json_each({:closings}) WHERE true
			ON CONFLICT ([[page_id]], [[person_id]]) DO UPDATE SET [[role]] = excluded.[[role]], [[named_by]] = excluded.[[named_by]],
				[[closed_at]] = excluded.[[closed_at]]
		`).Bind(dbx.Params{"workspaceId": workspaceID, "now": now, "closings": string(encoded)}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

func deletePageRuleShares(app core.App, ids []string) error {
	for part := range slices.Chunk(ids, pageRuleRowsAtOnce) {
		encoded, err := json.Marshal(part)
		if err != nil {
			return err
		}
		if _, err := app.DB().NewQuery(`DELETE FROM {{leafen_page_permissions}} WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))`).
			Bind(dbx.Params{"ids": string(encoded)}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// withoutClosedPageRuleRows leaves out of what the rules give within a scope
// the rows closed to someone, and forgets a row closed to someone the rules
// don't name on it any more: but one a move brought by name, whom the row
// names by that until they are named as who they are.
func withoutClosedPageRuleRows(
	app core.App, dataSourceID string, scope databasePageRuleScope, desired map[databasePageRuleGrant]databasePageRuleWanted,
) (map[databasePageRuleGrant]databasePageRuleWanted, error) {
	if desired == nil && scope.rowID != "" {
		return nil, nil
	}
	closed := []pageRuleClosing{}
	from := `{{leafen_page_rule_closings}} [[closing]] JOIN {{leafen_database_rows}} [[row]] ON [[row]].[[id]] = [[closing]].[[page_id]]
		WHERE [[closing]].[[page_id]] = {:rowId} AND [[row]].[[data_source_id]] = {:sourceId}`
	if scope.rowID == "" {
		from = `{{leafen_data_sources}} [[source]]
			CROSS JOIN {{leafen_database_rows}} [[row]] ON [[row]].[[owner]] = [[source]].[[owner]] AND [[row]].[[page_id]] = [[source]].[[page_id]]
				AND [[row]].[[data_source_id]] = [[source]].[[id]]
			CROSS JOIN {{leafen_page_rule_closings}} [[closing]] ON [[closing]].[[page_id]] = [[row]].[[id]]
			WHERE [[source]].[[id]] = {:sourceId}`
	}
	if err := app.DB().NewQuery(`SELECT [[closing]].[[page_id]], [[closing]].[[person_id]], [[closing]].[[named_by]] FROM ` + from +
		inScope("[[closing]].[[person_id]]")).Bind(scope.params(dbx.Params{"sourceId": dataSourceID})).All(&closed); err != nil {
		return nil, err
	}
	for _, closing := range closed {
		key, change := databasePageRuleGrant{PageID: closing.PageID, PrincipalID: closing.PersonID}, ""
		_, named := desired[key]
		delete(desired, key)
		switch {
		case desired == nil, !named && closing.NamedBy == "":
			change = `DELETE FROM {{leafen_page_rule_closings}}`
		case named && closing.NamedBy != "" && closing.NamedBy != closing.PersonID:
			change = `UPDATE {{leafen_page_rule_closings}} SET [[named_by]] = ''`
		default:
			continue
		}
		if _, err := app.DB().NewQuery(change + ` WHERE [[page_id]] = {:pageId} AND [[person_id]] = {:personId}`).
			Bind(dbx.Params{"pageId": closing.PageID, "personId": closing.PersonID}).Execute(); err != nil {
			return nil, err
		}
	}
	return desired, nil
}

// openPageRuleRowsAgain opens to someone the rows closed to them that were
// open before, each as it was, where a rule still names them there, no other
// share is theirs and the row isn't in the trash; counting only, it says how
// many those are. The shares are from the moment given, that they left: they
// aren't of someone named there since.
func openPageRuleRowsAgain(app core.App, workspaceID, userID string, from int64, count bool) (int, error) {
	closed := []struct {
		PageID string `db:"page_id"`
		Role   string `db:"role"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[page_id]], [[role]] FROM {{leafen_page_rule_closings}}
		WHERE [[person_id]] = {:userId} AND [[workspace_id]] = {:workspaceId} AND [[role]] != ''`).
		Bind(dbx.Params{"workspaceId": workspaceID, "userId": userID}).All(&closed); err != nil || len(closed) == 0 {
		return 0, err
	}
	databases, err := ruledDatabases(app, workspaceID)
	if err != nil {
		return 0, err
	}
	type opening struct {
		ID        string `json:"i"`
		PageID    string `json:"p"`
		Role      string `json:"r"`
		RuleID    string `json:"l"`
		CreatedBy string `json:"b"`
	}
	roles, openings := map[string]string{}, []opening{}
	for _, one := range closed {
		roles[one.PageID] = one.Role
	}
	for _, database := range databases {
		wanted, _, err := databasePageRuleGrantsWanted(app, database.id, databasePageRuleScope{people: []string{userID}}, nil)
		if err != nil {
			return 0, err
		}
		for key, want := range wanted {
			if role := roles[key.PageID]; role != "" {
				openings = append(openings, opening{ID: securityRandomID(), PageID: key.PageID, Role: role, RuleID: want.ruleID, CreatedBy: want.createdBy})
			}
		}
	}
	opened := 0
	for part := range slices.Chunk(openings, pageRuleRowsAtOnce) {
		encoded, err := json.Marshal(part)
		if err != nil {
			return 0, err
		}
		params := dbx.Params{"workspaceId": workspaceID, "principalId": userID, "from": from, "now": time.Now().UTC().UnixMilli(), "openings": string(encoded)}
		those := ` FROM json_each({:openings}) [[opening]] WHERE NOT EXISTS (SELECT 1 FROM {{leafen_page_permissions}}
			WHERE [[page_id]] = json_extract([[opening]].[[value]], '$.p') AND ` + pageShareNamesAccountSQL("principalId") + `)
			AND NOT EXISTS (SELECT 1 FROM {{leafen_database_row_trash}} WHERE [[row_id]] = json_extract([[opening]].[[value]], '$.p'))`
		if count {
			some := 0
			if err := app.DB().NewQuery(`SELECT COUNT(*)` + those).Bind(params).Row(&some); err != nil {
				return 0, err
			}
			opened += some
			continue
		}
		result, err := app.DB().NewQuery(`
			INSERT INTO {{leafen_page_permissions}}
				([[id]], [[workspace_id]], [[page_id]], [[principal_type]], [[principal_id]], [[role]], [[created_by]], [[created_at]], [[updated_at]], [[rule_id]])
			SELECT json_extract([[opening]].[[value]], '$.i'), {:workspaceId}, json_extract([[opening]].[[value]], '$.p'), 'user', {:principalId},
				json_extract([[opening]].[[value]], '$.r'), json_extract([[opening]].[[value]], '$.b'), {:from}, {:now}, json_extract([[opening]].[[value]], '$.l')` + those + `
			ON CONFLICT ([[page_id]], [[principal_type]], [[principal_id]]) DO NOTHING`).Bind(params).Execute()
		if err != nil {
			return 0, err
		}
		some, err := result.RowsAffected()
		if err != nil {
			return 0, err
		}
		opened += int(some)
	}
	if count {
		return opened, nil
	}
	if _, err := app.DB().NewQuery(`DELETE FROM {{leafen_page_rule_closings}}
		WHERE [[person_id]] = {:userId} AND [[workspace_id]] = {:workspaceId} AND [[role]] != ''
			AND [[page_id]] NOT IN (SELECT [[row_id]] FROM {{leafen_database_row_trash}})`).
		Bind(dbx.Params{"workspaceId": workspaceID, "userId": userID}).Execute(); err != nil {
		return 0, err
	}
	notePageSharingChangedAfterCommit(app, workspaceID)
	return opened, nil
}
