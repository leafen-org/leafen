package app

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Who hears what a migration says, and what of it is theirs to hear. A
// migration's report is a page: whoever opens it reads it, the page above it
// shared with a team or not. Its answers go to the person whose move it is
// alone, who may since have been closed out of a property or a page. Both
// name rows and properties and say cells' values, so each of its sections
// and answers asks here first, by the page, the property or the cell it is
// about to speak of (2026-12-30: the check said a salary, kept from all but
// the database's managers, to a member who opened the report). Nothing is
// taken out of what the run keeps: only a copy to be told is made
// (notion_migration_told_verify.go), so no value left out is ever read back
// as one that is empty.

// notionMigrationHearing is those who hear it. On the report they are all who
// read that page, and a property any rule keeps from someone is told to none:
// the page above may be shared with more tomorrow.
type notionMigrationHearing struct {
	app                   core.App
	readerID, workspaceID string
	// onReport says it stands on the report page; report is that page, "" for
	// one the person alone will open.
	onReport bool
	report   string
	// away says the person whose move it is doesn't read the report any more:
	// those who do are asked for alone.
	away  bool
	alone *notionMigrationHearing

	opens, pages, rowsOpen map[string]bool
	names                  map[[2]string]bool
	shown                  map[[2]string][2]bool
	sourcePages, sourceOf  map[string]string
	rules                  map[string]*databasePropertyAccessReader
	rows                   map[string]*databasePropertyAccessRow
	err                    error
}

// newNotionMigrationReportHearing is all who read a migration's report.
func newNotionMigrationReportHearing(app core.App, readerID, workspaceID, report string) *notionMigrationHearing {
	hearing := newNotionMigrationPersonHearing(app, readerID, workspaceID)
	hearing.onReport, hearing.report = true, report
	hearing.away = report != "" && !hearing.opened(report)
	return hearing
}

// person is the person whose migration it is, alone, of those who hear it.
func (hearing *notionMigrationHearing) person() *notionMigrationHearing {
	if !hearing.onReport {
		return hearing
	}
	if hearing.alone == nil {
		hearing.alone = newNotionMigrationPersonHearing(hearing.app, hearing.readerID, hearing.workspaceID)
	}
	return hearing.alone
}

// heard is what those who hear it were found to open, in short: the same one
// again is told the same.
func (hearing *notionMigrationHearing) heard() (string, error) {
	answers := map[string]any{"away": hearing.away, "pages": hearing.pages, "rows": hearing.rowsOpen}
	flat := func(name string, held *notionMigrationHearing) {
		shown := map[string][2]bool{}
		for asked, open := range held.shown {
			shown[asked[0]+"/"+asked[1]] = open
		}
		answers[name] = shown
	}
	flat("shown", hearing)
	if hearing.alone != nil {
		flat("person", hearing.alone)
	}
	names := map[string]bool{}
	for asked, open := range hearing.names {
		names[asked[0]+"/"+asked[1]] = open
	}
	answers["opens"], answers["names"] = hearing.opens, names
	encoded, err := json.Marshal(answers)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:]), hearing.err
}

// newNotionMigrationPersonHearing is the person whose migration it is, alone.
func newNotionMigrationPersonHearing(app core.App, readerID, workspaceID string) *notionMigrationHearing {
	return &notionMigrationHearing{
		app: withAccessMemo(app), readerID: readerID, workspaceID: workspaceID,
		opens: map[string]bool{}, pages: map[string]bool{}, rowsOpen: map[string]bool{},
		names: map[[2]string]bool{}, shown: map[[2]string][2]bool{},
		sourcePages: map[string]string{}, sourceOf: map[string]string{},
		rules: map[string]*databasePropertyAccessReader{}, rows: map[string]*databasePropertyAccessRow{},
	}
}

// failed keeps the first thing that couldn't be read; what it was asked for
// is then closed.
func (hearing *notionMigrationHearing) failed(err error) bool {
	if err != nil && !errors.Is(err, sql.ErrNoRows) && !isPermissionDenied(err) && hearing.err == nil {
		hearing.err = err
	}
	return err != nil
}

// expect reads at once which of the pages and rows the person opens.
func (hearing *notionMigrationHearing) expect(pageIDs []string) {
	ask := []string{}
	for _, id := range pageIDs {
		if _, known := hearing.opens[id]; !known && id != "" {
			ask, hearing.opens[id] = append(ask, id), false
		}
	}
	const window = 500
	for from := 0; from < len(ask); from += window {
		opens, err := openablePageIDs(hearing.app, hearing.readerID, ask[from:min(len(ask), from+window)])
		if hearing.failed(err) {
			return
		}
		for id, open := range opens {
			hearing.opens[id] = open
		}
	}
}

// opened is whether the person whose move it is opens a page or row.
func (hearing *notionMigrationHearing) opened(pageID string) bool {
	hearing.expect([]string{pageID})
	return hearing.opens[pageID]
}

// page is whether what a page or a row holds, its title with it, may be told.
func (hearing *notionMigrationHearing) page(pageID string) bool {
	if open, known := hearing.pages[pageID]; known {
		return open
	}
	open := pageID != "" && (hearing.away || hearing.opened(pageID))
	if open && hearing.onReport && hearing.report != "" {
		within, err := pageReadersWithin(hearing.app, hearing.report, pageID)
		open = !hearing.failed(err) && within
	}
	hearing.pages[pageID] = open
	return open
}

// source is whether a data source's database may be named.
func (hearing *notionMigrationHearing) source(dataSourceID string) bool {
	return hearing.page(hearing.sourcePage(dataSourceID))
}

func (hearing *notionMigrationHearing) sourcePage(dataSourceID string) string {
	pageID, known := hearing.sourcePages[dataSourceID]
	if !known {
		_, err := queryRow(hearing.app.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]]={:id}`).
			Bind(dbx.Params{"id": dataSourceID}), &pageID)
		hearing.failed(err)
		hearing.sourcePages[dataSourceID] = pageID
	}
	return pageID
}

// sourceRows is whether what is made of any of a data source's rows may be
// told: its database is open, and so is each row shared apart from it.
func (hearing *notionMigrationHearing) sourceRows(dataSourceID string) bool {
	if open, known := hearing.rowsOpen[dataSourceID]; known {
		return open
	}
	open := hearing.source(dataSourceID)
	if open {
		open = !slices.ContainsFunc(hearing.rowsApart(dataSourceID), func(rowID string) bool { return !hearing.page(rowID) })
	}
	hearing.rowsOpen[dataSourceID] = open
	return open
}

// rowsApart are the data source's rows shared apart from their database; the
// others open as it does (database_row_unlinked_access.go).
func (hearing *notionMigrationHearing) rowsApart(dataSourceID string) []string {
	rowIDs := []string{}
	hearing.failed(hearing.app.DB().NewQuery(`
		SELECT [[unlink]].[[page_id]] FROM {{leafen_data_sources}} AS [[source]]
		CROSS JOIN {{leafen_page_share_unlinks}} AS [[unlink]] ON [[unlink]].[[workspace_id]]=[[source]].[[workspace_id]]
		CROSS JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]]=[[unlink]].[[page_id]] AND [[page]].[[data_source_id]]=[[source]].[[id]]
		WHERE [[source]].[[id]]={:source}
	`).Bind(dbx.Params{"source": dataSourceID}).Column(&rowIDs))
	hearing.expect(rowIDs)
	return rowIDs
}

// propertySource is the data source a property is of, "" for one deleted since.
func (hearing *notionMigrationHearing) propertySource(propertyID string) string {
	dataSourceID, known := hearing.sourceOf[propertyID]
	if !known {
		_, err := queryRow(hearing.app.DB().NewQuery(`SELECT [[data_source_id]] FROM {{leafen_database_properties}} WHERE [[id]]={:id}`).
			Bind(dbx.Params{"id": propertyID}), &dataSourceID)
		hearing.failed(err)
		hearing.sourceOf[propertyID] = dataSourceID
	}
	return dataSourceID
}

// shows is whether a property's name and its values may be told, by the rules
// that keep it from people alone: in a row, or as a whole for rowID "".
func (hearing *notionMigrationHearing) shows(propertyID, rowID string) (name, values bool) {
	asked := [2]string{propertyID, rowID}
	if hearing.onReport {
		asked[1] = "" // a rule tells no row from another there
	}
	if known, read := hearing.shown[asked]; read {
		return known[0], known[1]
	}
	name, values = hearing.showsNow(propertyID, rowID)
	hearing.shown[asked] = [2]bool{name, values}
	return name, values
}

func (hearing *notionMigrationHearing) showsNow(propertyID, rowID string) (name, values bool) {
	dataSourceID := hearing.propertySource(propertyID)
	if dataSourceID == "" {
		return false, false
	}
	reader, read := hearing.rules[dataSourceID]
	if !read {
		var err error
		if reader, err = newDatabasePropertyAccessReader(hearing.app, hearing.readerID, []string{dataSourceID}); hearing.failed(err) {
			return false, false
		}
		hearing.rules[dataSourceID] = reader
	}
	if !reader.restricted(dataSourceID, propertyID) {
		return true, true
	}
	if hearing.onReport {
		rule := reader.rules[dataSourceID][propertyID]
		return !rule.keepsFromSome(propertyAccessHasProperty), !reader.readsKeptFromSome(dataSourceID, propertyID)
	}
	name, err := reader.propertyShown(dataSourceID, propertyID)
	if hearing.failed(err) {
		return false, false
	}
	var row *databasePropertyAccessRow
	if rowID != "" {
		if row = hearing.rows[rowID]; row == nil {
			if row, err = storedPropertyAccessRow(hearing.app, rowID); hearing.failed(err) {
				return name, false
			}
			hearing.rows[rowID] = row
		}
	}
	level, err := reader.level(dataSourceID, propertyID, row)
	return name, !hearing.failed(err) && propertyAccessShowsValues(level)
}

// cell is whether a row's cell may be told: its row's title, its property's
// name and its value.
func (hearing *notionMigrationHearing) cell(rowID, propertyID string) bool {
	if !hearing.page(rowID) {
		return false
	}
	_, values := hearing.shows(propertyID, rowID)
	return values
}

// property is whether a property may be named with its database, and whether
// its values and options may be told.
func (hearing *notionMigrationHearing) property(propertyID string) (name, values bool) {
	if !hearing.source(hearing.propertySource(propertyID)) {
		return false, false
	}
	return hearing.shows(propertyID, "")
}

func propertyAccessHasProperty(level string) bool { return level != propertyAccessNone }

// keepsFromSome says whether a rule keeps from someone who reads its database
// what allows gives.
func (rule *databasePropertyAccessRule) keepsFromSome(allows func(level string) bool) bool {
	if rule == nil {
		return false
	}
	keeps := func(level string) bool { return level != propertyAccessInherit && !allows(level) }
	return keeps(rule.DefaultLevel) || slices.ContainsFunc(rule.Exceptions, func(exception storedDatabasePropertyAccessException) bool {
		return keeps(exception.Level)
	})
}

// readsKeptFromSome says whether a property's values are kept from someone who
// reads its database: by its own rule, or by the rule of what a formula or a
// rollup reads, however far.
func (reader *databasePropertyAccessReader) readsKeptFromSome(dataSourceID, propertyID string) bool {
	seen := map[databasePropertyAccessKey]bool{}
	pending := []databasePropertyAccessKey{{dataSourceID, propertyID}}
	for len(pending) > 0 {
		key := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if seen[key] || !reader.restricted(key.DataSourceID, key.PropertyID) {
			continue
		}
		seen[key] = true
		if reader.rules[key.DataSourceID][key.PropertyID].keepsFromSome(propertyAccessShowsValues) {
			return true
		}
		for _, read := range reader.reads[key.DataSourceID][key.PropertyID] {
			pending = append(pending, databasePropertyAccessKey{read.DataSourceID, read.PropertyID})
		}
	}
	return false
}
