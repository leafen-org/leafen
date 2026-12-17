package v3

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
)

// What an import's list comes to: the plan its person sees, the files whose
// bytes it needs, and, at its end, what never came.

// recount writes on the import what its lists come to so far.
func (run *importRun) recount(ctx context.Context) error {
	return run.commit(ctx, func(q querier, _ *importTally) error {
		_, err := q.ExecContext(ctx, `UPDATE imports SET (files, bytes, files_done, bytes_done, unchanged) = (SELECT
				COUNT(*), COALESCE(SUM(MAX(size, 0)), 0), COALESCE(SUM(state <> 'needed'), 0), COALESCE(SUM(CASE WHEN state <> 'needed' THEN MAX(size, 0) ELSE 0 END), 0),
				MAX(0, COALESCE(SUM(state = 'in'), 0) - imports.imported - imports.updated)
			FROM import_listed l WHERE l.place = imports.folder_id AND l.import_id = imports.id AND l.folder = 0) WHERE id = ?`, run.id)
		return err
	})
}

// plan is what the import's lists say, for its person to see before
// anything comes and while it does.
func (api *API) plan(ctx context.Context, one *importRow) (map[string]any, error) {
	var folders, files, fresh, changed, here, deleted, kept, moved, freshBytes, settings int64
	err := api.store.DB().QueryRowContext(ctx, `SELECT COALESCE(SUM(folder), 0), COALESCE(SUM(folder = 0), 0),
		COALESCE(SUM(folder = 0 AND state = 'needed' AND NOT known), 0), COALESCE(SUM(folder = 0 AND state = 'needed' AND known), 0),
		COALESCE(SUM(folder = 0 AND state = 'in'), 0), COALESCE(SUM(folder = 0 AND state = 'deletedHere'), 0), COALESCE(SUM(state = 'changedHere'), 0),
		COALESCE(SUM(moved), 0), COALESCE(SUM(CASE WHEN folder = 0 AND state = 'needed' THEN MAX(size, 0) ELSE 0 END), 0),
		COALESCE(SUM(folder = 0 AND state = 'notWanted'), 0)
		FROM (SELECT l.folder, l.state, l.size, l.moved, EXISTS (SELECT 1 FROM import_items i WHERE i.place = l.place AND i.origin = l.target) AS known
			FROM import_listed l WHERE l.place = ? AND l.import_id = ?)`, one.folderID, one.id).
		Scan(&folders, &files, &fresh, &changed, &here, &deleted, &kept, &moved, &freshBytes, &settings)
	if err != nil {
		return nil, err
	}
	// What earlier imports brought and this list has no more: it stays here.
	var gone int64
	if files > 0 {
		if err := api.store.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM import_items i WHERE i.place = ? AND i.revision_id <> ''
			AND i.origin NOT LIKE '//version/%' AND NOT EXISTS (SELECT 1 FROM import_listed l INDEXED BY import_listed_target
				WHERE l.place = i.place AND l.target = i.origin
				AND l.import_id = ?)`, one.folderID, one.id).Scan(&gone); err != nil {
			return nil, err
		}
	}
	plan := map[string]any{"folders": folders, "files": files, "toBring": fresh, "toUpdate": changed, "alreadyHere": here,
		"deletedHere": deleted, "changedHere": kept, "movedAtSource": moved, "goneAtSource": gone, "bytesToBring": freshBytes, "leftBySettings": settings}
	return plan, nil
}

// listNeeded answers the paths of the files whose bytes have to come, one a
// line, as rclone's --files-from-raw takes them; as=json gives one JSON
// object a line, with each one's ID at the source, its size and the earlier
// versions it has none of yet.
func (api *API) listNeeded(response http.ResponseWriter, request *http.Request, run *importRun, one *importRow) {
	ctx := request.Context()
	asJSON := request.URL.Query().Get("as") == "json"
	response.Header().Set("Content-Type", "text/plain; charset=utf-8")
	condition := `l.state = 'needed'`
	if asJSON {
		response.Header().Set("Content-Type", "application/x-ndjson; charset=utf-8")
		condition = `(l.state = 'needed' OR l.versions NOT IN ('', 'null', '[]'))`
	}
	encoder := json.NewEncoder(response)
	// A list cut short would read as nothing more to send: an error before
	// its first line is answered as one, and a later one breaks it off.
	broken := func(first bool) {
		if first {
			writeBackendError(response)
			return
		}
		panic(http.ErrAbortHandler)
	}
	for after, first := "", true; ; first = false {
		page, last, err := run.neededAfter(ctx, one.id, condition, after)
		if err != nil {
			broken(first)
			return
		}
		for _, each := range page {
			if !asJSON {
				// rclone parts the names by line.
				if !strings.ContainsAny(each.Path, "\r\n") {
					_, _ = io.WriteString(response, each.Path+"\n")
				}
				continue
			}
			if len(each.Versions) > 0 {
				held, err := run.versionsHeld(ctx, each.Path)
				if err != nil {
					panic(http.ErrAbortHandler)
				}
				each.Versions = slices.DeleteFunc(each.Versions, func(version listedVersion) bool { return held[version.ID] })
			}
			if each.Content || len(each.Versions) > 0 {
				_ = encoder.Encode(each)
			}
		}
		if len(page) < neededPage {
			return
		}
		after = last
	}
}

// neededPage is how many of the files an import needs one read takes.
const neededPage = 1000

// neededFile is a file an import needs: its current content, or the earlier
// versions its list names.
type neededFile struct {
	Path     string          `json:"path"`
	ID       string          `json:"id,omitempty"`
	Size     int64           `json:"size"`
	Content  bool            `json:"content"`
	Versions []listedVersion `json:"versions,omitempty"`
}

// neededAfter reads the next of them, and the name of the last to go on from.
func (run *importRun) neededAfter(ctx context.Context, id, condition, after string) ([]neededFile, string, error) {
	rows, err := run.api.store.DB().QueryContext(ctx, `SELECT l.named, l.target, l.source_id, l.size, l.state, l.versions FROM import_listed l
		WHERE l.place = ? AND l.import_id = ? AND l.folder = 0 AND `+condition+` AND l.named > ? ORDER BY l.named LIMIT ?`, run.place, id, after, neededPage)
	if err != nil {
		return nil, after, err
	}
	defer rows.Close()
	var page []neededFile
	for rows.Next() {
		var each neededFile
		var state, versions string
		if err := rows.Scan(&after, &each.Path, &each.ID, &each.Size, &state, &versions); err != nil {
			return nil, after, err
		}
		each.Content = state == "needed"
		_ = json.Unmarshal([]byte(versions), &each.Versions)
		page = append(page, each)
	}
	return page, after, rows.Err()
}

// closeDoor ends what was sent by a list: the folders with nothing in them
// are made, and what was said to be there and never came is told.
func (run *importRun) closeDoor(ctx context.Context) error {
	if err := run.makePlace(ctx); err != nil {
		return err
	}
	for after := ""; ; {
		var last string
		count := 0
		err := run.commit(ctx, func(q querier, tally *importTally) error {
			if err := run.open(ctx, q); err != nil {
				return err
			}
			rows, err := q.QueryContext(ctx, `SELECT named, target, folder, state, modified FROM import_listed
				WHERE place = ? AND import_id = ? AND state NOT IN ('in', 'told') AND named > ? ORDER BY named LIMIT 100`, run.place, run.id, after)
			if err != nil {
				return err
			}
			type left struct {
				named, target, state, modified string
				folder                         bool
			}
			var all []left
			for rows.Next() {
				var one left
				if err := rows.Scan(&one.named, &one.target, &one.folder, &one.state, &one.modified); err != nil {
					rows.Close()
					return err
				}
				all = append(all, one)
			}
			rows.Close()
			for _, each := range all {
				at := strings.TrimSuffix(each.target, "/")
				switch {
				case each.state == "deletedHere":
					err := run.deleted(ctx, q, each.target)
					var gone importDeleted
					if errors.As(err, &gone) {
						at = strings.TrimSuffix(string(gone), "/")
					} else if err != nil {
						return err
					}
					if !each.folder {
						tally.left(at, "deletedHere", "", 1)
					}
				case each.state == "changedHere", each.state == "notWanted":
					tally.left(at, each.state, "", 1)
				case each.folder:
					if err := run.take(ctx, q, &incoming{path: at, folder: true, modified: each.modified}, tally); err != nil {
						return err
					}
				default:
					tally.left(at, "notSent", "", 1)
				}
				if _, err := q.ExecContext(ctx, `UPDATE import_listed SET state = 'told' WHERE place = ? AND named = ?`, run.place, each.named); err != nil {
					return err
				}
				last = each.named
			}
			count = len(all)
			return nil
		})
		if err != nil || count == 0 {
			return err
		}
		after = last
		if err := run.turns.next(ctx); err != nil {
			return err
		}
	}
}
