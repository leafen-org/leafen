package v3

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Restoring file versions across My Drive, as the original's page of that
// name: every change to the content of the person's files in the last 25
// days, newest first and counted by the day, and a time picked in them to go
// back to — each file that changed after it gets the version it had then as
// its newest. Nothing is lost by it: what the files were just before stays
// among their versions, and going back again is the same press. These are
// Leafen's own addresses; Google's API has none for it.

// rewindRoutes are the page's.
func (api *API) rewindRoutes(handle func(string, func(http.ResponseWriter, *http.Request, member))) {
	handle(versionsListHTTPMethod+" "+versionsListPath, api.listChanged)
	handle(versionsDaysHTTPMethod+" "+versionsDaysPath, api.countChanged)
	handle(versionsRestoreHTTPMethod+" "+versionsRestorePath, api.restoreTo)
}

// rewindKept is how far back a person may go.
const rewindKept = 25 * 24 * time.Hour

// changedOfMine are the versions r that took another's place in the person's
// (?1) files f of My Drive, from a time (?2) until another (?3): from their
// files one did after the first, and each one's own versions between.
const changedOfMine = ` FROM files f INDEXED BY files_owner_replaced CROSS JOIN revisions r INDEXED BY revisions_replacing ON r.file_id = f.id
	WHERE f.owner_id = ?1 AND f.replaced_time >= ?2 AND f.drive_id IS NULL AND f.trashed = 0 AND r.replaces = 1 AND r.received_time >= ?2 AND r.received_time < ?3`

// rewindTime reads a time a request names, within the days kept.
func rewindTime(text string, missing time.Time) (string, error) {
	at := missing
	if text != "" {
		parsed, err := time.Parse(time.RFC3339, text)
		if err != nil {
			return "", invalid("A time is an RFC 3339 time.")
		}
		at = parsed
	}
	if earliest := time.Now().Add(-rewindKept); at.Before(earliest) {
		at = earliest
	}
	return at.UTC().Format(timeLayout), nil
}

// countChanged answers how many changes there were in each span between the
// times named (times=…,…), newest first as given: the days of the page, as
// the person's own calendar cuts them.
func (api *API) countChanged(response http.ResponseWriter, request *http.Request, person member) {
	times := strings.Split(request.URL.Query().Get("times"), ",")
	if len(times) < 2 || len(times) > 40 {
		writeInvalid(response, "Give 2 to 40 times, one after another from the newest.")
		return
	}
	counts := []int{}
	for at := 1; at < len(times); at++ {
		until, err := rewindTime(times[at-1], time.Now())
		from, failed := rewindTime(times[at], time.Now())
		if err = errors.Join(err, failed); err != nil {
			writeFailure(response, err)
			return
		}
		var count int
		if err := api.store.DB().QueryRowContext(request.Context(), `SELECT COUNT(*)`+changedOfMine, person.UserID, from, until).Scan(&count); err != nil {
			writeBackendError(response)
			return
		}
		counts = append(counts, count)
	}
	writeJSON(response, http.StatusOK, written(versionCountsWire{Counts: counts}))
}

// listChanged lists the changes between two times (from, until), newest
// first: when, to which file and by whom.
func (api *API) listChanged(response http.ResponseWriter, request *http.Request, person member) {
	size, ok := pageSizeOf(response, request, 100)
	if !ok {
		return
	}
	values := request.URL.Query()
	from, err := rewindTime(values.Get("from"), time.Time{})
	until, failed := rewindTime(values.Get("until"), time.Now())
	if err = errors.Join(err, failed); err != nil {
		writeFailure(response, err)
		return
	}
	// A page goes on before the last change given: its time and its row.
	token, row := "", int64(0)
	if given := values.Get("pageToken"); given != "" {
		at, number, found := strings.Cut(given, "|")
		if row, err = strconv.ParseInt(number, 10, 64); !found || err != nil {
			writeInvalid(response, "Invalid Value")
			return
		}
		token = at
	}
	ctx := request.Context()
	rows, err := api.store.DB().QueryContext(ctx, `SELECT r.rowid, r.id, r.received_time, r.save_kind, f.id, f.name, f.mime_type,
		COALESCE(r.last_modifying_user_id, ''), COALESCE(m.display_name, ''), COALESCE(m.email_address, '')`+
		strings.Replace(changedOfMine, "WHERE", "LEFT JOIN members m ON m.user_id = r.last_modifying_user_id WHERE", 1)+`
		AND (?4 = '' OR r.received_time < ?4 OR r.received_time = ?4 AND r.rowid < ?5) ORDER BY r.received_time DESC, r.rowid DESC LIMIT ?6`,
		person.UserID, from, until, token, row, size+1)
	if err != nil {
		writeBackendError(response)
		return
	}
	defer rows.Close()
	answer, last := versionChangeListWire{Changes: []versionChangeWire{}}, ""
	for rows.Next() {
		if len(answer.Changes) == size {
			answer.NextPageToken = last
			break
		}
		var number int64
		var id, when, kind, fileID, name, mimeType, who, display, email string
		if err := rows.Scan(&number, &id, &when, &kind, &fileID, &name, &mimeType, &who, &display, &email); err != nil {
			writeBackendError(response)
			return
		}
		last = when + "|" + strconv.FormatInt(number, 10)
		answer.Changes = append(answer.Changes, versionChangeWire{Time: when, RevisionID: id, SaveKind: kind,
			File: versionChangeFileWire{ID: fileID, Name: name, MimeType: mimeType}, User: user(who, display, email, person)})
	}
	if rows.Err() != nil {
		writeBackendError(response)
		return
	}
	writeJSON(response, http.StatusOK, written(answer))
}

// rewindTurn and rewindMost are how many files one write of a restore takes
// back: the fewest while others wait for the drive, and the most alone.
const (
	rewindTurn = 20
	rewindMost = 400
)

// restoreTo takes the person's files of My Drive back to a time: every one
// whose content changed after it and that had a version then. One locked
// stays as it is and is counted apart, as does one made after the time. The
// answer's undoTime, gone back to in turn, puts back what each held.
func (api *API) restoreTo(response http.ResponseWriter, request *http.Request, person member) {
	var wanted versionRestoreWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	if wanted.Time == "" {
		writeInvalid(response, "Give time, an RFC 3339 time within the last 25 days.")
		return
	}
	at, err := rewindTime(wanted.Time, time.Time{})
	if err != nil {
		writeFailure(response, err)
		return
	}
	ctx := request.Context()
	if values, err := api.directory.SettingFor(ctx, person.UserID, fileRestoration); err != nil {
		writeBackendError(response)
		return
	} else if !values.Flag("allowVersionRestore") {
		writeForbidden(response, "domainPolicy", "The organization's administrator has turned off restoring file versions for this user.")
		return
	}
	db := api.store.DB()
	undo := Now()
	ids, err := idsOf(ctx, db, `SELECT DISTINCT r.file_id`+changedOfMine+` ORDER BY r.file_id`, person.UserID, at, Now()+"~")
	if err != nil {
		writeBackendError(response)
		return
	}
	restored, locked := 0, 0
	turns := newPace(ctx, db, &api.requests, rewindTurn, rewindMost)
	for start := 0; start < len(ids); {
		if start > 0 {
			if err := turns.next(ctx); err != nil {
				return
			}
		}
		end := min(start+turns.size(), len(ids))
		back, kept, err := api.rewind(ctx, person, ids[start:end], at)
		if err != nil {
			writeFailure(response, err)
			return
		}
		restored, locked, start = restored+back, locked+kept, end
	}
	writeJSON(response, http.StatusOK, written(versionRestoredWire{Restored: restored, Locked: locked, UndoTime: undo}))
}

// rewind gives files the version each had at a time as their newest, in one
// write, and says how many it did and how many are locked.
func (api *API) rewind(ctx context.Context, person member, ids []string, at string) (restored, locked int, err error) {
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, err
	}
	defer tx.Rollback()
	for _, id := range ids {
		item, role, err := api.find(ctx, tx, person, id, "writer")
		if errors.Is(err, errNotFound) || errors.Is(err, errInsufficient) {
			continue
		}
		if err != nil {
			return 0, 0, err
		}
		if held, _ := item.locked(); held {
			locked++
			continue
		}
		then, err := idsOf(ctx, tx, `SELECT id FROM revisions WHERE file_id = ? AND received_time < ? ORDER BY received_time DESC, rowid DESC LIMIT 1`, id, at)
		if err != nil {
			return 0, 0, err
		}
		if len(then) == 0 || then[0] == item.HeadRevision.String {
			continue
		}
		r, err := scanRevision(tx.QueryRowContext(ctx, revisionSelect+` WHERE r.id = ?`, then[0]))
		if err != nil {
			return 0, 0, err
		}
		_, same, err := api.saveFromEditor(ctx, tx, person, item, role, r.content(r.mimeType), r.mimeType, restoredKind)
		if err != nil {
			return 0, 0, err
		}
		if !same {
			restored++
		}
	}
	return restored, locked, tx.Commit()
}
