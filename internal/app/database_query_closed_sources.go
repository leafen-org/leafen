package app

import (
	"encoding/json"
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A query, and a row's own page, read related rows on their database's page
// as that database is read. Someone may read it without the page: a database
// shared with them alone, items of a closed one that are theirs, or one row's
// page. A rollup or a formula through a relation read the other rows and the
// other databases of the page to them all the same, and gave their names and
// sums. The page's closed sources are read here by what of them opens for the
// person: of the query's own source, its items that open alone; of one beside
// it, nothing, as of one on another page closed to them.

// databaseQueryClosedSources are the sources on a query's page closed to the
// person querying.
type databaseQueryClosedSources struct {
	app      core.App
	readerID string
	sources  []string
	// open are the items of the query's own source that open for them.
	open map[string]pageAccessRole
	// closed says of each item asked about whether it is closed to them.
	closed map[string]bool
}

// loadDatabaseQueryClosedSources finds them among the sources its relations
// lead to; nil when there are none. A page in the trash is read by whoever
// may read it there, as it was.
func loadDatabaseQueryClosedSources(
	app core.App, job storedDatabaseQueryJob, targets map[string]string, related []databaseQueryRelatedSource,
) (*databaseQueryClosedSources, error) {
	if job.PrincipalID == "" {
		return nil, nil
	}
	onPage := []string{}
	for _, target := range targets {
		if target == job.DataSourceID {
			onPage = append(onPage, job.DataSourceID)
			break
		}
	}
	for _, source := range related {
		if source.PageID == job.PageID && source.ID != job.DataSourceID {
			onPage = append(onPage, source.ID)
		}
	}
	if len(onPage) == 0 {
		return nil, nil
	}
	found := &databaseQueryClosedSources{app: app, readerID: job.PrincipalID, closed: map[string]bool{}}
	for _, sourceID := range onPage {
		role, err := databaseSourceRoleOf(app, job.PrincipalID, sourceID)
		if err != nil {
			return nil, err
		}
		if role.Role == pageAccessRoleNone {
			found.sources = append(found.sources, sourceID)
		}
	}
	if len(found.sources) == 0 {
		return nil, nil
	}
	if trashed, err := pageInTrashPath(app, job.PageID); err != nil || trashed {
		return nil, err
	}
	slices.Sort(found.sources)
	if found.holds(job.DataSourceID) {
		var err error
		if found.open, err = loadRowsOpenAlone(app, job.PrincipalID, job.DataSourceID); err != nil {
			return nil, err
		}
	}
	return found, nil
}

// holds is whether the source is one of them.
func (closed *databaseQueryClosedSources) holds(dataSourceID string) bool {
	return closed != nil && slices.Contains(closed.sources, dataSourceID)
}

// in is them for a reading that goes on in another transaction or snapshot.
func (closed *databaseQueryClosedSources) in(app core.App) *databaseQueryClosedSources {
	if closed == nil {
		return nil
	}
	return &databaseQueryClosedSources{
		app: app, readerID: closed.readerID, sources: closed.sources, open: closed.open, closed: map[string]bool{},
	}
}

// among are those of the items named that are closed to the person: items of
// a closed source that don't open for them.
func (closed *databaseQueryClosedSources) among(ids []string) map[string]bool {
	if closed == nil {
		return nil
	}
	asked := []string{}
	for _, id := range ids {
		if _, known := closed.closed[id]; known {
			continue
		}
		if _, open := closed.open[id]; !open {
			asked = append(asked, id)
		}
	}
	if len(asked) == 0 {
		return closed.closed
	}
	held, err := closed.held(asked)
	for _, id := range asked {
		// dropped read: an item whose source can't be read is closed, asked again the next time
		closed.closed[id] = err != nil || held[id]
	}
	if err == nil {
		return closed.closed
	}
	told := maps.Clone(closed.closed)
	for _, id := range asked {
		delete(closed.closed, id)
	}
	return told
}

// held are those of the items that are of a closed source.
func (closed *databaseQueryClosedSources) held(ids []string) (map[string]bool, error) {
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	sources, err := json.Marshal(closed.sources)
	if err != nil {
		return nil, err
	}
	found := []string{}
	if err := closed.app.DB().NewQuery(`
		SELECT [[id]] FROM {{leafen_database_rows}} WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))
			AND +[[data_source_id]] IN (SELECT [[value]] FROM json_each({:sources}))
	`).Bind(dbx.Params{"ids": string(encoded), "sources": string(sources)}).Column(&found); err != nil {
		return nil, err
	}
	held := make(map[string]bool, len(found))
	for _, id := range found {
		held[id] = true
	}
	return held, nil
}

// marks tell what is closed and what opens of it from any other reading's.
func (closed *databaseQueryClosedSources) marks() []string {
	if closed == nil {
		return nil
	}
	return append(append([]string{closed.readerID}, closed.sources...), workspaceExportSortedKeys(closed.open)...)
}
