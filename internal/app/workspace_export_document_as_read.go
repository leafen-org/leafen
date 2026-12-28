package app

import (
	"database/sql"
	"errors"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A readable export holds the databases on its pages and those their
// relations lead to. A formula or rollup may read further — a rollup there
// over a third database's rows — or lead to a database closed to the
// exporter, which the export holds nothing of. Worked out over the rows the
// export holds, it counted none and wrote 0. Such a database's values are
// worked out from the server's rows as the exporter reads them, by the
// context and the related rows their queries read (loadDatabaseQueryContext),
// so the file says what their screen does: the third database's values, and
// none through one they can't open. A database page exported on its own is one
// row of a database the export holds nothing else of, and is worked out so too.

// workspaceExportRowsAsRead is how many rows are worked out together, over
// one read of their related rows, where those are no more than a query holds
// at once (databaseQueryRelatedRowsAtOnce); fewer together where they are.
const workspaceExportRowsAsRead = 1_000

// computedReach is what the computed properties of a data source read, over
// the databases the export holds, and whether they read past those.
func (document *workspaceExportDocument) computedReach(
	dataSourceID string, computed []storedDatabaseQueryProperty,
) (*databaseComputedReach, bool) {
	reach := newDatabaseComputedReach()
	reach.load(dataSourceID, document.queryProperties(dataSourceID))
	for _, property := range computed {
		reach.read(dataSourceID, property.ID)
	}
	for waiting := reach.waiting(); len(waiting) > 0; waiting = reach.waiting() {
		for _, sourceID := range waiting {
			reach.load(sourceID, document.queryProperties(sourceID))
		}
	}
	for sourceID := range reach.Reached {
		if document.DataSources[sourceID] == nil {
			return reach, true
		}
	}
	return reach, false
}

// queryProperties are a data source's properties as the query rules read
// them; none of one the export doesn't hold.
func (document *workspaceExportDocument) queryProperties(dataSourceID string) []storedDatabaseQueryProperty {
	properties := make([]storedDatabaseQueryProperty, 0, len(document.Properties[dataSourceID]))
	for _, property := range document.Properties[dataSourceID] {
		if stored, ok := workspaceExportQueryProperty(property); ok {
			properties = append(properties, stored)
		}
	}
	return properties
}

// computeAsRead works a data source's formulas and rollups out as the
// exporter's queries do; false where the server no longer gives the database
// to them, whose values the rows the export holds then give.
func (document *workspaceExportDocument) computeAsRead(dataSourceID string, computed []storedDatabaseQueryProperty) bool {
	names := document.names
	if names == nil || names.failed != nil {
		return false
	}
	pageID, err := document.sourcePageID(names.app, dataSourceID)
	if err != nil {
		names.failed = err
	}
	if pageID == "" {
		return false
	}
	job := storedDatabaseQueryJob{
		PrincipalID: document.Principal, WorkspaceID: document.WorkspaceID, ContentOwnerID: document.Payload.AuthorityOwnerID,
		PageID: pageID, DataSourceID: dataSourceID, mentions: screenQueryMentions,
	}
	context, err := loadDatabaseQueryContext(names.app, job)
	if err != nil && err.Error() == errorCodeDatabaseQueryNotFound {
		return false
	}
	if err == nil {
		err = context.People.showEmailsTo(names.app, document.Principal, document.WorkspaceID)
	}
	context.FormulaTime = document.formulaTime()
	for rows := range slices.Chunk(document.Rows[dataSourceID], workspaceExportRowsAsRead) {
		if err == nil {
			err = document.computeRowsAsRead(names.app, job, context, rows, computed)
		}
	}
	if err != nil {
		names.failed = err
	}
	return true
}

// sourcePageID is the page a data source of the exported rows is on: as the
// export holds the data source, or, for one it holds a single page of alone,
// as the server does; "" for one gone since.
func (document *workspaceExportDocument) sourcePageID(app core.App, dataSourceID string) (string, error) {
	if source := document.DataSources[dataSourceID]; source != nil {
		return source.PageID, nil
	}
	pageID := ""
	err := app.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id} AND [[owner]] = {:owner}`).
		Bind(dbx.Params{"id": dataSourceID, "owner": document.Payload.AuthorityOwnerID}).Row(&pageID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return pageID, err
}

func (document *workspaceExportDocument) computeRowsAsRead(
	app core.App, job storedDatabaseQueryJob, context databaseQueryContext, exported []*workspaceExportDocRow, computed []storedDatabaseQueryProperty,
) error {
	ids := make([]string, len(exported))
	for index, row := range exported {
		ids[index] = row.ID
	}
	loaded, err := loadDatabaseQuerySourceRowsByID(app, job, ids)
	if err != nil {
		return err
	}
	rows := make([]storedDatabaseQueryRow, 0, len(ids))
	for _, id := range ids {
		if row, found := loaded[id]; found {
			rows = append(rows, row)
		}
	}
	most := databaseQueryRelatedRowsAtOnce
	if len(exported) == 1 {
		most = databaseRowDependencyEveryRow
	}
	related, within, err := loadDatabaseRowsDependencyClosureWithin(app, job.ContentOwnerID, job.PageID, rows, context, nil, most)
	if err != nil {
		return err
	}
	if !within {
		half := len(exported) / 2
		if err := document.computeRowsAsRead(app, job, context, exported[:half], computed); err != nil {
			return err
		}
		return document.computeRowsAsRead(app, job, context, exported[half:], computed)
	}
	// One of the rows another relates to is read from among them.
	for _, row := range rows {
		if _, found := related[row.ID]; !found {
			related[row.ID] = row
		}
	}
	cells := make(map[string]map[string]graphRowValue, len(related))
	for id, row := range related {
		cells[id] = row.Values
	}
	context.warmMentions(cells)
	context.Together = &databaseRowsTogether{}
	context.primeRelationCells(databaseQueryWindowCells(rows, nil))
	for _, row := range rows {
		worked, err := computeDatabaseRowValues(row, related, context)
		if err != nil {
			return err
		}
		values := make(map[string]databaseComputedValue, len(computed))
		for _, property := range computed {
			if value, found := worked[property.ID]; found {
				values[property.ID] = value
			}
		}
		document.Computed[row.ID] = values
	}
	return nil
}
