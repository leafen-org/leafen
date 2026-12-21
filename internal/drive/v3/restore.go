package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"leafen.org/leafen/internal/drive/store"
)

// Bringing back what was deleted for good in the last 25 days, as Google's
// admin console restores a person's or a shared drive's data for a span of
// days: each item goes back where it was, out of the trash, with its
// permissions, versions, comments and all else that was its own
// (purged.go); one whose folder is gone goes to the top of My
// Drive or of its shared drive. The routes and what they carry are
// contracts/drive-restore-wire.json's.

func (api *API) restoreRoutes(handle func(string, func(http.ResponseWriter, *http.Request, member))) {
	// A custom method's segment is matched whole: …/{userKey}:restoreData is
	// …/{userKey}, and …/{driveId}/data:restore is …/{driveId}/{action}.
	handle(usersRestoreDataHTTPMethod+" "+strings.TrimSuffix(usersRestoreDataPath, ":restoreData"), api.admin(api.restoreUserData))
	handle(sharedDrivesRestoreDataHTTPMethod+" "+strings.TrimSuffix(sharedDrivesRestoreDataPath, "data:restore")+"{action}", api.admin(api.restoreDriveData))
}

// Where a person's and a shared drive's data are brought back, as the
// agent's tools ask for it.
const (
	UserDataRestorePath  = usersRestoreDataPath
	DriveDataRestorePath = sharedDrivesRestoreDataPath
)

// span is the times the restore covers, within the last 25 days.
func (span restoreSpan) bounds() (string, string, error) {
	earliest := time.Now().Add(-driveKept)
	from, to := earliest, time.Now()
	if span.From != "" {
		parsed, err := time.Parse(time.RFC3339, span.From)
		if err != nil {
			return "", "", invalid("from takes an RFC 3339 time.")
		}
		if parsed.After(from) {
			from = parsed
		}
	}
	if span.To != "" {
		parsed, err := time.Parse(time.RFC3339, span.To)
		if err != nil {
			return "", "", invalid("to takes an RFC 3339 time.")
		}
		to = parsed
	}
	return from.UTC().Format(timeLayout), to.UTC().Format(timeLayout), nil
}

// restoreUserData brings back a person's My Drive items deleted in the span
// (POST …/users/{userKey}:restoreData).
func (api *API) restoreUserData(response http.ResponseWriter, request *http.Request, person member) {
	key, ok := strings.CutSuffix(request.PathValue("userKey"), ":restoreData")
	if !ok {
		writeError(response, http.StatusNotFound, "notFound", "Not found")
		return
	}
	var span restoreSpan
	if err := readJSON(request.Body, &span); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	ctx := request.Context()
	db := api.store.DB()
	var userID string
	key, err := api.userKey(ctx, key)
	if err == nil {
		err = db.QueryRowContext(ctx, `SELECT user_id FROM members WHERE organization_id = ? AND user_id = ?`,
			person.organizationID, key).Scan(&userID)
	}
	if errors.Is(err, sql.ErrNoRows) {
		writeError(response, http.StatusNotFound, "notFound", "Resource Not Found: userKey")
		return
	}
	if err != nil {
		writeBackendError(response)
		return
	}
	api.restoreWhere(response, request, span, `owner_id = ? AND drive_id IS NULL`, userID, "USER_EMAIL", api.addressOf(ctx, userID))
}

// restoreDriveData brings back a shared drive's items deleted in the span
// (POST …/sharedDrives/{id}/data:restore).
func (api *API) restoreDriveData(response http.ResponseWriter, request *http.Request, person member) {
	if request.PathValue("action") != "data:restore" {
		writeError(response, http.StatusNotFound, "notFound", "Not found")
		return
	}
	var span restoreSpan
	if err := readJSON(request.Body, &span); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	id := request.PathValue("driveId")
	var live bool
	if err := api.store.DB().QueryRowContext(request.Context(), `SELECT EXISTS (SELECT 1 FROM drives WHERE id = ? AND organization_id = ?
		AND deleted_time IS NULL)`, id, person.organizationID).Scan(&live); err != nil {
		writeBackendError(response)
		return
	}
	if !live {
		writeError(response, http.StatusNotFound, "notFound", "Shared drive not found: "+id)
		return
	}
	api.restoreWhere(response, request, span, `drive_id = ?`, id, "SHARED_DRIVE_NAME", api.driveName(request.Context(), id))
}

// restoreWhere brings back what a condition names, whose it was said in the
// administrators' log by about, a parameter's name and value.
func (api *API) restoreWhere(response http.ResponseWriter, request *http.Request, span restoreSpan, condition, arg string, about ...string) {
	from, to, err := span.bounds()
	if err != nil {
		writeFailure(response, err)
		return
	}
	restored, err := restoreInTurns(request.Context(), api.store.DB(), &api.requests, `SELECT id, COALESCE(parent_id, '') FROM purged_files WHERE `+condition+`
		AND purged_time >= ? AND purged_time <= ? ORDER BY purged_time, purge_root, purge_depth`, arg, from, to)
	if err == nil {
		// What others own that was in a folder of these goes back in it.
		err = api.putBackRestored(request.Context())
	}
	if err != nil {
		writeBackendError(response)
		return
	}
	api.tellLog(request.Context(), "DRIVE_DATA_RESTORE", append([]string{"BEGIN_DATE_TIME", from, "END_DATE_TIME", to}, about...)...)
	writeJSON(response, http.StatusOK, restoredWire{Restored: restored})
}

// restoreTurn and restoreMost are how many items one write of a restore
// brings back: the fewest while others wait for the drive and the most
// alone (pace), so bringing back a large drive never holds the drive's one
// connection from them, and what came back stays back if it stops.
const (
	restoreTurn = 100
	restoreMost = 3200
)

// restoreInTurns puts the items a query names back — each with the folder
// it was in —, parents before what they held (foldersFirst), restoreTurn of
// them in each short write, and says how many came back; one that is back
// already is left as it is.
func restoreInTurns(ctx context.Context, db *store.DB, counted *requests, query string, args ...any) (int, error) {
	ids, err := foldersFirst(ctx, db, query, args...)
	if err != nil {
		return 0, err
	}
	restored := 0
	turns := newPace(ctx, db, counted, restoreTurn, restoreMost)
	for start := 0; start < len(ids); {
		if start > 0 {
			if err := turns.next(ctx); err != nil {
				return restored, err
			}
		}
		end := min(start+turns.size(), len(ids))
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return restored, err
		}
		back, err := restoreIDs(ctx, tx, ids[start:end])
		if err == nil {
			err = tx.Commit()
		}
		if err != nil {
			tx.Rollback()
			return restored, err
		}
		restored += back
		start = end
	}
	return restored, nil
}

// foldersFirst are the ids a query finds, each with its folder's, in its
// order but for an item whose folder comes back too: the folder is before
// it, whenever either went. A folder deleted after what it held — the rest
// of a deletion that stopped halfway, or days later — would otherwise come
// back to find its files at the top of the drive, and nothing left to say
// where they were.
func foldersFirst(ctx context.Context, q querier, query string, args ...any) ([]string, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var found []string
	folder := map[string]string{}
	for rows.Next() {
		var id, in string
		if err := rows.Scan(&id, &in); err != nil {
			return nil, err
		}
		found = append(found, id)
		folder[id] = in
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(found))
	placed := map[string]bool{}
	for _, id := range found {
		// The item and the folders above it that come back too, nearest first.
		var above []string
		for at := id; !placed[at]; at = folder[at] {
			if _, back := folder[at]; !back {
				break
			}
			placed[at] = true
			above = append(above, at)
		}
		for at := len(above) - 1; at >= 0; at-- {
			ids = append(ids, above[at])
		}
	}
	return ids, nil
}

// idsOf are the ids a query finds.
func idsOf(ctx context.Context, q querier, query string, args ...any) ([]string, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// restoreIDs puts purged items back, in the order given, and says how many
// came back.
func restoreIDs(ctx context.Context, q querier, ids []string) (int, error) {
	columns, err := columnsOf(ctx, q, "files")
	if err != nil {
		return 0, err
	}
	selected := make([]string, len(columns))
	for at, column := range columns {
		selected[at] = column
		if column == "parent_id" {
			selected[at] = "?"
		}
	}
	insert := `INSERT INTO files (` + strings.Join(columns, ", ") + `) SELECT ` + strings.Join(selected, ", ") + ` FROM purged_files WHERE id = ?`
	var restored []string
	for _, id := range ids {
		var back bool
		if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM files WHERE id = ?)`, id).Scan(&back); err != nil {
			return 0, err
		}
		if back {
			continue
		}
		var parent, drive, owner sql.NullString
		if err := q.QueryRowContext(ctx, `SELECT parent_id, drive_id, owner_id FROM purged_files WHERE id = ?`, id).Scan(&parent, &drive, &owner); err != nil {
			return 0, err
		}
		var there bool
		if parent.Valid {
			if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM files WHERE id = ?)`, parent.String).Scan(&there); err != nil {
				return 0, err
			}
		}
		if !there {
			switch {
			case drive.Valid:
				parent = drive
			case owner.Valid:
				if err := q.QueryRowContext(ctx, `SELECT root_folder_id FROM members WHERE user_id = ?`, owner.String).Scan(&parent); err != nil {
					return 0, err
				}
			default:
				continue
			}
		}
		if _, err := q.ExecContext(ctx, insert, parent, id); err != nil {
			return 0, err
		}
		for _, statement := range []string{
			`UPDATE files SET trashed = 0, explicitly_trashed = 0, trashed_time = NULL, returned_time = strftime('%Y-%m-%dT%H:%M:%fZ', 'now') WHERE id = ?`,
			`INSERT INTO revisions SELECT * FROM purged_revisions WHERE file_id = ?`,
			`INSERT INTO permissions SELECT * FROM purged_permissions WHERE file_id = ?`,
			`INSERT INTO comments SELECT * FROM purged_comments WHERE file_id = ?`,
			`INSERT INTO comment_replies SELECT * FROM purged_comment_replies WHERE comment_id IN (SELECT id FROM purged_comments WHERE file_id = ?)`,
			`DELETE FROM purged_comment_replies WHERE comment_id IN (SELECT id FROM purged_comments WHERE file_id = ?)`,
			`DELETE FROM purged_comments WHERE file_id = ?`,
			`DELETE FROM purged_revisions WHERE file_id = ?`,
			`DELETE FROM purged_permissions WHERE file_id = ?`,
			`DELETE FROM purged_texts WHERE file_id = ?`,
			`DELETE FROM purged_files WHERE id = ?`} {
			if _, err := q.ExecContext(ctx, statement, id); err != nil {
				return 0, err
			}
		}
		if err := noteChange(ctx, q, id); err != nil {
			return 0, err
		}
		restored = append(restored, id)
	}
	return len(restored), putBackRows(ctx, q, restored)
}

// columnsOf is a table's columns in their order.
func columnsOf(ctx context.Context, q querier, table string) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT name FROM pragma_table_info(?) ORDER BY cid`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var columns []string
	for rows.Next() {
		var column string
		if err := rows.Scan(&column); err != nil {
			return nil, err
		}
		columns = append(columns, column)
	}
	return columns, rows.Err()
}
