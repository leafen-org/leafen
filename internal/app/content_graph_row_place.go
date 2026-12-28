package app

import (
	"database/sql"
	"errors"
	"net/http"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// What a writer saw is resolved against what is stored inside the change's
// transaction: a block's content changed from the base its writer read
// (content_graph_block_merge.go), a property's (content_graph_property_merge.go),
// and a row's place.
//
// A row a change writes carries its place — where it sits among its
// database's rows and the row it sits under — with the values it changes.
// One whose writer left it where the screen showed it (keepsPlace) keeps the
// place it has now: a value changed on a screen that hasn't heard of a move
// made elsewhere — another person's, another tab's, an agent's, or one made
// while this screen was offline and sent once it was back — doesn't put the
// row back where that screen last saw it. A row the change moves takes the
// place it carries.
//
// A row its writer read from the server (existing) that no row holds now
// was deleted for good since — a new row taken back with ⌘Z, a row deleted
// from the trash, elsewhere —: the change is refused as the row not found,
// and isn't what makes it again with only the values that screen changed. A
// row the writer makes isn't marked so, and one marked as keeping its place
// alone, unknown here, takes the place it carries.

// resolveGraphWriterBases resolves the blocks' content, the properties, the
// databases' names and descriptions (content_graph_source_words.go) and the rows' places a change's writer saw against what is stored, and a window's
// table rows it still holds outside a table (content_graph_loose_table_rows_sent.go);
// hooks.SentBlocks are the blocks as they were sent (content_graph_block_base_names.go).
// It tells whether a block is kept otherwise than its writer holds it.
func resolveGraphWriterBases(
	app core.App, doc *crdt.Doc, ownerID, writerID, pageID string, asked []graphOperation, hooks *contentGraphMutationHooks,
) (operations []graphOperation, merged bool, err error) {
	if err := refuseGraphBasesNamingClosed(app, writerID, pageID, hooks.SentBlocks); err != nil {
		return nil, false, err
	}
	if hooks.EnforcePageLock && !hooks.bringsBackStored() {
		if asked, merged, err = readLooseTableRowsSent(app, doc, pageID, asked); err != nil {
			return nil, false, err
		}
	}
	if operations, err = resolveGraphBlockContentUpdates(doc, asked); err != nil {
		return nil, false, err
	}
	if operations, err = mergeGraphPropertyBases(app, ownerID, operations); err != nil {
		return nil, false, err
	}
	if operations, err = graphSourceWordsHeld(app, ownerID, writerID, pageID, operations); err != nil {
		return nil, false, err
	}
	if operations, err = keepGraphRowPlaces(app, ownerID, operations); err != nil {
		return nil, false, err
	}
	return operations, merged || graphBlockContentWasMerged(asked, operations), nil
}

// keepGraphRowPlaces gives each row written as keeping its place the place
// it has, in a copy of the change; a row of another data source than the
// one stored keeps what it carries, refused or taken as before. A row its
// writer read that is gone refuses the change (databaseRowGoneSinceRead).
func keepGraphRowPlaces(app core.App, ownerID string, operations []graphOperation) ([]graphOperation, error) {
	resolved := operations
	copied := false
	for index, operation := range operations {
		if operation.Kind != graphOperationKindUpsertRow || operation.Row == nil || (!operation.Row.KeepsPlace && !operation.Row.Existing) {
			continue
		}
		row := *operation.Row
		keeps, read := row.KeepsPlace, row.Existing
		row.KeepsPlace, row.Existing = false, false
		stored := struct {
			Source   string `db:"data_source_id"`
			Position string `db:"position"`
			Parent   string `db:"subitem_parent_id"`
		}{}
		err := app.DB().NewQuery(`SELECT [[data_source_id]], [[position]], COALESCE([[subitem_parent_id]], '') AS [[subitem_parent_id]]
			FROM {{leafen_database_rows}} WHERE [[owner]] = {:owner} AND [[id]] = {:id}`).
			Bind(dbx.Params{"owner": ownerID, "id": row.ID}).One(&stored)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			if !read {
				break
			}
			if err := databaseRowGoneSinceRead(app, row.ID); err != nil {
				return nil, err
			}
		case err != nil:
			return nil, err
		case keeps && stored.Source == row.DataSourceID:
			row.Position, row.SubitemParentID = stored.Position, nil
			if stored.Parent != "" {
				parent := stored.Parent
				row.SubitemParentID = &parent
			}
		}
		if !copied {
			resolved, copied = append([]graphOperation(nil), operations...), true
		}
		resolved[index] = graphOperation{Kind: graphOperationKindUpsertRow, Row: &row}
	}
	return resolved, nil
}

// databaseRowGoneSinceRead refuses a write of a row its writer read that no
// row holds now, under any owner: it was deleted for good since.
func databaseRowGoneSinceRead(app core.App, rowID string) error {
	var held int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_database_rows}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": rowID}).Row(&held); err != nil {
		return err
	}
	if held != 0 {
		return nil
	}
	return &graphRequestError{
		status: http.StatusNotFound, code: errorCodeDatabaseRowPageNotFound,
		message: "This database item was deleted for good after it was read; a change to it doesn't make it again.",
	}
}
