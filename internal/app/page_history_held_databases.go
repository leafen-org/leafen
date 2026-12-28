package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// databasesTakenBackSQL are the data sources of block moves being taken back.
const databasesTakenBackSQL = `SELECT [[scope]].[[data_source_id]], [[move]].[[destination_page_id]] FROM {{leafen_block_move_jobs}} [[move]]
	JOIN {{leafen_block_move_database_scopes}} [[scope]] ON [[scope]].[[job_id]]=[[move]].[[job_id]]
	WHERE [[move]].[[phase]]='rolling_back'`

// pageHistoryHeldDatabases says which databases a page's history keeps as the
// page's. One being taken back is whole the page's it came from, wherever its
// parts stand so far: kept in part, a version made meanwhile, restored later,
// would take the rest of it away.
type pageHistoryHeldDatabases struct {
	params dbx.Params
	moving bool
}

func pageHistoryDatabasesHeld(app core.App, pageID string) (pageHistoryHeldDatabases, error) {
	back, gone := map[string]string{}, []string{}
	held := pageHistoryHeldDatabases{params: dbx.Params{"pageId": pageID}}
	for _, side := range []string{"source_page_id", "destination_page_id"} {
		rows := []struct {
			DataSourceID      string `db:"data_source_id"`
			DestinationPageID string `db:"destination_page_id"`
		}{}
		if err := app.DB().NewQuery(databasesTakenBackSQL + ` AND [[move]].[[` + side + `]]={:pageId}`).
			Bind(held.params).All(&rows); err != nil {
			return held, err
		}
		for _, row := range rows {
			if side == "source_page_id" {
				back[row.DataSourceID] = row.DestinationPageID
			} else {
				gone = append(gone, row.DataSourceID)
			}
		}
	}
	if held.moving = len(back)+len(gone) > 0; !held.moving {
		return held, nil
	}
	backJSON, err := json.Marshal(back)
	if err != nil {
		return held, err
	}
	goneJSON, err := json.Marshal(gone)
	held.params["back"], held.params["gone"] = string(backJSON), string(goneJSON)
	return held, err
}

// sql is the condition on a record's page and data source, own being what
// makes the record the page's own whatever becomes of its data source: a
// view another block shows a database through.
func (held pageHistoryHeldDatabases) sql(page, source, own string) string {
	if !held.moving {
		return page + `={:pageId}`
	}
	return `(` + page + `={:pageId} AND (` + own + ` OR ` + source + ` NOT IN (SELECT [[value]] FROM json_each({:gone})))
		OR NOT (` + own + `) AND EXISTS(SELECT 1 FROM json_each({:back}) [[away]] WHERE [[away]].[[key]]=` + source + ` AND [[away]].[[value]]=` + page + `))`
}
