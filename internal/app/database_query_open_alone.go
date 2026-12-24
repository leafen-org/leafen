package app

import (
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A Public API connection or an agent reads a relation to a database closed
// to it by the pages of it that open for it alone: one shared with its
// person by itself, or one its grant or token names. Its row pages give
// those (relationRowOpener), so its queries filter by them too, and read the
// relation as empty only where the cell names none of them: asked for the
// rows related to a page it reads, a query found none, and the relation it
// had just answered with was empty to it.

// databaseQueryRowsOpenAlone are the pages of the query's closed related
// databases that open for its reading, sorted; none for a person's own
// reading, whose screen marks what it can't open itself.
func databaseQueryRowsOpenAlone(app core.App, job storedDatabaseQueryJob, related databaseQueryRelatedSources) ([]string, error) {
	if job.mentions.opener == nil {
		return nil, nil
	}
	open := []string{}
	var opens relationRowOpener
	for _, source := range related.Sources {
		if slices.Contains(related.ReadablePages, source.PageID) {
			continue
		}
		given, err := dataSourcePagesGivenAlone(app, job.PrincipalID, source.ID)
		if err != nil {
			return nil, err
		}
		named, err := databaseRowsAmong(app, source.ID, job.mentions.given)
		if err != nil {
			return nil, err
		}
		if opens == nil {
			opens = job.mentions.opener(app, job.WorkspaceID)
		}
		for _, id := range append(given, named...) {
			opened, err := opens(id)
			if err != nil {
				return nil, err
			}
			if opened {
				open = append(open, id)
			}
		}
	}
	slices.Sort(open)
	return slices.Compact(open), nil
}

// databaseRowsAmong are those of the pages named that are a data source's.
func databaseRowsAmong(app core.App, dataSourceID string, ids []string) ([]string, error) {
	rows := []string{}
	if len(ids) == 0 {
		return rows, nil
	}
	encoded, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	err = app.DB().NewQuery(`
		SELECT [[id]] FROM {{leafen_database_rows}}
		WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND +[[data_source_id]] = {:source} ORDER BY [[id]]
	`).Bind(dbx.Params{"ids": string(encoded), "source": dataSourceID}).Column(&rows)
	return rows, err
}

// closedRelationAsRead is a cell of a relation closed to the reading
// (ClosedRelations) as it reads it: the pages it names that open for the
// reading alone, false where it names none.
func (context databaseQueryContext) closedRelationAsRead(value graphRowValue) (graphRowValue, bool) {
	if len(context.OpenAlone) == 0 {
		return graphRowValue{}, false
	}
	kept := slices.DeleteFunc(graphRelationRowIDs(value.Value), func(id string) bool { return !context.OpenAlone[id] })
	if len(kept) == 0 {
		return graphRowValue{}, false
	}
	encoded, err := json.Marshal(kept)
	if err != nil {
		return graphRowValue{}, false
	}
	return graphRowValue{Type: value.Type, Value: encoded, Spans: value.Spans}, true
}
