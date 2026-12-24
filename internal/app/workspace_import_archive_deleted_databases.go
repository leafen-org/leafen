package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An archive gives a database in the trash of deleted databases on its first
// data source's line (deletedDatabase), its block on no line of its own. The
// block takes an imported name as well, so that a database showing its
// sources still links it: a workspace holding one linked database whose
// source was in the trash came back from its own archive not at all.
//
// A database may be both, its block standing on its page while its line says
// the trash has it, in an archive of a server where a restored version
// brought it back halfway (database_half_back.go). It comes in as its page
// shows it, and its views as the page has them, not as the trash kept them.

// workspaceImportArchiveNamer is the archive's own file, or a transaction of it.
type workspaceImportArchiveNamer interface {
	Exec(string, ...any) (sql.Result, error)
	Query(string, ...any) (*sql.Rows, error)
}

// nameWorkspaceImportArchiveDeletedDatabases gives the archive's deleted
// databases, and the views they keep, their imported names once every line
// has its own, and lets go of the trash's word on those whose block stands.
func nameWorkspaceImportArchiveDeletedDatabases(db workspaceImportArchiveNamer, idSalt string) error {
	if _, err := db.Exec(`
		UPDATE entities SET value_json = json_remove(value_json, '$.deletedDatabase')
		WHERE kind = ? AND json_type(value_json, '$.deletedDatabase') = 'object' AND EXISTS (
			SELECT 1 FROM entities AS block WHERE block.kind IN (?, ?)
				AND block.source_id = json_extract(entities.value_json, '$.deletedDatabase.blockId')
				AND json_extract(block.value_json, '$.type') = 'inline_database')
	`, workspaceExportItemDataSource, workspaceExportItemBlock, workspaceExportItemRowPageBlock); err != nil {
		return workspaceImportStorageError(err)
	}
	if err := trashWorkspaceImportArchiveLinkedDatabases(db); err != nil {
		return err
	}
	named, err := workspaceImportArchiveTexts(db,
		`SELECT json_extract(value_json, '$.deletedDatabase') FROM entities WHERE kind = ? AND json_type(value_json, '$.deletedDatabase') = 'object' ORDER BY sequence`,
		workspaceExportItemDataSource)
	if err != nil {
		return err
	}
	for _, encoded := range named {
		deleted := map[string]any{}
		if json.Unmarshal([]byte(encoded), &deleted) != nil {
			return workspaceImportInputError()
		}
		if id, _ := deleted["blockId"].(string); id != "" && len(id) <= maxGraphIdentifierLength {
			if _, err := db.Exec(`INSERT OR IGNORE INTO mappings (source_id, target_id, kind) VALUES (?, ?, ?)`,
				id, workspaceImportArchiveMappedID(idSalt, workspaceExportItemBlock, id), workspaceExportItemBlock); err != nil {
				return workspaceImportStorageError(err)
			}
		}
		if err := nameWorkspaceImportArchiveDeletedViews(db, idSalt, deleted); err != nil {
			return err
		}
	}
	return nil
}

// trashWorkspaceImportArchiveLinkedDatabases has the archive say of each
// database its blocks link, whose sources it holds in no database, that the
// trash has it. Leafen up to 0.10.2 wrote the lines of a database in the
// trash and not that it was there: what linked it alone says which it was,
// and lost its tabs of it. How long it had been there isn't known, so its
// days there don't end.
func trashWorkspaceImportArchiveLinkedDatabases(db workspaceImportArchiveNamer) error {
	blocks, err := workspaceImportArchiveDatabaseBlocks(db)
	if err != nil {
		return err
	}
	standing, owned := map[string]bool{}, map[string]bool{}
	for _, block := range blocks {
		standing[block.id] = true
		for _, id := range block.content.ownDataSourceIDs() {
			owned[id] = true
		}
	}
	containers, err := workspaceImportArchiveTexts(db, `SELECT source_id FROM entities WHERE kind = ?`, workspaceExportItemDatabaseContainer)
	if err != nil {
		return err
	}
	deleted, err := workspaceImportArchiveTexts(db,
		`SELECT json_extract(value_json, '$.deletedDatabase') FROM entities WHERE kind = ? AND json_type(value_json, '$.deletedDatabase') = 'object'`,
		workspaceExportItemDataSource)
	if err != nil {
		return err
	}
	for _, id := range containers {
		standing[id] = true
	}
	for _, encoded := range deleted {
		database := archiveDeletedDatabase{}
		if json.Unmarshal([]byte(encoded), &database) != nil {
			continue
		}
		standing[database.BlockID] = true
		if content, err := parseDatabaseContainerBlockContent(database.Content); err == nil {
			for _, id := range content.ownDataSourceIDs() {
				owned[id] = true
			}
		}
	}
	order, sources := []string{}, map[string][]string{}
	for _, block := range blocks {
		for _, member := range block.content.linkedMemberList() {
			if member.SourceContainerID == "" || standing[member.SourceContainerID] || owned[member.DataSourceID] {
				continue
			}
			if _, met := sources[member.SourceContainerID]; !met {
				order = append(order, member.SourceContainerID)
			}
			sources[member.SourceContainerID] = append(sources[member.SourceContainerID], member.DataSourceID)
			owned[member.DataSourceID] = true
		}
	}
	for _, id := range order {
		if err := trashWorkspaceImportArchiveLinkedDatabase(db, id, sources[id]); err != nil {
			return err
		}
	}
	return nil
}

// trashWorkspaceImportArchiveLinkedDatabase writes the trash's word on one,
// with those of its sources on the page of its first, on that one's line.
func trashWorkspaceImportArchiveLinkedDatabase(db workspaceImportArchiveNamer, containerID string, sources []string) error {
	encoded, err := json.Marshal(sources)
	if err != nil {
		return err
	}
	rows, err := db.Query(`
		SELECT source.sequence, source.source_id, source.page_id, COALESCE(json_extract(source.value_json, '$.title'), ''),
			COALESCE((SELECT view.source_id FROM entities AS view WHERE view.kind = ? AND view.page_id = source.page_id
				AND json_extract(view.value_json, '$.dataSourceId') = source.source_id
				AND COALESCE(json_extract(view.value_json, '$.containerId'), '') = ''
				ORDER BY json_extract(view.value_json, '$.position'), view.source_id LIMIT 1), '')
		FROM json_each(?) AS named JOIN entities AS source ON source.kind = ? AND source.source_id = named.value
		ORDER BY named.key
	`, workspaceExportItemView, string(encoded), workspaceExportItemDataSource)
	if err != nil {
		return workspaceImportStorageError(err)
	}
	first, pageID, viewID, own := int64(-1), "", "", []string{}
	deleted := archiveDeletedDatabase{BlockID: containerID, DeletedAt: time.Now().UTC().UnixMilli()}
	for rows.Next() {
		sequence, id, page, title, view := int64(0), "", "", "", ""
		if rows.Scan(&sequence, &id, &page, &title, &view) != nil {
			rows.Close()
			return workspaceImportInputError()
		}
		if first < 0 {
			first, pageID, viewID, deleted.Title = sequence, page, view, title
		}
		if page == pageID {
			own = append(own, id)
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return workspaceImportStorageError(err)
	}
	if first < 0 {
		return nil
	}
	if deleted.Content, err = json.Marshal(withDatabaseContainerMembers(map[string]any{"viewId": viewID}, own, nil)); err != nil {
		return err
	}
	value, err := json.Marshal(deleted)
	if err != nil {
		return err
	}
	if _, err := db.Exec(`UPDATE entities SET value_json = json_set(value_json, '$.deletedDatabase', json(?)) WHERE sequence = ?`,
		string(value), first); err != nil {
		return workspaceImportStorageError(err)
	}
	return nil
}

// workspaceImportArchiveDatabaseBlock is a database's block on its page.
type workspaceImportArchiveDatabaseBlock struct {
	id      string
	content databaseContainerBlockContent
}

// workspaceImportArchiveDatabaseBlocks are the archive's, in its order, those
// that don't read left out.
func workspaceImportArchiveDatabaseBlocks(db workspaceImportArchiveNamer) ([]workspaceImportArchiveDatabaseBlock, error) {
	encoded, err := workspaceImportArchiveTexts(db, `
		SELECT json_object('id', source_id, 'content', json_extract(value_json, '$.content')) FROM entities
		WHERE kind IN (?, ?) AND json_extract(value_json, '$.type') = 'inline_database' ORDER BY sequence
	`, workspaceExportItemBlock, workspaceExportItemRowPageBlock)
	if err != nil {
		return nil, err
	}
	blocks := make([]workspaceImportArchiveDatabaseBlock, 0, len(encoded))
	for _, text := range encoded {
		value := struct {
			ID      string          `json:"id"`
			Content json.RawMessage `json:"content"`
		}{}
		if json.Unmarshal([]byte(text), &value) != nil {
			continue
		}
		if content, err := parseDatabaseContainerBlockContent(value.Content); err == nil {
			blocks = append(blocks, workspaceImportArchiveDatabaseBlock{id: value.ID, content: content})
		}
	}
	return blocks, nil
}

// workspaceImportArchiveTexts reads a column of text of the archive's own file.
func workspaceImportArchiveTexts(db workspaceImportArchiveNamer, query string, arguments ...any) ([]string, error) {
	rows, err := db.Query(query, arguments...)
	if err != nil {
		return nil, workspaceImportStorageError(err)
	}
	texts := []string{}
	for rows.Next() {
		text := ""
		if rows.Scan(&text) != nil {
			rows.Close()
			return nil, workspaceImportInputError()
		}
		texts = append(texts, text)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, workspaceImportStorageError(err)
	}
	return texts, nil
}

// workspaceImportArchiveDatabaseHolds says whether a database of the archive
// has a source: by its line, by its block alone, as one brought back halfway
// stands, or by the trash's word on a deleted one.
func workspaceImportArchiveDatabaseHolds(db workspaceImportArchiveReferenceValidator, containerID, dataSourceID string) (bool, error) {
	encoded := ""
	err := db.QueryRow(`SELECT value_json FROM entities WHERE kind = ? AND source_id = ?`,
		workspaceExportItemDatabaseContainer, containerID).Scan(&encoded)
	if err == nil {
		container := archiveDatabaseContainerValue{}
		return json.Unmarshal([]byte(encoded), &container) == nil && container.Kind == databaseContainerKindSource &&
			slices.Contains(container.DataSourceIDs, dataSourceID), nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return false, workspaceImportStorageError(err)
	}
	holds := false
	if err := db.QueryRow(`
		SELECT EXISTS (SELECT 1 FROM entities WHERE kind IN (?, ?) AND source_id = ?
				AND json_extract(value_json, '$.type') = 'inline_database')
			OR EXISTS (SELECT 1 FROM entities WHERE kind = ? AND json_extract(value_json, '$.deletedDatabase.blockId') = ?)
	`, workspaceExportItemBlock, workspaceExportItemRowPageBlock, containerID,
		workspaceExportItemDataSource, containerID).Scan(&holds); err != nil {
		return false, workspaceImportStorageError(err)
	}
	return holds, nil
}

// loadStagedDeletedDatabaseReference is a source of a database an archive
// puts in the trash as it comes in, for a page of the same import to link: it
// is in the trash once the import is done, as it was where the archive was
// made. sql.ErrNoRows says it is none of these.
func loadStagedDeletedDatabaseReference(
	app core.App, current pageAuthorization, pageID, sourceContainerID, dataSourceID string,
) (linkedDatabaseReferenceRow, error) {
	row := linkedDatabaseReferenceRow{}
	if sourceContainerID == "" {
		return row, sql.ErrNoRows
	}
	if err := app.DB().NewQuery(`
		SELECT {:containerId} AS [[source_container_id]], [[source]].[[owner]], [[source]].[[workspace_id]],
			[[source]].[[page_id]] AS [[source_page_id]], [[source]].[[id]] AS [[data_source_id]]
		FROM {{leafen_workspace_archive_import_task_settings}} AS [[held]]
		JOIN {{leafen_data_sources}} AS [[first]] ON [[first]].[[id]] = [[held]].[[data_source_id]]
		JOIN {{leafen_data_sources}} AS [[source]] ON [[source]].[[id]] = {:dataSourceId}
			AND [[source]].[[page_id]] = [[first]].[[page_id]]
		WHERE json_extract([[held]].[[settings_json]], '$.deletedDatabase.blockId') = {:containerId}
			AND [[source]].[[owner]] = {:owner} AND [[source]].[[workspace_id]] = {:workspaceId}
		LIMIT 1
	`).Bind(dbx.Params{
		"containerId": sourceContainerID, "dataSourceId": dataSourceID,
		"owner": current.Workspace.OwnerID, "workspaceId": current.Workspace.WorkspaceID,
	}).One(&row); err != nil {
		return row, err
	}
	if together, err := pagesStagedTogether(app, current, pageID, row.SourcePageID); err != nil {
		return row, err
	} else if !together && row.SourcePageID != pageID {
		return row, sql.ErrNoRows
	}
	return row, nil
}
