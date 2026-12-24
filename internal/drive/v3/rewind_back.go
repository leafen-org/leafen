package v3

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"sync"
	"time"
)

// Going back to a time across the drive (rewind.go): which files go, how many
// before it is asked for, and taking each back in turns that stand aside for
// others.

// changedSince are the files changed since a time (changesTaken) that have
// something of then to go back to — another content or another name than they
// have now, and a version from before the time —, each with its locks.
const changedSince = `SELECT f.id, COALESCE(f.content_restrictions, '') FROM (SELECT DISTINCT file_id FROM ` + changesTaken + `) changed CROSS JOIN files f ON f.id = changed.file_id
	CROSS JOIN revisions v ON v.rowid = (SELECT o.rowid FROM revisions o WHERE o.file_id = f.id AND o.received_time < ?2 ORDER BY o.received_time DESC, o.rowid DESC LIMIT 1)
	WHERE v.id IS NOT f.head_revision_id AND NOT (v.sha256_checksum IS NOT NULL AND v.sha256_checksum IS f.sha256_checksum AND v.size IS f.size)
		OR COALESCE((SELECT json_extract(n.detail, '$.oldTitle') FROM activities n INDEXED BY activities_file
			WHERE n.file_id = f.id AND n.action = 'rename' AND n.time >= ?2 ORDER BY n.time, n.id LIMIT 1), '') NOT IN ('', f.name)
	ORDER BY f.id`

// goingBack are the files that going back to a time takes back, and how many
// locked ones it leaves as they are.
func (api *API) goingBack(ctx context.Context, q querier, person member, at string) (ids []string, locked int, err error) {
	until := Now() + "~"
	shut, err := api.notMine(ctx, q, person, at, until)
	if err != nil {
		return nil, 0, err
	}
	rows, err := q.QueryContext(ctx, changedSince, person.UserID, at, until, shut)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		var item file
		if err := rows.Scan(&item.ID, &item.Restrictions); err != nil {
			return nil, 0, err
		}
		if held, _ := item.locked(); held {
			locked++
			continue
		}
		ids = append(ids, item.ID)
	}
	return ids, locked, rows.Err()
}

// mayRewind refuses a person the organization keeps from restoring file versions.
func (api *API) mayRewind(ctx context.Context, person member) error {
	values, err := api.directory.SettingFor(ctx, person.UserID, fileRestoration)
	if err != nil {
		return err
	}
	if !values.Flag("allowVersionRestore") {
		return forbidden("domainPolicy", "The organization's administrator has turned off restoring file versions for this user.")
	}
	return nil
}

// reachOfRestore says how many files going back to a time (time) would take
// back, for the person to be asked with it.
func (api *API) reachOfRestore(response http.ResponseWriter, request *http.Request, person member) {
	ctx, given := request.Context(), request.URL.Query().Get("time")
	if given == "" {
		writeInvalid(response, "Give time, an RFC 3339 time within the last 25 days.")
		return
	}
	at, err := rewindTime(given, time.Time{})
	if err == nil {
		err = api.mayRewind(ctx, person)
	}
	if err != nil {
		writeFailure(response, err)
		return
	}
	ids, locked, err := api.goingBack(ctx, api.store.DB(), person, at)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	writeJSON(response, http.StatusOK, written(versionReachWire{Files: len(ids), Locked: locked}))
}

// rewinding is whose files are being taken back to a time, and since when: a
// person has one such restore at a time, which every screen of theirs shows
// until it ends.
type rewinding struct {
	mutex sync.Mutex
	began map[string]string
}

// begin takes the person's turn, false while an earlier restore of theirs is
// under way.
func (r *rewinding) begin(userID string) bool {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if r.began == nil {
		r.began = map[string]string{}
	}
	if _, under := r.began[userID]; under {
		return false
	}
	r.began[userID] = Now()
	return true
}

func (r *rewinding) end(userID string) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	delete(r.began, userID)
}

// since is when the person's restore under way began, "" for none.
func (r *rewinding) since(userID string) string {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	return r.began[userID]
}

// rewindTurn and rewindMost are how many files one write of a restore takes
// back: the fewest while others wait for the drive, and the most alone.
const (
	rewindTurn = 20
	rewindMost = 400
)

// restoreTo takes files back to a time: every one with a change since that the
// person may take back (changesTaken) and that had a version then. One locked stays as it is and is
// counted apart, as is one the drive refuses to change; one made after the
// time stays too. It goes on to its end though whoever asked has left, so no
// part of the files is left behind the rest, and its end is told them
// (rewind_notice.go). The answer's undoTime, gone back
// to in turn, puts back what each held and was called.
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
	if err == nil {
		err = api.mayRewind(request.Context(), person)
	}
	if err != nil {
		writeFailure(response, err)
		return
	}
	if !api.rewinds.begin(person.UserID) {
		writeError(response, http.StatusConflict, "restoreUnderWay", "An earlier restore of the user's file versions is still under way; wait for it to end.")
		return
	}
	defer api.rewinds.end(person.UserID)
	ctx, db := context.WithoutCancel(request.Context()), api.store.DB()
	undo := Now()
	ids, locked, err := api.goingBack(ctx, db, person, at)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	answer := versionRestoredWire{Locked: locked, UndoTime: undo}
	stopped := true
	defer func() {
		if err := api.tellRestored(ctx, person, at, answer, stopped); err != nil {
			log.Printf("drive: a restore of file versions ended without its notice: %v", err)
		}
	}()
	turns := newPace(ctx, db, &api.requests, rewindTurn, rewindMost)
	for start := 0; start < len(ids); {
		if start > 0 {
			if err := turns.next(ctx); err != nil {
				return
			}
		}
		end := min(start+turns.size(), len(ids))
		if err := api.rewind(ctx, person, ids[start:end], at, &answer); err != nil {
			writeFailure(response, err)
			return
		}
		start = end
	}
	stopped = false
	writeJSON(response, http.StatusOK, written(answer))
}

// rewind gives files the version each had at a time as their newest and the
// name it had then, in one write, and adds to answer how many it did, how many
// are locked and how many the drive refused.
func (api *API) rewind(ctx context.Context, person member, ids []string, at string, answer *versionRestoredWire) error {
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var done versionRestoredWire
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, `SAVEPOINT rewound`); err != nil {
			return err
		}
		back, held, err := api.rewindOne(ctx, tx, person, id, at)
		// One the drive refuses, as another's whose storage is full, stays whole as it was, and the rest go on.
		var refusal *apiError
		if errors.As(err, &refusal) {
			if _, err := tx.ExecContext(ctx, `ROLLBACK TO rewound`); err != nil {
				return err
			}
			done.Refused++
			if refusal.reason == "storageQuotaExceeded" {
				done.Full++
			}
		} else if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `RELEASE rewound`); err != nil {
			return err
		}
		if err == nil && held {
			done.Locked++
		} else if err == nil && back {
			done.Restored++
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	answer.Restored, answer.Locked = answer.Restored+done.Restored, answer.Locked+done.Locked
	answer.Refused, answer.Full = answer.Refused+done.Refused, answer.Full+done.Full
	return nil
}

// rewindOne does it to one file: whether it changed, or is locked.
func (api *API) rewindOne(ctx context.Context, tx *sql.Tx, person member, id, at string) (back, held bool, err error) {
	item, role, err := api.find(ctx, tx, person, id, "writer")
	if errors.Is(err, errNotFound) || errors.Is(err, errInsufficient) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	if held, _ := item.locked(); held {
		return false, true, nil
	}
	then, err := idsOf(ctx, tx, `SELECT id FROM revisions WHERE file_id = ? AND received_time < ? ORDER BY received_time DESC, rowid DESC LIMIT 1`, id, at)
	if err != nil || len(then) == 0 {
		return false, false, err
	}
	if then[0] != item.HeadRevision.String {
		r, err := scanRevision(tx.QueryRowContext(ctx, revisionSelect+` WHERE r.id = ?`, then[0]))
		if err != nil {
			return false, false, err
		}
		_, same, err := api.saveFromEditor(ctx, tx, person, item, role, r.content(r.mimeType), r.mimeType, restoredKind)
		if err != nil {
			return false, false, err
		}
		if back = !same; back {
			// Its name as the new version left it, which may have taken the version's ending.
			if item, role, err = api.find(ctx, tx, person, id, "writer"); err != nil {
				return false, false, err
			}
		}
	}
	// Its name then: the one the first rename since took away, written as a rename is, so going back again puts this one back.
	named, err := idsOf(ctx, tx, `SELECT COALESCE(json_extract(detail, '$.oldTitle'), '') FROM activities INDEXED BY activities_file
		WHERE file_id = ? AND action = 'rename' AND time >= ? ORDER BY time, id LIMIT 1`, id, at)
	if err != nil {
		return false, false, err
	}
	if len(named) == 1 && named[0] != "" && named[0] != item.Name {
		if err := api.applyUpdate(ctx, tx, person, item, role, metadata{Name: &named[0]}, "", "", nil); err != nil {
			return false, false, err
		}
		back = true
	}
	return back, false, nil
}
