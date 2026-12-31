package app

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Naming someone who has been here for a while as who they are, where an
// earlier version left them named by their invitation or by where they came
// from, can open pages to them: a database's page rules share each row's
// page with whom it names, or with who made it (database_page_rules.go). An
// update opens nothing by itself. Where it would, the database waits for the
// workspace's owner: the person stays named there as they were, and so does
// what writes them there, until the owner has seen whose and how many pages
// it opens and chosen (people_rule_wait_choices.go). Someone who comes in
// now is named at once, as the rules' owner means them to be, and so is
// whoever a person matches or writes themselves. Whom rows name as who they
// are already waits here too, over the rules an update puts back on a database
// (page_rules_put_back.go).
//
// What isn't known waits too: a workspace whose pages couldn't be counted
// waits whole.

const peopleRuleWaitsTable = "leafen_people_rule_waits"

func ensureNativePeopleRuleWaitsSchema(app core.App) error {
	for _, statement := range []string{
		`CREATE TABLE {{leafen_people_rule_waits}} (
			[[workspace_id]] TEXT NOT NULL REFERENCES {{leafen_workspaces}} ([[id]]) ON DELETE CASCADE,
			[[data_source_id]] TEXT NOT NULL CHECK (length([[data_source_id]]) BETWEEN 1 AND 255),
			[[account_id]] TEXT NOT NULL REFERENCES {{users}} ([[id]]) ON DELETE CASCADE,
			[[everywhere]] INTEGER NOT NULL DEFAULT 0 CHECK ([[everywhere]] IN (0, 1)),
			[[kept_by]] TEXT NOT NULL DEFAULT '',
			[[kept_at]] INTEGER NOT NULL DEFAULT 0 CHECK ([[kept_at]] >= 0),
			[[created_at]] INTEGER NOT NULL CHECK ([[created_at]] > 0),
			PRIMARY KEY ([[workspace_id]], [[data_source_id]], [[account_id]])
		)`,
		`CREATE INDEX {{idx_leafen_people_rule_waits_account}} ON {{leafen_people_rule_waits}} ([[account_id]])`,
	} {
		if _, err := app.DB().NewQuery(statement).Execute(); err != nil {
			return err
		}
	}
	if err := trackInstanceProductExportSourceRevisions(app, peopleRuleWaitsTable); err != nil {
		return err
	}
	return validateNativePeopleRuleWaitsSchema(app)
}

func validateNativePeopleRuleWaitsSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_people_rule_waits')
		WHERE [[name]] IN ('workspace_id', 'data_source_id', 'account_id', 'everywhere', 'kept_by', 'kept_at', 'created_at') AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 7 || !app.HasTable(importedPeoplePairsTable) || !app.HasTable("leafen_people_value_invitees") {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid)
	}
	return nil
}

// peopleRuleWait is a database waiting for its workspace's owner over
// someone. Everywhere says an automation of it writes people there from what
// other properties say, or from who made a page: all that names them as a
// person waits with it, wherever it is.
type peopleRuleWait struct {
	WorkspaceID  string `db:"workspace_id"`
	DataSourceID string `db:"data_source_id"`
	AccountID    string `db:"account_id"`
	Everywhere   bool   `db:"everywhere"`
	KeptAt       int64  `db:"kept_at"`
}

// peopleRuleWaiting is what waits in a workspace, by account.
type peopleRuleWaiting map[string]*accountRuleWaiting

type accountRuleWaiting struct {
	everywhere bool
	databases  map[string]bool
	// marks are the databases and their person properties, by whose IDs a
	// button, a template or a view names what it writes or reads there.
	marks []string
}

func loadPeopleRuleWaits(app core.App, workspaceID string) ([]peopleRuleWait, error) {
	waits := []peopleRuleWait{}
	err := app.DB().NewQuery(`SELECT [[workspace_id]], [[data_source_id]], [[account_id]], [[everywhere]], [[kept_at]]
		FROM {{leafen_people_rule_waits}} WHERE [[workspace_id]] = {:workspaceId} ORDER BY [[account_id]], [[data_source_id]]`).
		Bind(dbx.Params{"workspaceId": workspaceID}).All(&waits)
	return waits, err
}

// loadPeopleRuleWaiting is what waits in the workspace, or nil for nothing.
func loadPeopleRuleWaiting(app core.App, workspaceID string) (peopleRuleWaiting, error) {
	waits, err := loadPeopleRuleWaits(app, workspaceID)
	if err != nil || len(waits) == 0 {
		return nil, err
	}
	waiting := peopleRuleWaiting{}
	for _, wait := range waits {
		account := waiting[wait.AccountID]
		if account == nil {
			account = &accountRuleWaiting{databases: map[string]bool{}}
			waiting[wait.AccountID] = account
		}
		account.everywhere = account.everywhere || wait.Everywhere
		account.databases[wait.DataSourceID] = true
		marks, err := personPropertyIDs(app, wait.DataSourceID)
		if err != nil {
			return nil, err
		}
		account.marks = append(append(account.marks, wait.DataSourceID), marks...)
	}
	return waiting, nil
}

func personPropertyIDs(app core.App, dataSourceID string) ([]string, error) {
	ids := []string{}
	err := app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_database_properties}} WHERE [[data_source_id]] = {:id} AND [[type]] = '` + graphValueTypePerson + `' ORDER BY [[id]]`).
		Bind(dbx.Params{"id": dataSourceID}).Column(&ids)
	return ids, err
}

// without leaves out of the people those the check says wait.
func (waiting peopleRuleWaiting) without(people peopleNamedHere, waits func(*accountRuleWaiting) bool) peopleNamedHere {
	left := people
	for id, here := range people {
		if account := waiting[here]; account == nil || !waits(account) {
			continue
		}
		if len(left) == len(people) {
			left = maps.Clone(people)
		}
		delete(left, id)
	}
	return left
}

// inText is whom a stored text that isn't words — a button, an automation, a
// template, a view — may name anew: no one who waits in a database it names.
func (waiting peopleRuleWaiting) inText(people peopleNamedHere, text string) peopleNamedHere {
	return waiting.without(people, func(account *accountRuleWaiting) bool {
		return account.everywhere || slices.ContainsFunc(account.marks, func(mark string) bool { return strings.Contains(text, mark) })
	})
}

// inDatabase is whom a person value of the database's rows may name anew.
func (waiting peopleRuleWaiting) inDatabase(people peopleNamedHere, dataSourceID string) peopleNamedHere {
	return waiting.without(people, func(account *accountRuleWaiting) bool {
		return account.everywhere || account.databases[dataSourceID]
	})
}

// inKept is whom what is kept to be brought back may name anew: where it
// goes back to isn't asked, so whoever waits anywhere waits there.
func (waiting peopleRuleWaiting) inKept(people peopleNamedHere) peopleNamedHere {
	return waiting.without(people, func(*accountRuleWaiting) bool { return true })
}

// makerWaitsSQL is, in a query, whether the page's database waits over the
// account an import's maker or editor is paired with.
func makerWaitsSQL(page, account string) string {
	return `EXISTS (SELECT 1 FROM {{leafen_people_rule_waits}} AS [[wait]] WHERE [[wait]].[[workspace_id]] = {:workspaceId}
		AND [[wait]].[[account_id]] = ` + account + ` AND ([[wait]].[[everywhere]] = 1 OR [[wait]].[[data_source_id]] = ` + page + `.[[data_source_id]]))`
}

// holdPeopleRuleOpenings has the databases wait where naming who is here
// already would open pages: an update's own step, before the server's
// runners name anyone.
func holdPeopleRuleOpenings(app core.App) error {
	return holdPeopleRuleOpeningsIn(app, nil)
}

// holdPeopleRuleOpeningsIn is that of these data sources alone, where any are
// given.
func holdPeopleRuleOpeningsIn(app core.App, sourceIDs []string) error {
	turned, err := peopleAnUpdateTurns(app)
	if err != nil {
		return err
	}
	now := time.Now().UTC().UnixMilli()
	for _, workspaceID := range slices.Sorted(maps.Keys(turned)) {
		turned[workspaceID].asked = true
		openings, err := peopleRuleOpenings(app, workspaceID, *turned[workspaceID])
		if err != nil {
			if storageFailure(err) {
				return err
			}
			app.Logger().Warn("people named here: what it would open couldn't be counted, so all of it waits", "workspaceId", workspaceID, "error", err)
			if openings, err = everyPeopleRuleOpening(app, workspaceID, *turned[workspaceID]); err != nil {
				return err
			}
		}
		for _, opening := range openings {
			if len(sourceIDs) > 0 && !slices.Contains(sourceIDs, opening.DataSourceID) {
				continue
			}
			if err := keepPeopleRuleWait(app, workspaceID, opening, now); err != nil {
				return err
			}
		}
	}
	return nil
}

func keepPeopleRuleWait(app core.App, workspaceID string, opening peopleRuleOpening, now int64) error {
	_, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_people_rule_waits}} ([[workspace_id]], [[data_source_id]], [[account_id]], [[everywhere]], [[created_at]])
		VALUES ({:workspaceId}, {:sourceId}, {:account}, {:everywhere}, {:now})
		ON CONFLICT ([[workspace_id]], [[data_source_id]], [[account_id]]) DO NOTHING
	`).Bind(dbx.Params{
		"workspaceId": workspaceID, "sourceId": opening.DataSourceID, "account": opening.AccountID, "everywhere": opening.Everywhere, "now": now,
	}).Execute()
	return err
}

// peopleAnUpdateTurns are, by workspace, whom the server's runners name as
// who they are here once it is up: the invitees whose account is here, with
// what an import kept of them, and the people of workspaces moved here by a
// version that named only some of them.
func peopleAnUpdateTurns(app core.App) (map[string]*peopleTurnedHere, error) {
	turned := map[string]*peopleTurnedHere{}
	of := func(workspaceID string) *peopleTurnedHere {
		if turned[workspaceID] == nil {
			turned[workspaceID] = &peopleTurnedHere{people: peopleNamedHere{}, makers: map[string]string{}}
		}
		return turned[workspaceID]
	}
	invitees := []peopleValueInviteeWork{}
	if err := app.DB().NewQuery(`SELECT [[waiting]].* FROM (` + peopleValueInviteesToTurnSQL() + `) [[waiting]]`).All(&invitees); err != nil {
		return nil, err
	}
	for _, invitee := range invitees {
		of(invitee.WorkspaceID).people[invitee.ID] = invitee.AccountID
	}
	for workspaceID, here := range turned {
		var err error
		if here.makers, err = importedMakersOf(app, workspaceID, here.people); err != nil {
			return nil, err
		}
	}
	jobs, err := movedWorkspacesToName(app)
	if err != nil {
		return nil, err
	}
	for _, job := range jobs {
		people, err := movedPeopleNamedHere(app, job.ID, job.WorkspaceID)
		if storageFailure(err) {
			return nil, err
		}
		if err != nil {
			// What the runner can't read either, so it names no one of it.
			app.Logger().Warn("people named here: a moved workspace's people couldn't be read", "workspaceId", job.WorkspaceID, "error", err)
			continue
		}
		maps.Copy(of(job.WorkspaceID).people, people)
	}
	return turned, nil
}

// importedMakersOf are the people an import kept by name whom the
// workspace's pairs match to one of these invitees whose account is a
// member, by that account.
func importedMakersOf(app core.App, workspaceID string, people peopleNamedHere) (map[string]string, error) {
	pairs := []struct {
		SourceID string `db:"source_id"`
		TargetID string `db:"target_id"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[source_id]], [[target_id]] FROM {{leafen_imported_people_pairs}} WHERE [[workspace_id]] = {:workspaceId}`).
		Bind(dbx.Params{"workspaceId": workspaceID}).All(&pairs); err != nil || len(pairs) == 0 {
		return map[string]string{}, err
	}
	members, err := eligibleImportedPeopleTargets(app, workspaceID, accountsNamed(people))
	if err != nil {
		return nil, err
	}
	makers := map[string]string{}
	for _, pair := range pairs {
		account := pair.TargetID
		if here, invited := people[account]; invited {
			account = here
		}
		// Only whom the people name is asked about, and so known as a member.
		if members[account] && validImportedPeopleSourceID(pair.SourceID) {
			makers[pair.SourceID] = account
		}
	}
	return makers, nil
}

// accountsNamed is who the people are here, each once.
func accountsNamed(people peopleNamedHere) []string {
	return slices.Compact(slices.Sorted(maps.Values(people)))
}
