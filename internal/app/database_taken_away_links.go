package app

import (
	"database/sql"
	"encoding/json"
	"sync"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A block that only links other databases holds nothing of its own, so none
// of it goes to a trash when its page's editor takes it away. An undo put it
// back as a new link, refused once the database it showed was in the trash,
// gone, or closed to who undid it ("The database to link was not found."),
// and left the page without it. The page's history has the block as it last
// stood, and its views with it: what it held is read there, and it comes back
// by the rule every database does (database_kept_links.go).

// loadTakenAwayLinkedDatabase is the content such a block left its page with,
// and what reads its views as they were then.
func loadTakenAwayLinkedDatabase(app core.App, pageID, blockID string) (string, func() ([]graphDatabaseView, error), bool, error) {
	span := struct {
		Type         string        `db:"type"`
		Content      string        `db:"content"`
		ValidThrough sql.NullInt64 `db:"valid_through"`
	}{}
	found, err := queryOne(app.DB().NewQuery(`
		SELECT [[type]], [[content]], [[valid_through]]
		FROM {{`+pageHistoryBlockSpansTable+`}} INDEXED BY [[`+pageHistoryBlockSpansBlockIndex+`]]
		WHERE [[block_id]] = {:id} AND [[page_id]] = {:pageId}
			AND NOT EXISTS (SELECT 1 FROM {{leafen_blocks}} WHERE [[id]] = {:id})
		ORDER BY [[valid_from]] DESC LIMIT 1
	`).Bind(dbx.Params{"id": blockID, "pageId": pageID}), &span)
	if err != nil || !found || !span.ValidThrough.Valid || span.Type != graphBlockTypeInlineDatabase {
		return "", nil, false, err
	}
	content, err := parseDatabaseContainerBlockContent(json.RawMessage(span.Content))
	// dropped read: one that isn't a linked database's is no link to bring back
	if err != nil || !content.LinkedDatabaseSource {
		return "", nil, false, nil
	}
	return span.Content, sync.OnceValues(func() ([]graphDatabaseView, error) {
		state, err := materializePageHistoryVersion(app, pageID, int(span.ValidThrough.Int64))
		if err != nil {
			return nil, err
		}
		views := []graphDatabaseView{}
		for sourceID, database := range state.Databases {
			for _, view := range database.Views {
				if view.ContainerID == blockID {
					views = append(views, graphDatabaseView{
						ID: view.ID, DataSourceID: sourceID, ContainerID: blockID, Type: view.Type,
						Name: view.Name, Position: view.Position, Config: view.Config,
					})
				}
			}
		}
		return views, nil
	}), true, nil
}
