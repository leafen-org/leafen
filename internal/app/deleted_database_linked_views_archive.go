package app

import (
	"database/sql"
	"encoding/json"
	"slices"
)

// A deleted database goes in a Leafen file with its views of other databases'
// sources too, as its record keeps them (deleted_database_linked_views.go).
// They stand on no line of the file: the database's own line holds them, and
// they take names of their own as they come in, so what names them — the
// database's block, a dashboard's rows — goes on naming them.

// deletedDatabaseArchiveViews are the views a deleted database's record keeps
// (linkedViews), of the sources its block still shows in the file.
func deletedDatabaseArchiveViews(linkedViews string, content json.RawMessage) []graphDatabaseView {
	views := []graphDatabaseView{}
	parsed, err := parseDatabaseContainerBlockContent(content)
	if err != nil || json.Unmarshal([]byte(linkedViews), &views) != nil {
		return nil
	}
	shown := parsed.memberDataSourceIDs()
	return slices.DeleteFunc(views, func(view graphDatabaseView) bool { return !slices.Contains(shown, view.DataSourceID) })
}

// nameWorkspaceImportArchiveDeletedViews gives the views an archived deleted
// database keeps their imported names, once the archive's own views have
// theirs. One whose name is another view's keeps that one's, and doesn't
// come in.
func nameWorkspaceImportArchiveDeletedViews(db workspaceImportArchiveNamer, idSalt string, deleted map[string]any) error {
	views, _ := deleted["views"].([]any)
	for _, entry := range views {
		view, _ := entry.(map[string]any)
		id, _ := view["id"].(string)
		if id == "" || len(id) > maxGraphIdentifierLength {
			continue
		}
		if _, err := db.Exec(`INSERT OR IGNORE INTO mappings (source_id, target_id, kind) VALUES (?, ?, ?)`,
			id, workspaceImportArchiveMappedID(idSalt, workspaceExportItemView, id), workspaceExportItemView); err != nil {
			return workspaceImportInputError()
		}
	}
	return nil
}

// workspaceImportArchiveDeletedViews are a deleted database's views by the
// imported names, left out where one doesn't read or its source isn't in the
// file.
func workspaceImportArchiveDeletedViews(db *sql.DB, views []graphDatabaseView) ([]graphDatabaseView, error) {
	named := []graphDatabaseView{}
	for _, view := range views {
		id, err := workspaceImportArchiveHeldName(db, workspaceExportItemView, view.ID)
		if err != nil {
			return nil, err
		}
		var stands bool
		if err := db.QueryRow(`SELECT EXISTS (SELECT 1 FROM entities WHERE kind = ? AND source_id = ?)`,
			workspaceExportItemView, view.ID).Scan(&stands); err != nil {
			return nil, workspaceImportStorageError(err)
		} else if stands {
			continue
		}
		source, err := workspaceImportArchiveHeldName(db, workspaceExportItemDataSource, view.DataSourceID)
		if err != nil {
			return nil, err
		}
		if id == "" || source == "" {
			continue
		}
		config, err := rewriteWorkspaceImportArchiveJSON(db, view.Config)
		if workspaceImportRefusal(err) != nil {
			continue
		}
		if err != nil {
			return nil, err
		}
		view.ID, view.DataSourceID, view.Config = id, source, config
		named = append(named, view)
	}
	return named, nil
}
