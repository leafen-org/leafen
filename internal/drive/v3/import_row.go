package v3

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
)

// importRow is an import as it is kept.
type importRow struct {
	id, userID, source, state, reason, parentID, folderID string
	// door says it comes by a list, mark the mark of the address that takes it.
	door, made, counted, dismissed, hadShares bool
	mark                                      string
	files, bytes, filesDone, bytesDone        int64
	imported, updated, unchanged, failed      int64
	shared                                    int64
	created, updatedTime                      string
	started, finished, folderName             sql.NullString
	// migration is the organization's move it is part of, "" for a person's own.
	migration string
}

const importSelect = `SELECT i.id, i.user_id, i.source, i.state, i.reason, i.parent_id, i.folder_id, i.way = 'list', i.made, i.door,
	NOT EXISTS (SELECT 1 FROM import_archives a WHERE a.import_id = i.id AND a.counted = 0), i.dismissed, i.files, i.bytes, i.files_done,
	i.bytes_done, i.imported, i.updated, i.unchanged, i.failed, i.shared, i.had_shares, i.created_time, i.updated_time, i.started_time, i.finished_time,
	(SELECT f.name FROM files f WHERE f.id = i.folder_id), i.migration_id FROM imports i`

func scanImport(row scanner) (*importRow, error) {
	var one importRow
	err := row.Scan(&one.id, &one.userID, &one.source, &one.state, &one.reason, &one.parentID, &one.folderID, &one.door, &one.made, &one.mark,
		&one.counted, &one.dismissed, &one.files, &one.bytes, &one.filesDone, &one.bytesDone, &one.imported, &one.updated, &one.unchanged,
		&one.failed, &one.shared, &one.hadShares, &one.created, &one.updatedTime, &one.started, &one.finished, &one.folderName, &one.migration)
	if err != nil {
		return nil, err
	}
	return &one, nil
}

// importOf is a person's import, nobody else's — but for one of the
// organization's moves, which its administrators follow and steer.
func (api *API) importOf(ctx context.Context, q querier, person member, id string) (*importRow, error) {
	one, err := scanImport(q.QueryRowContext(ctx, importSelect+` WHERE i.id = ?`, id))
	if err == nil && one.userID != person.UserID {
		runs := false
		if one.migration != "" {
			if runs, err = api.administers(ctx, person.UserID); err != nil {
				return nil, err
			}
		}
		if !runs {
			err = sql.ErrNoRows
		}
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil, &apiError{status: http.StatusNotFound, reason: "notFound", message: "Import not found: " + id + "."}
	}
	return one, err
}

// importResource is the import as its person reads it. state is receiving
// (archives are still to come; those in are unpacked meanwhile), waiting for
// its turn, running, stopped (reason says why when the person didn't) or
// done; files and bytes are all there is to look at once counted.
func (api *API) importResource(ctx context.Context, one *importRow) (map[string]any, error) {
	resource := map[string]any{"kind": "drive#import", "id": one.id, "source": one.source, "state": one.state, "parentId": one.parentID,
		"counted": one.counted, "files": one.files, "bytes": one.bytes, "filesDone": one.filesDone,
		"bytesDone": min(one.bytesDone+api.importing.reading(one.id), max(one.bytes, one.bytesDone)),
		"imported":  one.imported, "updated": one.updated, "unchanged": one.unchanged, "failed": one.failed, "createdTime": one.created}
	if one.folderName.Valid {
		resource["folderId"], resource["folderName"] = one.folderID, one.folderName.String
	}
	if one.hadShares {
		resource["sharedAtSource"], resource["shared"] = true, one.shared
	}
	if one.migration != "" {
		resource["migrationId"] = one.migration
	}
	if one.reason != "" {
		resource["reason"] = map[string]any{"code": one.reason, "message": importReason(one.reason)}
	}
	if one.started.Valid {
		resource["startedTime"] = one.started.String
	}
	if one.finished.Valid {
		resource["finishedTime"] = one.finished.String
	}
	rows, err := api.store.DB().QueryContext(ctx, `SELECT a.seq, a.name, a.size, a.done, COALESCE(u.received, CASE WHEN a.done = 1 OR a.upload_id IS NULL THEN a.size ELSE -1 END)
		FROM import_archives a LEFT JOIN uploads u ON u.id = a.upload_id WHERE a.import_id = ? ORDER BY a.seq`, one.id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	archives := []any{}
	for rows.Next() {
		var seq int
		var name string
		var size, received int64
		var done bool
		if err := rows.Scan(&seq, &name, &size, &done, &received); err != nil {
			return nil, err
		}
		archive := map[string]any{"index": seq, "name": name, "size": size, "done": done}
		if received >= 0 {
			archive["received"] = received
		}
		if one.state == "receiving" && !done && received >= 0 && received < size {
			archive["uploadPath"] = fmt.Sprintf("%simports/%s/archives/%d", ImportPath, one.id, seq)
		}
		archives = append(archives, archive)
	}
	resource["archives"] = archives
	return resource, rows.Err()
}
