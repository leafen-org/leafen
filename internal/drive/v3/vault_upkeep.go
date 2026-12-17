package v3

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"sync"
	"time"
)

// askedAgain is how long what is kept isn't asked of again, unless a hold or
// a rule changes first (vaultChanged): who is in a unit, a group or a shared
// drive changes with no one telling the drive.
const askedAgain = 24 * time.Hour

// notKept leaves out of a query what is known to be kept at the time ?,
// vault_kept's id being what it says.
func notKept(id string) string {
	return `NOT EXISTS (SELECT 1 FROM vault_kept k WHERE k.id = ` + id + ` AND k.again > ?)`
}

// keepFor notes that something is kept, for askedAgain or until its end.
func keepFor(ctx context.Context, q querier, id string, until, now time.Time) error {
	if again := now.Add(askedAgain); again.Before(until) {
		until = again
	}
	_, err := q.ExecContext(ctx, `INSERT INTO vault_kept (id, again) VALUES (?, ?) ON CONFLICT (id) DO UPDATE SET again = excluded.again`,
		id, until.UTC().Format(timeLayout))
	return err
}

// goingOf are those of some files deleted for good that nothing keeps any
// more; the others are noted as kept.
func (api *API) goingOf(ctx context.Context, tx *sql.Tx, ids []string, now time.Time) ([]string, error) {
	deciding, err := api.keeper(ctx, tx)
	if err != nil || deciding == nil {
		return ids, err
	}
	going := []string{}
	for _, id := range ids {
		item, there, err := keptFileOf(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		until := time.Time{}
		if there {
			if until, _, err = deciding.until(ctx, item); err != nil {
				return nil, err
			}
		}
		if !until.After(now) {
			going = append(going, id)
		} else if err := keepFor(ctx, tx, id, until, now); err != nil {
			return nil, err
		}
	}
	return going, nil
}

// errKeptNow is a shared drive that is kept since it began to go.
var errKeptNow = errors.New("drive: something of the shared drive is kept now")

// stillGoes refuses to let files of a shared drive that is going go once one
// of them is kept, asked in the write that deletes them. A folder is kept by
// what is in it.
func (api *API) stillGoes(ctx context.Context, tx *sql.Tx, ids string, now time.Time) error {
	files, err := idsOf(ctx, tx, `SELECT id FROM files WHERE id IN (SELECT value FROM json_each(?)) AND mime_type NOT IN ('`+FolderType+`', '`+ShortcutType+`')`, ids)
	if err != nil {
		return err
	}
	going, err := api.goingOf(ctx, tx, files, now)
	if err == nil && len(going) < len(files) {
		err = errKeptNow
	}
	return err
}

// keptInDrive says whether something of a shared drive deleted is kept yet:
// the drive then stays as it is, with who its members are, until nothing is.
func (api *API) keptInDrive(ctx context.Context, drive string, now time.Time) (bool, error) {
	db := api.store.DB()
	deciding, err := api.keeper(ctx, db)
	if err != nil || deciding == nil {
		return false, err
	}
	turns := newPace(ctx, db, &api.requests, upkeepTurn, upkeepMost)
	for after := ""; ; {
		ids, err := idsOf(ctx, db, `SELECT id FROM (SELECT id FROM files WHERE drive_id = ?1 AND mime_type NOT IN ('`+FolderType+`', '`+ShortcutType+`')
			UNION SELECT id FROM purged_files WHERE drive_id = ?1) WHERE id > ?2 ORDER BY id LIMIT ?3`, drive, after, turns.size())
		if err != nil || len(ids) == 0 {
			return false, err
		}
		after = ids[len(ids)-1]
		for _, id := range ids {
			item, there, err := keptFileOf(ctx, db, id)
			if err != nil {
				return false, err
			}
			if !there {
				continue
			}
			until, _, err := deciding.until(ctx, item)
			if err != nil {
				return false, err
			}
			if until.After(now) {
				return true, keepFor(ctx, db, drive, until, now)
			}
		}
		if err := turns.next(ctx); err != nil {
			return false, err
		}
	}
}

// dropRevisions deletes versions of files, the one way they go: through
// keepVersions first, so that what a legal hold or a retention rule keeps is
// copied to the vault before it goes, whichever way a version is dropped —
// deleted by a person, pruned by the drive, or merged into the next by an
// editor's automatic saves.
func (api *API) dropRevisions(ctx context.Context, tx *sql.Tx, ids []string, now time.Time) error {
	if len(ids) == 0 {
		return nil
	}
	if err := api.keepVersions(ctx, tx, ids, now); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM revisions WHERE id IN (SELECT value FROM json_each(?))`, listed(ids))
	return err
}

// keepVersions puts aside versions that are about to go of the files that
// are kept (vault_revisions): they leave the file's history, and stay where
// the administrators' matters find them.
func (api *API) keepVersions(ctx context.Context, tx *sql.Tx, ids []string, now time.Time) error {
	if len(ids) == 0 {
		return nil
	}
	deciding, err := api.keeper(ctx, tx)
	if err != nil || deciding == nil {
		return err
	}
	files, err := idsOf(ctx, tx, `SELECT DISTINCT file_id FROM revisions WHERE id IN (SELECT value FROM json_each(?))`, listed(ids))
	if err != nil {
		return err
	}
	for _, id := range files {
		item, there, err := keptFileOf(ctx, tx, id)
		if err != nil {
			return err
		}
		if !there {
			continue
		}
		until, _, err := deciding.until(ctx, item)
		if err != nil {
			return err
		}
		if !until.After(now) {
			continue
		}
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO vault_revisions (id, file_id, modified_time, last_modifying_user_id, mime_type, size, original_filename, blob, removed_time)
			SELECT id, file_id, modified_time, last_modifying_user_id, mime_type, size, original_filename, blob, ? FROM revisions
			WHERE file_id = ? AND id IN (SELECT value FROM json_each(?))`, now.UTC().Format(timeLayout), id, listed(ids)); err != nil {
			return err
		}
	}
	return nil
}

// forgetVersions lets go of the versions put aside of files nothing keeps
// any more.
func (api *API) forgetVersions(ctx context.Context, now time.Time) error {
	var files []string
	return api.inWrites(ctx, func(size int) (ids []string, err error) {
		files, err = idsOf(ctx, api.store.DB(), `SELECT DISTINCT file_id FROM vault_revisions WHERE `+notKept("'versions:' || file_id")+` LIMIT ?`,
			now.UTC().Format(timeLayout), size)
		return files, err
	}, func(tx *sql.Tx, _ string) error {
		deciding, err := api.keeper(ctx, tx)
		if err != nil {
			return err
		}
		for _, id := range files {
			until := time.Time{}
			if deciding != nil {
				item, there, err := keptFileOf(ctx, tx, id)
				if err != nil {
					return err
				}
				if there {
					if until, _, err = deciding.until(ctx, item); err != nil {
						return err
					}
				}
			}
			if until.After(now) {
				if err := keepFor(ctx, tx, "versions:"+id, until, now); err != nil {
					return err
				}
			} else if _, err := tx.ExecContext(ctx, `DELETE FROM vault_revisions WHERE file_id = ?`, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// exportKept is how long an export can be downloaded, as Google's.
const exportKept = 15 * 24 * time.Hour

// forgetExports lets go of what the exports past their time hold; that they
// were made stays in their matter.
func (api *API) forgetExports(ctx context.Context, now time.Time) error {
	before := now.Add(-exportKept).UTC().Format(timeLayout)
	return api.inWrites(ctx, func(size int) ([]string, error) {
		return idsOf(ctx, api.store.DB(), `SELECT DISTINCT e.id FROM vault_exports e JOIN vault_export_files f ON f.export_id = e.id WHERE e.created_time < ? LIMIT 5`, before)
	}, func(tx *sql.Tx, ids string) error {
		return runOn(ctx, tx, ids, `DELETE FROM vault_export_files WHERE export_id IN (SELECT value FROM json_each(?))`)
	})
}

// expireTurn is how many files one look of expireKept takes, and expireMost
// how many an hour's does.
const (
	expireTurn = 200
	expireMost = 50_000
)

// expireKept deletes the files a rule says to once its days are over, though
// no one deleted them (expired). They are deleted as a person would for good,
// so the administrator can bring one back for 25 days more. It walks the files
// a stretch an hour, going on where the hour before stopped.
func (api *API) expireKept(ctx context.Context, now time.Time) error {
	db := api.store.DB()
	var from string
	if err := db.QueryRowContext(ctx, `SELECT walk FROM vault_state WHERE id = 1`).Scan(&from); err != nil {
		return err
	}
	turns := newPace(ctx, db, &api.requests, expireTurn, expireTurn)
	for looked := 0; looked < expireMost; looked += expireTurn {
		// The holds and the rules as they are now, not as the walk began.
		deciding, err := api.keeper(ctx, db)
		if err != nil || deciding == nil || !slices.ContainsFunc(deciding.rules, func(rule *vaultRule) bool { return rule.ExpireAll && rule.Days > 0 }) {
			return err
		}
		ids, err := idsOf(ctx, db, `SELECT f.id FROM files f LEFT JOIN drives d ON d.id = f.drive_id WHERE f.id > ? AND d.deleted_time IS NULL
			AND f.mime_type NOT IN ('`+FolderType+`', '`+ShortcutType+`') ORDER BY f.id LIMIT ?`, from, expireTurn)
		if err != nil {
			return err
		}
		for _, id := range ids {
			item, there, err := keptFileOf(ctx, db, id)
			if err != nil {
				return err
			}
			if !there {
				continue
			}
			ends, err := deciding.expired(ctx, item, now)
			if err != nil {
				return err
			}
			if !ends {
				continue
			}
			if err := api.removeExpired(ctx, id, now); err != nil {
				return err
			}
		}
		if from = ""; len(ids) == expireTurn {
			from = ids[len(ids)-1]
		}
		if _, err := db.ExecContext(ctx, `UPDATE vault_state SET walk = ? WHERE id = 1`, from); err != nil || from == "" {
			return err
		}
		if err := turns.next(ctx); err != nil {
			return err
		}
	}
	return nil
}

// removeExpired deletes one file whose rules are over, as long as they still
// are in the write that deletes it: a hold placed meanwhile, a rule changed or
// taken away, a label put on or someone's change to the file leaves it there.
func (api *API) removeExpired(ctx context.Context, id string, now time.Time) error {
	item, err := loadFile(ctx, api.store.DB(), member{}, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	err = api.removeTree(ctx, member{}, item, func(ctx context.Context, q querier) (bool, error) {
		deciding, err := api.keeper(ctx, q)
		if err != nil || deciding == nil {
			return false, err
		}
		item, there, err := keptFileOf(ctx, q, id)
		if err != nil || !there {
			return false, err
		}
		// One open in an editor waits till it is closed.
		if open, err := api.currentLock(ctx, q, id, ""); err != nil || open != "" {
			return false, err
		}
		return deciding.expired(ctx, item, now)
	})
	if errors.Is(err, errTakenBack) {
		return nil
	}
	return err
}

// expired says whether a file is to be deleted now for its rules being over:
// nothing keeps it any more, and each of the rules that kept it longest
// (governing) says to delete all it covers — where one of them only lets go of
// what people delete, the file is theirs to keep. A file is never deleted so
// before the rules' days have passed since it came to the server: one
// brought from elsewhere with its old dates, or brought back by an
// administrator, stays as long as a new one.
func (deciding *keeper) expired(ctx context.Context, item keptFile, now time.Time) (bool, error) {
	until, held, err := deciding.until(ctx, item)
	if err != nil || held || until.IsZero() || until.After(now) {
		return false, err
	}
	labels := sync.OnceValues(func() ([]string, error) { return labelsKept(ctx, deciding.q, item.id) })
	_, rules, err := deciding.governing(ctx, item, labels)
	if err != nil || len(rules) == 0 {
		return false, err
	}
	came, err := cameToServer(ctx, deciding.q, item.id)
	if err != nil {
		return false, err
	}
	for _, rule := range rules {
		if !rule.ExpireAll || rule.Days == 0 || came.AddDate(0, 0, rule.Days).After(now) {
			return false, nil
		}
	}
	return true, nil
}

// cameToServer is when the server last took in content of a file, or the file
// back from those deleted for good. One it can't say of came just now — and
// so does one deleted for good meanwhile, which a walk of the rules then
// passes by: it is no longer the rules' to delete.
func cameToServer(ctx context.Context, q querier, id string) (time.Time, error) {
	var came string
	err := q.QueryRowContext(ctx, `SELECT MAX(COALESCE((SELECT MAX(r.received_time) FROM revisions r WHERE r.file_id = f.id), ''), COALESCE(f.returned_time, ''))
		FROM files f WHERE f.id = ?`, id).Scan(&came)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Now(), nil
	}
	if err != nil {
		return time.Time{}, err
	}
	at, err := time.Parse(time.RFC3339, came)
	if err != nil {
		return time.Now(), nil
	}
	return at, nil
}

// vaultChanged has everything asked of again: a hold or a rule changed.
func vaultChanged(ctx context.Context, q querier) error {
	_, err := q.ExecContext(ctx, `DELETE FROM vault_kept`)
	return err
}
