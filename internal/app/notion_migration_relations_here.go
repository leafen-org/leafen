package app

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A relation the source left as it was since the run that last gave it keeps
// what was changed in it here, as any cell does
// (notion_migration_source_change.go). Relations are linked after the rows are
// made, for every row at once, and each run wrote all of them as the source
// gave them: what a person had set, emptied or taken one out of went back
// without a word, and a sub-item moved here went back under the row it was
// under (2026-12-30). So a run keeps, for each row, the rows it gave each of
// its columns — one made of several of the source's relations too — and a run
// again tells by them what the source changed since and what was changed here:
//
//   - what only one of them changed stands as that one left it;
//   - what both changed takes the source's, and the run's report says what it
//     wrote over (notion_migration_overwritten.go);
//   - but the side of a two-way relation that lists the rows naming it takes
//     what the source added and took out, and nothing else: its other rows are
//     in it by their own cells, which the source may have left as they were.
//
// A row an earlier version's run linked has no such account: the source's row as
// the ledger keeps it says what that run gave it. A run that stopped may have
// made rows it didn't link, and leaves the ledger the source's rows as it read
// them, not as they were linked, so what the ledger had is kept first
// (keepNotionMigrationStoppedRelations). Where even that is missing nothing says
// who changed a relation: what is here stays, and the check names it.

// notionMigrationLedgerRelations keeps, by a row's source, what the runs gave
// its relations.
const notionMigrationLedgerRelations = "row_relations"

type notionMigrationRowRelations struct {
	// Run is the job that last came to the row, "" when none that kept this has.
	Run string `json:"run,omitempty"`
	// Gave is what it gave each column, and From the source's properties it had it from.
	Gave map[string][]string `json:"gave,omitempty"`
	From map[string][]string `json:"from,omitempty"`
	// Said is what the source said, as a digest, of each property the plan
	// turns into objects (notion_migration_objects.go).
	Said map[string]string `json:"said,omitempty"`
	// Stood is how a column stood before the run StoodIn changed it from its
	// other side, coming to that side first.
	Stood   map[string][]string `json:"stood,omitempty"`
	StoodIn string              `json:"stoodIn,omitempty"`
	// Unsure are the columns left as they are here with no telling who changed them.
	Unsure []string `json:"unsure,omitempty"`
	// Before are the row's values as the run that last linked it was given
	// them, where one that stopped since read others.
	Before map[string]notionDatabaseRowValuePlan `json:"before,omitempty"`
}

// notionImportRowRelations is the row the linker is at.
type notionImportRowRelations struct {
	sourceID string
	kept     notionMigrationRowRelations
	stored   string
	// made is a row no run before made; before the row's values as the ledger
	// keeps them, nil when it doesn't.
	made   bool
	before map[string]notionDatabaseRowValuePlan
	// reading is the property being read, from which properties each column had its rows.
	reading string
	from    map[string][]string
	said    map[string]string
	// objects are the rows the names of a property the plan turns into objects
	// stand for now; same those it said before too, by the ledger's row.
	objects map[string][]string
	same    map[string]bool
	// unplaced are related rows a column can't name now, whatever the source
	// says; shared those a column names for another property.
	unplaced map[string]bool
	shared   map[string][]string
	// many keeps, from row to row, which columns name several rows somewhere.
	many map[string]bool
}

func (relations *notionImportRowRelations) reads(propertyID string) {
	if relations.reading != "" && relations.from != nil && !slices.Contains(relations.from[propertyID], relations.reading) {
		relations.from[propertyID] = append(relations.from[propertyID], relations.reading)
	}
}

// relationsOf starts on a row: what the runs before gave its relations.
func (linker *notionImportLinker) relationsOf(source storedNotionSource) error {
	relations := notionImportRowRelations{
		sourceID: source.SourceID, from: map[string][]string{}, said: map[string]string{}, unplaced: map[string]bool{},
		shared: map[string][]string{}, objects: map[string][]string{}, same: map[string]bool{}, many: linker.relations.many,
	}
	if relations.many == nil {
		relations.many = map[string]bool{}
	}
	if linker.payload.MigrationID != "" {
		var err error
		if relations.kept, relations.stored, err = linker.relationsKept(source.SourceID); err != nil {
			return err
		}
	}
	if linker.payload.MigrationRerunSince > 0 {
		state := ""
		found, err := queryRow(linker.app.DB().NewQuery(`
			SELECT [[state]] FROM {{leafen_notion_migration_ledger}}
			WHERE [[migration_id]]={:migrationId} AND [[source_id]]={:sourceId} AND [[kind]]='row'
		`).Bind(dbx.Params{"migrationId": linker.payload.MigrationID, "sourceId": source.SourceID}), &state)
		if err != nil {
			return err
		}
		relations.made = !found
		if before := map[string]notionDatabaseRowValuePlan{}; state != "" && json.Unmarshal([]byte(state), &before) == nil {
			relations.before = before
		}
		if relations.kept.Before != nil {
			relations.before = relations.kept.Before
		}
	}
	linker.relations = relations
	return nil
}

func (linker *notionImportLinker) relationsKept(sourceID string) (notionMigrationRowRelations, string, error) {
	kept := notionMigrationRowRelations{}
	state, err := notionMigrationLedgerState(linker.app, linker.payload.MigrationID, sourceID, notionMigrationLedgerRelations)
	if err != nil || state == "" || json.Unmarshal([]byte(state), &kept) != nil {
		return notionMigrationRowRelations{}, state, err
	}
	return kept, state, nil
}

// keepNotionMigrationStoppedRelations keeps, before a stopped run's job joins
// the ledger, what tells its rows' relations: one it made has none yet, and one
// from before holds what the ledger's row says, which the job's row is about to
// take the place of. An account a run kept stands. A window of the job's rows at
// a time, as the ledger takes them (notion_migration_ledger_window.go).
func keepNotionMigrationStoppedRelations(app core.App, migrationID, jobID string) error {
	after, window := "", notionMigrationLedgerFirstWindow
	for {
		var last sql.NullString
		if err := app.DB().NewQuery(`
			SELECT MAX([[source_id]]) FROM (
				SELECT [[source_id]] FROM {{leafen_notion_import_mappings}}
				WHERE [[job_id]]={:jobId} AND [[source_id]]>{:after}
				ORDER BY [[source_id]] LIMIT {:window})
		`).Bind(dbx.Params{"jobId": jobID, "after": after, "window": window}).Row(&last); err != nil {
			return err
		}
		if !last.Valid || last.String == "" {
			return nil
		}
		start := time.Now()
		if _, err := app.DB().NewQuery(`
			INSERT OR IGNORE INTO {{leafen_notion_migration_ledger}}
				([[migration_id]],[[workspace_id]],[[source_id]],[[kind]],[[native_id]],[[page_id]],[[state]])
			SELECT {:migrationId}, [[migration]].[[workspace_id]], [[mapping]].[[source_id]], {:kind}, [[mapping]].[[native_id]], '',
				CASE WHEN [[row]].[[source_id]] IS NULL THEN json_object('run', {:jobId}) ELSE json_object('before', json([[row]].[[state]])) END
			FROM {{leafen_notion_import_mappings}} AS [[mapping]]
			JOIN {{leafen_notion_migrations}} AS [[migration]] ON [[migration]].[[id]]={:migrationId}
			LEFT JOIN {{leafen_notion_migration_ledger}} AS [[row]] ON [[row]].[[migration_id]]={:migrationId}
				AND [[row]].[[source_id]]=[[mapping]].[[source_id]] AND [[row]].[[kind]]='row'
			LEFT JOIN {{leafen_notion_import_sources}} AS [[source]] ON [[source]].[[job_id]]={:jobId}
				AND [[source]].[[source_id]]=[[mapping]].[[source_id]] AND [[source]].[[kind]]='row'
			WHERE [[mapping]].[[job_id]]={:jobId} AND [[mapping]].[[kind]]='row'
				AND [[mapping]].[[source_id]]>{:after} AND [[mapping]].[[source_id]]<={:last}
				AND ([[row]].[[source_id]] IS NULL OR json_valid([[row]].[[state]]) AND [[source]].[[text]] IS NOT NULL AND [[source]].[[text]]!=[[row]].[[state]])
		`).Bind(dbx.Params{
			"migrationId": migrationID, "jobId": jobID, "kind": notionMigrationLedgerRelations, "after": after, "last": last.String,
		}).Execute(); err != nil {
			return err
		}
		after, window = last.String, notionHoldSizedWindow(window, notionMigrationLedgerRecordWindow, time.Since(start))
	}
}

// saveRelations keeps a row's account when it says anything new.
func (linker *notionImportLinker) saveRelations(sourceID, rowID, stored string, kept notionMigrationRowRelations) error {
	encoded, err := json.Marshal(kept)
	if err != nil || linker.payload.MigrationID == "" || string(encoded) == stored {
		return err
	}
	_, err = linker.app.DB().NewQuery(`
		INSERT INTO {{leafen_notion_migration_ledger}}
			([[migration_id]],[[workspace_id]],[[source_id]],[[kind]],[[native_id]],[[page_id]],[[state]])
		VALUES ({:migrationId}, {:workspaceId}, {:sourceId}, {:kind}, {:rowId}, '', {:state})
		ON CONFLICT ([[migration_id]],[[source_id]],[[kind]]) DO UPDATE SET [[native_id]]=excluded.[[native_id]], [[state]]=excluded.[[state]]
	`).Bind(dbx.Params{
		"migrationId": linker.payload.MigrationID, "workspaceId": linker.job.WorkspaceID, "sourceId": sourceID,
		"kind": notionMigrationLedgerRelations, "rowId": rowID, "state": string(encoded),
	}).Execute()
	return err
}

// nextRelations is the row's account once this run has come to it.
func (linker *notionImportLinker) nextRelations() notionMigrationRowRelations {
	kept := linker.relations.kept
	next := notionMigrationRowRelations{
		Run: linker.job.ID, Gave: map[string][]string{}, From: map[string][]string{}, Said: map[string]string{}, Unsure: slices.Clone(kept.Unsure),
	}
	maps.Copy(next.Gave, kept.Gave)
	maps.Copy(next.From, kept.From)
	maps.Copy(next.Said, kept.Said)
	maps.Copy(next.Said, linker.relations.said)
	return next
}

// keepRelations keeps the account of a row this run gives nothing.
func (linker *notionImportLinker) keepRelations(rowID string) error {
	if linker.relations.kept.Run == "" && len(linker.relations.said) == 0 {
		return nil
	}
	return linker.saveRelations(linker.relations.sourceID, rowID, linker.relations.stored, linker.nextRelations())
}

// givenBefore are a row's values as the run that last took it was
// given them, with the relations a run gave it since.
func (relations *notionImportRowRelations) givenBefore() map[string]notionDatabaseRowValuePlan {
	given := maps.Clone(relations.before)
	if given == nil {
		given = map[string]notionDatabaseRowValuePlan{}
	}
	for propertyID, sources := range relations.kept.From {
		for _, source := range sources {
			if _, known := given[source]; !known && len(relations.kept.Gave[propertyID]) > 0 {
				given[source] = notionDatabaseRowValuePlan{Type: graphValueTypeRelation}
			}
		}
	}
	return given
}

// objectLeftAsItWas is whether the source says of a property the plan turns
// into objects what it said when a run last linked them, in a column that holds
// no other property's: there is nothing to take then, whatever the rows it
// named are called since.
func (linker *notionImportLinker) objectLeftAsItWas(entry notionMigrationPlanProperty, propertySource string, value notionDatabaseRowValuePlan) (bool, error) {
	relations := &linker.relations
	encoded, err := json.Marshal([]any{entry, value})
	if err != nil {
		return false, err
	}
	digest := sha256.Sum256([]byte(comparedText(string(encoded))))
	relations.said[propertySource] = hex.EncodeToString(digest[:8])
	if linker.payload.MigrationRerunSince <= 0 {
		return false, nil
	}
	now, err := json.Marshal(value)
	if err != nil {
		return false, err
	}
	before, err := json.Marshal(relations.before[propertySource])
	if err != nil {
		return false, err
	}
	relations.same[propertySource] = comparedText(string(now)) == comparedText(string(before))
	if relations.kept.Said[propertySource] != relations.said[propertySource] {
		return false, nil
	}
	alone := false
	for _, sources := range relations.kept.From {
		if slices.Contains(sources, propertySource) {
			if len(sources) > 1 {
				return false, nil
			}
			alone = true
		}
	}
	return alone, nil
}

// takeRelations settles what of the source's relations a row takes, and keeps
// what the source gave; true when there is nothing left to write.
func (linker *notionImportLinker) takeRelations(row *graphDatabaseRow, source storedNotionSource, externalRows map[string]graphEntityReference) (bool, error) {
	columns := []string{}
	for _, propertyID := range workspaceExportSortedKeys(row.Values) {
		if row.Values[propertyID].Type == graphValueTypeRelation {
			columns = append(columns, propertyID)
		}
	}
	next := linker.nextRelations()
	if linker.payload.MigrationRerunSince > 0 && len(columns) > 0 {
		settling, err := linker.settleRelations(row, columns)
		if err != nil {
			return false, err
		}
		for _, propertyID := range columns {
			given, err := settling.given(propertyID, source.SourceID)
			if err != nil {
				return false, err
			}
			taken, err := settling.take(propertyID, given)
			if err != nil {
				return false, err
			}
			next.gave(propertyID, given, linker.relations.from[propertyID])
			next.Unsure = slices.DeleteFunc(next.Unsure, func(id string) bool { return id == propertyID && taken.write })
			if taken.unsure && !slices.Contains(next.Unsure, propertyID) {
				next.Unsure = append(next.Unsure, propertyID)
			}
			if !taken.write {
				delete(row.Values, propertyID)
				continue
			}
			value := graphRowValueCleared
			if len(taken.rows) > 0 {
				if value, err = json.Marshal(taken.rows); err != nil {
					return false, err
				}
			}
			row.Values[propertyID] = graphRowValue{Type: graphValueTypeRelation, Value: value}
			if err := linker.referRows(taken.rows, externalRows); err != nil {
				return false, err
			}
		}
	} else {
		for _, propertyID := range columns {
			next.gave(propertyID, graphRelationRowIDs(row.Values[propertyID].Value), linker.relations.from[propertyID])
		}
	}
	return len(row.Values) == 0, linker.saveRelations(source.SourceID, row.ID, linker.relations.stored, next)
}

func (kept *notionMigrationRowRelations) gave(propertyID string, rows, from []string) {
	if len(rows) == 0 {
		delete(kept.Gave, propertyID)
		delete(kept.From, propertyID)
		return
	}
	kept.Gave[propertyID], kept.From[propertyID] = rows, from
}

func (linker *notionImportLinker) referRows(rows []string, externalRows map[string]graphEntityReference) error {
	missing := map[string]struct{}{}
	for _, id := range rows {
		if _, known := externalRows[id]; !known {
			missing[id] = struct{}{}
		}
	}
	if len(missing) == 0 {
		return nil
	}
	references, err := loadGraphReferences(linker.app, "leafen_database_rows", missing)
	maps.Copy(externalRows, references)
	return err
}

// otherSideStood keeps, of each row a pair's work is about to change from the
// other side, how its column stands before the run comes to it, for what was
// changed there to be told from what the run brings; one the run came to
// already is given the change with the rest.
func (linker *notionImportLinker) otherSideStood(payload databaseRelationPairPayload) error {
	if linker.payload.MigrationID == "" {
		return nil
	}
	changes := map[string][2][]string{}
	for _, link := range payload.Links {
		for side, ids := range [2][]string{link.Add, link.Remove} {
			for _, id := range ids {
				change := changes[id]
				change[side] = append(change[side], link.RowID)
				changes[id] = change
			}
		}
	}
	for _, rowID := range workspaceExportSortedKeys(changes) {
		var sourceID string
		found, err := queryRow(linker.app.DB().NewQuery(`
			SELECT [[source_id]] FROM {{leafen_notion_import_mappings}} WHERE [[job_id]]={:jobId} AND [[kind]]='row' AND [[native_id]]={:row} LIMIT 1
		`).Bind(dbx.Params{"jobId": linker.job.ID, "row": rowID}), &sourceID)
		if err != nil {
			return err
		}
		if !found {
			continue
		}
		kept, stored, err := linker.relationsKept(sourceID)
		if err != nil {
			return err
		}
		if _, stood := kept.Stood[payload.PairPropertyID]; kept.Run == linker.job.ID {
			gave := slices.DeleteFunc(slices.Clone(kept.Gave[payload.PairPropertyID]), func(id string) bool { return slices.Contains(changes[rowID][1], id) })
			for _, id := range changes[rowID][0] {
				if !slices.Contains(gave, id) {
					gave = append(gave, id)
				}
			}
			if kept.Gave == nil {
				kept.Gave, kept.From = map[string][]string{}, map[string][]string{}
			}
			kept.gave(payload.PairPropertyID, gave, kept.From[payload.PairPropertyID])
		} else if linker.payload.MigrationRerunSince <= 0 || stood && kept.StoodIn == linker.job.ID {
			continue
		} else {
			if kept.StoodIn != linker.job.ID {
				kept.Stood, kept.StoodIn = map[string][]string{}, linker.job.ID
			}
			if kept.Stood[payload.PairPropertyID], err = loadDatabaseRelationPairTargets(
				linker.app, linker.payload.AuthorityOwnerID, rowID, payload.PairPropertyID); err != nil {
				return err
			}
		}
		if err := linker.saveRelations(sourceID, rowID, stored, kept); err != nil {
			return err
		}
	}
	return nil
}

// notionMigrationRelationWords are the names of related rows as say names each.
func notionMigrationRelationWords(rows []string, say func(graphTextSpan) string) string {
	names := make([]string, 0, len(rows))
	for _, id := range rows {
		names = append(names, strings.TrimPrefix(say(graphTextSpan{Mention: "page", PageID: id}), "@"))
	}
	return strings.Join(names, ", ")
}
