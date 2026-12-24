package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"sort"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a change's row writes ask of each row before writing it — whether a
// page holds its ID, whether the row is there and under which row, its
// values, and whether its page's history began — is read for all the rows
// the change writes at once, at the first of them; and the version each
// row's changed values make of its page is recorded once they are all
// written, their pages, values and histories read at once too (2026-12-14:
// a 1,000-row paste asked them row by row inside its write transaction,
// some ten statements a row, half of the 21,000 it ran). Only a row the
// change writes once is read ahead: one it writes again — the other side of
// a two-way relation — asks as it did, the first write not being in what
// was read. Any other database operation among the rows — a property
// changed or deleted, a row taken out — records the waiting versions first
// and lets what was read go, so each row still reads as the writes before
// it left it; what is read at once is the rows written up to the next such
// operation, so a change reads each of its rows once however its operations
// are mixed (2026-12-14: rows between properties read every row after them
// again, each time). A block's operation changes no database record and
// lets nothing go.

// databaseRowStoredCell is a value stored for a row.
type databaseRowStoredCell struct {
	RowID      string `db:"row_id"`
	PropertyID string `db:"property_id"`
	Type       string `db:"type"`
	Value      string `db:"value"`
	Spans      string `db:"spans"`
}

// databaseRowWriteFact is what a row's write reads of it before writing.
type databaseRowWriteFact struct {
	// PageFound is whether a page has the row's ID, and PageSource the data
	// source that page is a database page of ("" for a plain page).
	PageFound  bool
	PageSource string
	// RowFound is whether the row is there, with where and under which row.
	RowFound                       bool
	Owner, PageID, SubitemParentID string
	Values                         []databaseRowStoredCell
	// Begun is whether the page's history holds its baseline (pageHistoryBegun).
	Begun bool
}

type databaseRowVersionLater struct {
	rowID, actorID, source string
}

// databaseRowsAhead holds what a change read of its rows ahead and the
// versions waiting to be recorded.
type databaseRowsAhead struct {
	once map[string]bool
	// stretch is the stretch of the change's operations each row written
	// once is in, between two that let what was read go; stretches are the
	// rows of each.
	stretch   map[string]int
	stretches map[int][]string
	taken     map[string]bool
	facts     map[string]databaseRowWriteFact
	// factsOf is the stretch facts were read for.
	factsOf int
	waiting []databaseRowVersionLater
	// made are the rows made at madeAt whose place in the order rows are made
	// is ahead of it (database_row_made_order.go).
	made   []string
	madeAt int64
}

// databaseRowsAheadKept is whether what was read of a change's rows ahead
// stays across an operation: a row's write, which reads its own, and a
// block's, which no database record follows.
func databaseRowsAheadKept(kind string) bool {
	switch kind {
	case graphOperationKindUpsertRow, graphOperationKindUpsertBlock, graphOperationKindMoveBlock, graphOperationKindDeleteBlock:
		return true
	}
	return false
}

func newDatabaseRowsAhead(operations []graphOperation) *databaseRowsAhead {
	writes := map[string]int{}
	for _, operation := range operations {
		switch {
		case operation.Kind == graphOperationKindUpsertRow && operation.Row != nil:
			writes[operation.Row.ID]++
		case operation.Kind == graphOperationKindDeleteRow && operation.RowDeletion != nil:
			writes[operation.RowDeletion.ID] += 2
		}
	}
	once := map[string]bool{}
	for id, count := range writes {
		if count == 1 {
			once[id] = true
		}
	}
	ahead := &databaseRowsAhead{once: once, stretch: map[string]int{}, stretches: map[int][]string{}, taken: map[string]bool{}}
	stretch := 0
	for _, operation := range operations {
		switch {
		case !databaseRowsAheadKept(operation.Kind):
			stretch++
		case operation.Kind == graphOperationKindUpsertRow && operation.Row != nil && once[operation.Row.ID]:
			ahead.stretch[operation.Row.ID] = stretch
			ahead.stretches[stretch] = append(ahead.stretches[stretch], operation.Row.ID)
		}
	}
	return ahead
}

// take is what was read of a row the change writes once, read with the
// others of its stretch not yet written when it isn't yet; nil for one
// asked of itself.
func (writes *databaseRowsAhead) take(app core.App, rowID string) (*databaseRowWriteFact, error) {
	if writes == nil || !writes.once[rowID] || writes.taken[rowID] {
		return nil, nil
	}
	stretch := writes.stretch[rowID]
	if writes.facts == nil || writes.factsOf != stretch {
		ids := make([]string, 0, len(writes.stretches[stretch]))
		for _, id := range writes.stretches[stretch] {
			if !writes.taken[id] {
				ids = append(ids, id)
			}
		}
		sort.Strings(ids)
		facts, err := readDatabaseRowWriteFacts(app, ids)
		if err != nil {
			return nil, err
		}
		writes.facts, writes.factsOf = facts, stretch
	}
	writes.taken[rowID] = true
	fact := writes.facts[rowID]
	return &fact, nil
}

// after is where a row read ahead records its version: with the others, later.
func (writes *databaseRowsAhead) after(fact *databaseRowWriteFact) *databaseRowsAhead {
	if fact == nil {
		return nil
	}
	return writes
}

func (writes *databaseRowsAhead) recordLater(rowID, actorID, source string) {
	writes.waiting = append(writes.waiting, databaseRowVersionLater{rowID: rowID, actorID: actorID, source: source})
}

// madeAhead notes a row made at now with a place ahead of it, for settle.
func (writes *databaseRowsAhead) madeAhead(rowID string, now int64) {
	writes.made, writes.madeAt = append(writes.made, rowID), now
}

// settle writes when the rows made were, records the waiting versions and lets what was read go, before an
// operation that may change it and once the change's operations are done.
func (writes *databaseRowsAhead) settle(app core.App) error {
	if writes == nil {
		return nil
	}
	waiting, made := writes.waiting, writes.made
	writes.facts, writes.waiting, writes.made = nil, nil, nil
	if err := settleDatabaseRowMadeTimes(app, made, writes.madeAt); err != nil {
		return err
	}
	return recordDatabaseRowVersions(app, waiting)
}

func databaseRowVersionSource(commentMarks, made bool) string {
	switch {
	case made:
		return pageHistoryVersionRowMade
	case commentMarks:
		return pageHistoryVersionCommentMarks
	}
	return pageHistoryEventMetadata
}

// databaseRowBefore is what a row's write reads of it first: whether a page
// that is no database page of the row's data source has its ID, whether the
// write makes the row, and the row it was under.
func databaseRowBefore(
	app core.App, owner, pageID string, row *graphDatabaseRow, knownNew bool, fact *databaseRowWriteFact,
) (claimed, created bool, oldParentID string, err error) {
	if fact != nil {
		if !knownNew && fact.RowFound && fact.Owner == owner && fact.PageID == pageID {
			oldParentID = fact.SubitemParentID
		}
		return fact.PageFound && fact.PageSource != row.DataSourceID && !fact.RowFound, knownNew || !fact.RowFound, oldParentID, nil
	}
	var pages int
	if err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_pages}}
		WHERE [[id]] = {:id} AND [[data_source_id]] != {:sourceId}
			AND NOT EXISTS (SELECT 1 FROM {{leafen_database_rows}} WHERE [[id]] = {:id})
	`).Bind(dbx.Params{"id": row.ID, "sourceId": row.DataSourceID}).Row(&pages); err != nil || pages > 0 {
		return pages > 0, false, "", err
	}
	if knownNew {
		return false, true, "", nil
	}
	var existing int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_database_rows}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": row.ID}).Row(&existing); err != nil {
		return false, false, "", err
	}
	if err := app.DB().NewQuery(`
		SELECT [[subitem_parent_id]] FROM {{leafen_database_rows}}
		WHERE [[id]] = {:id} AND [[owner]] = {:owner} AND [[page_id]] = {:pageId}
	`).Bind(dbx.Params{
		"id": row.ID, "owner": owner, "pageId": pageID,
	}).Row(&oldParentID); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, false, "", err
	}
	return false, existing == 0, oldParentID, nil
}

// readDatabaseRowWriteFacts reads what the rows' writes ask of them, each a
// statement for all the rows.
func readDatabaseRowWriteFacts(app core.App, ids []string) (map[string]databaseRowWriteFact, error) {
	facts := make(map[string]databaseRowWriteFact, len(ids))
	if len(ids) == 0 {
		return facts, nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	params := dbx.Params{"ids": string(encoded)}
	pages := []struct {
		ID           string `db:"id"`
		DataSourceID string `db:"data_source_id"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[id]], [[data_source_id]] FROM {{leafen_pages}}
		WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))`).Bind(params).All(&pages); err != nil {
		return nil, err
	}
	for _, page := range pages {
		fact := facts[page.ID]
		fact.PageFound, fact.PageSource = true, page.DataSourceID
		facts[page.ID] = fact
	}
	rows := []struct {
		ID              string `db:"id"`
		Owner           string `db:"owner"`
		PageID          string `db:"page_id"`
		SubitemParentID string `db:"subitem_parent_id"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[id]], [[owner]], [[page_id]], [[subitem_parent_id]] FROM {{leafen_database_rows}}
		WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))`).Bind(params).All(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		fact := facts[row.ID]
		fact.RowFound, fact.Owner, fact.PageID, fact.SubitemParentID = true, row.Owner, row.PageID, row.SubitemParentID
		facts[row.ID] = fact
	}
	values, err := readDatabaseRowStoredCells(app, string(encoded))
	if err != nil {
		return nil, err
	}
	for id, stored := range values {
		fact := facts[id]
		fact.Values = stored
		facts[id] = fact
	}
	begun := []string{}
	if err := app.DB().NewQuery(`SELECT [[ids]].[[value]] FROM json_each({:ids}) AS [[ids]]
		WHERE ` + pageHistoryBegunOf("[[ids]].[[value]]")).Bind(params).Column(&begun); err != nil {
		return nil, err
	}
	for _, id := range begun {
		fact := facts[id]
		fact.Begun = true
		facts[id] = fact
	}
	return facts, nil
}

// readDatabaseRowStoredCells reads the values stored for the rows the JSON
// list names, by row.
func readDatabaseRowStoredCells(app core.App, ids string) (map[string][]databaseRowStoredCell, error) {
	stored := []databaseRowStoredCell{}
	if err := app.DB().NewQuery(`SELECT [[row_id]], [[property_id]], [[type]], [[value]], [[spans]]
		FROM {{leafen_database_row_values}} WHERE [[row_id]] IN (SELECT [[value]] FROM json_each({:ids}))`).
		Bind(dbx.Params{"ids": ids}).All(&stored); err != nil {
		return nil, err
	}
	byRow := map[string][]databaseRowStoredCell{}
	for _, value := range stored {
		byRow[value.RowID] = append(byRow[value.RowID], value)
	}
	return byRow, nil
}

// pageHistoryBegunOf is whether the history of the page an SQL expression
// names holds its baseline: its first checkpoint and version, and its
// blocks as spans (pageHistoryProjectedOf).
func pageHistoryBegunOf(page string) string {
	return `EXISTS(SELECT 1 FROM {{leafen_page_history_checkpoints}} WHERE [[page_id]]=` + page + ` AND [[version_cursor]]=0)
		AND EXISTS(SELECT 1 FROM {{leafen_page_history_versions}} WHERE [[page_id]]=` + page + ` AND [[version_cursor]]=0)
		AND ` + pageHistoryProjectedOf(page)
}

func pageHistoryBegun(app core.App, pageID string) (bool, error) {
	var begun bool
	err := app.DB().NewQuery(`SELECT ` + pageHistoryBegunOf("{:pageId}")).Bind(dbx.Params{"pageId": pageID}).Row(&begun)
	return begun, err
}

// pageHistoryFrontier is where a page's history stands: whether it began,
// its last version and the checkpoint at or before it.
type pageHistoryFrontier struct {
	PageID         string `db:"page_id"`
	Started        bool   `db:"started"`
	Frontier       int    `db:"frontier"`
	LastCheckpoint int    `db:"last_checkpoint"`
}

// readPageHistoryFrontiers reads where the pages' histories stand, in one
// statement (2026-10-17 and 10-21: three statements for each version a
// write recorded).
func readPageHistoryFrontiers(app core.App, pageIDs []string) (map[string]pageHistoryFrontier, error) {
	encoded, err := json.Marshal(pageIDs)
	if err != nil {
		return nil, err
	}
	read := []pageHistoryFrontier{}
	if err := app.DB().NewQuery(`
		WITH [[versions]]([[page_id]], [[frontier]]) AS (
			SELECT [[ids]].[[value]], COALESCE((SELECT MAX([[version_cursor]]) FROM {{leafen_page_history_versions}}
				WHERE [[page_id]]=[[ids]].[[value]]), 0)
			FROM json_each({:ids}) AS [[ids]])
		SELECT [[versions]].[[page_id]], EXISTS(SELECT 1 FROM {{leafen_page_history_checkpoints}}
				WHERE [[page_id]]=[[versions]].[[page_id]] AND [[version_cursor]]=0) AS [[started]],
			[[versions]].[[frontier]],
			COALESCE((SELECT MAX([[version_cursor]]) FROM {{leafen_page_history_checkpoints}}
				WHERE [[page_id]]=[[versions]].[[page_id]] AND [[version_cursor]]<=[[versions]].[[frontier]]), -1) AS [[last_checkpoint]]
		FROM [[versions]]
	`).Bind(dbx.Params{"ids": string(encoded)}).All(&read); err != nil {
		return nil, err
	}
	frontiers := make(map[string]pageHistoryFrontier, len(read))
	for _, frontier := range read {
		frontiers[frontier.PageID] = frontier
	}
	return frontiers, nil
}

// recordDatabaseRowVersions records each row's version of its page, as
// finishDatabaseRowValueHistory does, the rows' pages, values and
// histories read for all of them at once.
func recordDatabaseRowVersions(app core.App, waiting []databaseRowVersionLater) error {
	if len(waiting) == 0 {
		return nil
	}
	ids := make([]string, 0, len(waiting))
	for _, version := range waiting {
		ids = append(ids, version.rowID)
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	pages := make(map[string]*core.Record, len(ids))
	for start := 0; start < len(ids); start += 500 {
		records, err := app.FindRecordsByIds(pagesCollection, ids[start:min(start+500, len(ids))])
		if err != nil {
			return err
		}
		for _, record := range records {
			pages[record.Id] = record
		}
	}
	values, err := readDatabaseRowStoredCells(app, string(encoded))
	if err != nil {
		return err
	}
	frontiers, err := readPageHistoryFrontiers(app, ids)
	if err != nil {
		return err
	}
	for _, version := range waiting {
		page := pages[version.rowID]
		if page == nil {
			return sql.ErrNoRows
		}
		payload, err := json.Marshal(pageHistoryPageStateWith(page, values[version.rowID]))
		if err != nil {
			return err
		}
		// Its making and a discussion's marks are no edit of the page.
		if _, _, err := recordPageHistoryEventAt(app, version.rowID, page, version.actorID, version.source,
			pageHistoryEventMetadata, payload, version.source != pageHistoryEventMetadata, frontiers[version.rowID]); err != nil {
			return err
		}
	}
	return nil
}
