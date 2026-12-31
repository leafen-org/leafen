package app

import "encoding/json"

// orderWorkspaceImportArchiveViews gives the archive's views that keep no
// order of their own the one they show: their data source's rows as they are
// placed (database_view_own_order.go). An archive of a workspace whose views
// shared their database's one order comes in with each keeping it, its rows
// written after its views.
func orderWorkspaceImportArchiveViews(db workspaceImportArchiveNamer) error {
	sources, err := workspaceImportArchiveTexts(db, `
		SELECT DISTINCT source.source_id FROM entities AS view
		JOIN entities AS source ON source.kind = ? AND source.source_id = json_extract(view.value_json, '$.dataSourceId')
		WHERE view.kind = ? AND COALESCE(json_type(view.value_json, '$.config.rowOrder'), '') <> 'array'
			AND json_type(view.value_json, '$.config') = 'object'
	`, workspaceExportItemDataSource, workspaceExportItemView)
	if err != nil {
		return err
	}
	for _, source := range sources {
		rows, err := workspaceImportArchiveTexts(db, `
			SELECT source_id FROM entities
			WHERE kind = ? AND page_id = (SELECT page_id FROM entities WHERE kind = ? AND source_id = ?)
				AND json_extract(value_json, '$.dataSourceId') = ?
			ORDER BY json_extract(value_json, '$.position'), source_id LIMIT ?
		`, workspaceExportItemRow, workspaceExportItemDataSource, source, source, importViewPlacedRowsMax+1)
		if err != nil {
			return err
		}
		if len(rows) > importViewPlacedRowsMax {
			continue
		}
		order, err := json.Marshal(append([]string{}, rows...))
		if err != nil {
			return err
		}
		if _, err := db.Exec(`
			UPDATE entities SET value_json = json_set(value_json, '$.config.rowOrder', json(?))
			WHERE kind = ? AND json_extract(value_json, '$.dataSourceId') = ?
				AND COALESCE(json_type(value_json, '$.config.rowOrder'), '') <> 'array'
				AND json_type(value_json, '$.config') = 'object'
		`, string(order), workspaceExportItemView, source); err != nil {
			return workspaceImportStorageError(err)
		}
	}
	return nil
}
