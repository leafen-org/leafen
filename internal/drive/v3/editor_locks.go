package v3

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"leafen.org/leafen/internal/drive/wopi"
)

// The lock of a file open in an editor (WOPI's): what keeps one person, or
// those who edit together in an outside editor, editing it at a time. It
// lapses unless its editor keeps it — Leafen's own within minutes of their
// last renewal, an outside editor's after the protocol's thirty — and holds
// only while the person who took it may change the file.

// editorLock is a file's lock: what it is called, who took it and since
// when, and the outside editor they have the file open in ("" for Leafen's own).
type editorLock struct{ id, userID, since, outside string }

// lockOf is the file's lock now, nil when there is none or it lapsed. A
// lock whose holder may change the file no more — their share taken back,
// the file locked — keeps no one out: its editor can neither save nor let
// it go. asked is the lock an editor names: theirs, whoever of those who
// edit together in it took it.
func (api *API) lockOf(ctx context.Context, q querier, fileID, asked string) (*editorLock, error) {
	lock, expires := editorLock{}, ""
	err := q.QueryRowContext(ctx, `SELECT lock_id, user_id, locked_time, outside, expires_time FROM editor_locks WHERE file_id = ?`, fileID).
		Scan(&lock.id, &lock.userID, &lock.since, &lock.outside, &expires)
	if errors.Is(err, sql.ErrNoRows) || err == nil && expires < Now() {
		return nil, nil
	}
	if err != nil || lock.id == asked {
		return &lock, err
	}
	holder, err := api.editorMember(ctx, q, lock.userID)
	if errors.Is(err, wopi.ErrToken) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	item, role, err := api.find(ctx, q, holder, fileID, "writer")
	if errors.Is(err, errNotFound) || errors.Is(err, errInsufficient) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if locked, _ := item.locked(); locked || !atLeast(role, "writer") {
		return nil, nil
	}
	return &lock, nil
}

// currentLock is what the file's lock is called, "" when there is none (lockOf).
func (api *API) currentLock(ctx context.Context, q querier, fileID, asked string) (string, error) {
	lock, err := api.lockOf(ctx, q, fileID, asked)
	if err != nil || lock == nil {
		return "", err
	}
	return lock.id, nil
}

// setLock takes or renews a file's lock for the life its editor's kind
// has: an outside editor's the protocol's, Leafen's own a few minutes.
func setLock(ctx context.Context, q querier, fileID, lock, userID, outside string) error {
	now, life := Now(), ownLockLife
	if outside != "" {
		life = editorLockLife
	}
	_, err := q.ExecContext(ctx, `INSERT INTO editor_locks (file_id, lock_id, user_id, outside, expires_time, locked_time) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (file_id) DO UPDATE SET lock_id = excluded.lock_id, user_id = excluded.user_id, outside = excluded.outside,
		expires_time = excluded.expires_time, locked_time = CASE WHEN editor_locks.user_id = excluded.user_id
			AND editor_locks.expires_time >= ? AND editor_locks.locked_time <> '' THEN editor_locks.locked_time ELSE excluded.locked_time END`,
		fileID, lock, userID, outside, time.Now().Add(life).UTC().Format(timeLayout), now, now)
	return err
}

// editing is who holds a file's lock now and since when, nil when no one,
// as the drive shows others: "〈name〉 has been editing for 〈minutes〉" — and,
// where they have it open in an outside editor, which: others edit it there
// together with them.
func (api *API) editing(ctx context.Context, q querier, person member, fileID string) (*editorHolderWire, error) {
	lock, err := api.lockOf(ctx, q, fileID, "")
	if err != nil || lock == nil {
		return nil, err
	}
	var name, email string
	if err := q.QueryRowContext(ctx, `SELECT display_name, email_address FROM members WHERE user_id = ?`, lock.userID).Scan(&name, &email); err != nil &&
		!errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	who := &editorHolderWire{DisplayName: name, EmailAddress: email, Since: lock.since, Me: lock.userID == person.UserID}
	if lock.outside != "" {
		if one, err := api.outsideEditor(ctx, lock.outside); err == nil {
			who.OutsideEditor = &editorOutsideWire{ID: one.ID, Name: one.Name}
		}
	}
	return who, nil
}

// Lock takes the file's lock, keeps it when it is the editor's, or moves it
// from oldLock (WOPI's UnlockAndRelock).
func (api *API) Lock(ctx context.Context, token, fileID, lock, oldLock string) error {
	return api.writing(ctx, token, fileID, func(tx *sql.Tx, person member, item *file, role string) error {
		// Moving a lock, the editor names the one it has.
		asked := lock
		if oldLock != "" {
			asked = oldLock
		}
		current, err := api.currentLock(ctx, tx, fileID, asked)
		if err != nil {
			return err
		}
		switch {
		case oldLock == "" && current != "" && current != lock:
			return &wopi.LockMismatch{Current: current, Reason: "Another editor holds the file."}
		case oldLock != "" && current != oldLock:
			return &wopi.LockMismatch{Current: current, Reason: "The old lock isn't the file's."}
		}
		of, err := api.tokenGivenTo(ctx, tx, token)
		if err != nil {
			return err
		}
		// Taken again — its page shown again from the browser's history —, a file left as it was made stays, or comes back.
		leftAsMade.cancel(fileID)
		if _, err := api.wantedAgain(ctx, tx, person, item, role); err != nil {
			return err
		}
		return setLock(ctx, tx, fileID, lock, person.UserID, of.outside)
	})
}

func (api *API) RefreshLock(ctx context.Context, token, fileID, lock string) error {
	return api.writing(ctx, token, fileID, func(tx *sql.Tx, person member, item *file, role string) error {
		current, err := api.currentLock(ctx, tx, fileID, lock)
		if err != nil {
			return err
		}
		if current != lock {
			return &wopi.LockMismatch{Current: current}
		}
		of, err := api.tokenGivenTo(ctx, tx, token)
		if err != nil {
			return err
		}
		return setLock(ctx, tx, fileID, lock, person.UserID, of.outside)
	})
}

func (api *API) Unlock(ctx context.Context, token, fileID, lock string) error {
	return api.writing(ctx, token, fileID, func(tx *sql.Tx, person member, item *file, role string) error {
		current, err := api.currentLock(ctx, tx, fileID, lock)
		if err != nil {
			return err
		}
		if current != lock {
			return &wopi.LockMismatch{Current: current}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM editor_locks WHERE file_id = ?`, fileID); err != nil {
			return err
		}
		// The editor is done: its last automatic save is read for search now.
		_, err = tx.ExecContext(ctx, readTextNow, fileID)
		return err
	})
}

// LetGo takes the file's lock where the person themself holds it, in another
// window or on another device: its editor finds the lock gone as it next
// saves or keeps it, and saves nothing over what is written here. Someone
// else's lock is theirs.
func (api *API) LetGo(ctx context.Context, token, fileID string) error {
	return api.writing(ctx, token, fileID, func(tx *sql.Tx, person member, item *file, role string) error {
		current, err := api.currentLock(ctx, tx, fileID, "")
		if err != nil || current == "" {
			return err
		}
		gone, err := tx.ExecContext(ctx, `DELETE FROM editor_locks WHERE file_id = ? AND user_id = ?`, fileID, person.UserID)
		if err != nil {
			return err
		}
		if n, err := gone.RowsAffected(); err != nil || n == 0 {
			return &wopi.LockMismatch{Current: current, Reason: "Someone else holds the file."}
		}
		return nil
	})
}

func (api *API) GetLock(ctx context.Context, token, fileID string) (string, error) {
	if _, _, _, err := api.editorPerson(ctx, api.store.DB(), token, fileID); err != nil {
		return "", err
	}
	return api.currentLock(ctx, api.store.DB(), fileID, "")
}
