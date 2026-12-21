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
func (api *API) importResource(ctx context.Context, one *importRow) (importWire, error) {
	resource := importWire{Kind: "drive#import", ID: one.id, Source: one.source, State: one.state, ParentID: one.parentID,
		Counted: one.counted, Files: one.files, Bytes: one.bytes, FilesDone: one.filesDone,
		BytesDone: min(one.bytesDone+api.importing.reading(one.id), max(one.bytes, one.bytesDone)),
		Imported:  one.imported, Updated: one.updated, Unchanged: one.unchanged, Failed: one.failed, CreatedTime: one.created,
		MigrationID: one.migration, StartedTime: one.started.String, FinishedTime: one.finished.String}
	if one.folderName.Valid {
		resource.FolderID, resource.FolderName = one.folderID, one.folderName.String
	}
	if one.hadShares {
		at, shared := true, one.shared
		resource.SharedAtSource, resource.Shared = &at, &shared
	}
	if one.reason != "" {
		resource.Reason = &importReasonWire{Code: one.reason, Message: importReason(one.reason)}
	}
	rows, err := api.store.DB().QueryContext(ctx, `SELECT a.seq, a.name, a.size, a.done, COALESCE(u.received, CASE WHEN a.done = 1 OR a.upload_id IS NULL THEN a.size ELSE -1 END)
		FROM import_archives a LEFT JOIN uploads u ON u.id = a.upload_id WHERE a.import_id = ? ORDER BY a.seq`, one.id)
	if err != nil {
		return importWire{}, err
	}
	defer rows.Close()
	resource.Archives = []importArchiveWire{}
	for rows.Next() {
		var seq int
		var name string
		var size, received int64
		var done bool
		if err := rows.Scan(&seq, &name, &size, &done, &received); err != nil {
			return importWire{}, err
		}
		archive := importArchiveWire{Index: seq, Name: name, Size: size, Done: done}
		if received >= 0 {
			archive.Received = &received
		}
		if one.state == "receiving" && !done && received >= 0 && received < size {
			archive.UploadPath = fmt.Sprintf("%simports/%s/archives/%d", ImportPath, one.id, seq)
		}
		resource.Archives = append(resource.Archives, archive)
	}
	return resource, rows.Err()
}
