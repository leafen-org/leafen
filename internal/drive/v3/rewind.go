package v3

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Restoring file versions across the drive: every change of the last 25 days
// that a person may take back, to a file's content or its name — their own to
// any file they may edit, theirs, another's or a shared drive's, and others'
// to the files of their My Drive —, newest first and counted by the day, and a
// time picked in them to go back to: each file changed so since gets the
// version it had then as its newest, and the name it had then, whoever else
// changed it since. What only others changed in another's file or a shared
// drive's isn't theirs to take back. Nothing is lost by it: what the files were
// just before stays among their versions and in their history, and going back
// again is the same press. These are Leafen's own addresses; the Drive API has
// none for it.

// rewindRoutes are the page's.
func (api *API) rewindRoutes(handle func(string, func(http.ResponseWriter, *http.Request, member))) {
	handle(versionsListHTTPMethod+" "+versionsListPath, api.listChanged)
	handle(versionsDaysHTTPMethod+" "+versionsDaysPath, api.countChanged)
	handle(versionsReachHTTPMethod+" "+versionsReachPath, api.reachOfRestore)
	handle(versionsRestoreHTTPMethod+" "+versionsRestorePath, api.restoreTo)
}

// rewindKept is how far back a person may go.
const rewindKept = 25 * 24 * time.Hour

// changesTaken are the changes a person (?1) may take back, from a time (?2)
// until another (?3) — the one place that says which: the page lists and
// counts them, and going back takes back the files they are to. Each is a
// version that took another's place or a rename: its place among those of one
// moment (n), the version, when, how it was made, the file with whose it is,
// the name it had, or was given, by whom, and the name before a rename. First
// theirs, found by who made them, but for files they may not edit now (?4,
// notMine); then others' to the files of their My Drive, found from their
// files changed lately.
const changesTaken = `(SELECT ` + versionTaken + ` FROM revisions r INDEXED BY revisions_replacing_by CROSS JOIN files f ON f.id = r.file_id
		WHERE r.last_modifying_user_id = ?1 AND r.replaces = 1 AND r.received_time >= ?2 AND r.received_time < ?3
		AND f.trashed = 0 AND f.id NOT IN (SELECT value FROM json_each(?4))
	UNION ALL SELECT ` + renameTaken + ` FROM activities a INDEXED BY activities_renames_by CROSS JOIN files f ON f.id = a.file_id
		WHERE a.actor_id = ?1 AND a.action = 'rename' AND a.time >= ?2 AND a.time < ?3
		AND f.trashed = 0 AND f.id NOT IN (SELECT value FROM json_each(?4))
	UNION ALL SELECT ` + versionTaken + ` FROM files f INDEXED BY files_owner_replaced CROSS JOIN revisions r INDEXED BY revisions_replacing ON r.file_id = f.id
		WHERE f.owner_id = ?1 AND f.replaced_time >= ?2 AND f.drive_id IS NULL AND f.trashed = 0
		AND r.replaces = 1 AND r.received_time >= ?2 AND r.received_time < ?3 AND r.last_modifying_user_id IS NOT ?1
	UNION ALL SELECT ` + renameTaken + ` FROM files f INDEXED BY files_owner_renamed CROSS JOIN activities a INDEXED BY activities_file ON a.file_id = f.id
		WHERE f.owner_id = ?1 AND f.renamed_time >= ?2 AND f.drive_id IS NULL AND f.trashed = 0
		AND a.action = 'rename' AND a.time >= ?2 AND a.time < ?3 AND a.actor_id IS NOT ?1)`

const (
	versionTaken = `r.rowid * 2 AS n, r.id AS version, r.received_time AS at, r.save_kind AS kind, f.id AS file_id, f.owner_id AS owner,
		f.name AS name, f.mime_type AS mime_type, COALESCE(r.last_modifying_user_id, '') AS who, NULL AS was`
	renameTaken = `a.id * 2 + 1 AS n, '' AS version, a.time AS at, '' AS kind, f.id AS file_id, f.owner_id AS owner,
		COALESCE(json_extract(a.detail, '$.newTitle'), f.name) AS name, f.mime_type AS mime_type, COALESCE(a.actor_id, '') AS who,
		COALESCE(json_extract(a.detail, '$.oldTitle'), '') AS was`
)

// notMine are the files the person changed from a time until another that
// aren't theirs and that they may not edit now, as a list for changesTaken:
// such a file is neither listed — its name may have changed since they could
// see it — nor taken back.
func (api *API) notMine(ctx context.Context, q querier, person member, from, until string) (string, error) {
	others, err := idsOf(ctx, q, `SELECT DISTINCT file_id FROM `+changesTaken+` WHERE owner IS NOT ?1`, person.UserID, from, until, "[]")
	if err != nil {
		return "", err
	}
	shut, err := api.rolesOf(q, person).less(ctx, others, "writer")
	return listed(shut), err
}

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
	cuts := make([]string, len(times))
	for at, given := range times {
		cut, err := rewindTime(given, time.Now())
		if err != nil {
			writeFailure(response, err)
			return
		}
		cuts[at] = cut
	}
	ctx, db := request.Context(), api.store.DB()
	shut, err := api.notMine(ctx, db, person, slices.Min(cuts), slices.Max(cuts))
	if err != nil {
		writeBackendError(response, err)
		return
	}
	counts := make([]int, len(cuts)-1)
	for at := range counts {
		if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+changesTaken,
			person.UserID, cuts[at+1], cuts[at], shut).Scan(&counts[at]); err != nil {
			writeBackendError(response, err)
			return
		}
	}
	writeJSON(response, http.StatusOK, written(versionCountsWire{Counts: counts, Restoring: api.rewinds.since(person.UserID)}))
}

// changesBetween are the changes a person may take back between two times,
// newest first from a page's start (?5, ?6) on and as many as asked (?7), each
// with the file's name just after it and who made it. The name a version came
// under is the one the first rename after it took away.
const changesBetween = `SELECT c.n, c.version, c.at, c.kind, c.file_id,
	CASE WHEN c.was IS NULL THEN COALESCE((SELECT json_extract(b.detail, '$.oldTitle') FROM activities b INDEXED BY activities_file
		WHERE b.file_id = c.file_id AND b.action = 'rename' AND b.time > c.at ORDER BY b.time, b.id LIMIT 1), c.name) ELSE c.name END,
	c.mime_type, c.who, COALESCE(m.display_name, ''), COALESCE(m.email_address, ''), COALESCE(c.was, '')
	FROM (SELECT * FROM ` + changesTaken + ` WHERE ?5 = '' OR at < ?5 OR at = ?5 AND n < ?6 ORDER BY at DESC, n DESC LIMIT ?7) c
	LEFT JOIN members m ON m.user_id = c.who ORDER BY c.at DESC, c.n DESC`

// listChanged lists the changes between two times (from, until), newest
// first: when, to which file and by whom, and a rename's name before.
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
	shut, err := api.notMine(ctx, api.store.DB(), person, from, until)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	rows, err := api.store.DB().QueryContext(ctx, changesBetween, person.UserID, from, until, shut, token, row, size+1)
	if err != nil {
		writeBackendError(response, err)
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
		var id, when, kind, fileID, name, mimeType, who, display, email, was string
		if err := rows.Scan(&number, &id, &when, &kind, &fileID, &name, &mimeType, &who, &display, &email, &was); err != nil {
			writeBackendError(response, err)
			return
		}
		last = when + "|" + strconv.FormatInt(number, 10)
		answer.Changes = append(answer.Changes, versionChangeWire{Time: when, RevisionID: id, SaveKind: kind, RenamedFrom: was,
			File: versionChangeFileWire{ID: fileID, Name: name, MimeType: mimeType}, User: user(who, display, email, person)})
	}
	if err := rows.Err(); err != nil {
		writeBackendError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, written(answer))
}
