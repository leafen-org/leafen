package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A list is read with a key that stands: one taken back or ended reads for no
// one, wherever it is shown from. The pages of a person's servers hand the
// keys they hold on to each other as the person goes from one to the next
// (web lib/switcherLists.ts), so a page whose own key the person took back
// could go on reading with the one given to another's. A browser names the
// address of the page that asks, and one whose own key of that login was
// taken back is refused with every key of it, until the person allows it
// again. The address only ever refuses: a key shown without one, or with
// another's, reads no more for it.

// storedSwitcherKey is a key as one is looked up to read a list.
type storedSwitcherKey struct {
	ID        string `db:"id"`
	UserID    string `db:"user_id"`
	Holder    string `db:"holder"`
	SessionID string `db:"session_id"`
	UsedAt    int64  `db:"used_at"`
	Reads     bool   `db:"reads"`
	SignedOut bool   `db:"signed_out"`
}

// switcherKeyShown is the key a list is asked for with, where it reads from a
// page at `address`, "" for none.
func switcherKeyShown(app core.App, key, address string, now int64) (storedSwitcherKey, error) {
	shown := storedSwitcherKey{}
	err := app.DB().NewQuery(`SELECT [[id]], [[user_id]], [[holder]], [[session_id]], [[used_at]],
			[[revoked_at]] = 0 AND NOT ` + switcherKeyLapsedSQL + ` AS [[reads]],
			[[revoked_at]] > 0 AND ([[revoked_reason]] = 'signed_out' OR ` + switcherKeyAccountClosedSQL + `) AS [[signed_out]]
		FROM {{leafen_switcher_keys}} WHERE [[key_hash]] = {:hash}`).
		Bind(switcherKeyLapseParams(now, dbx.Params{"hash": switcherKeyHash(key)})).One(&shown)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return shown, errSwitcherKeyUnknown
	case err != nil:
		return shown, err
	case shown.SignedOut:
		return shown, errSwitcherKeySignedOut
	case !shown.Reads:
		return shown, errSwitcherKeyUnknown
	}
	page, named := switcherHolder(address)
	if !named || page == shown.Holder {
		return shown, nil
	}
	takenBack, err := switcherKeyTakenBackAt(app, shown, page)
	if err == nil && takenBack {
		err = errSwitcherKeyUnknown
	}
	return shown, err
}

// switcherKeyTakenBackAt is whether the person took back the last key the
// pages at `page` were given by the login that gave a key — or, where that
// one gave them none, before keys had a login.
func switcherKeyTakenBackAt(app core.App, shown storedSwitcherKey, page string) (bool, error) {
	var takenBack bool
	_, err := queryRow(app.DB().NewQuery(`SELECT [[revoked_at]] > 0 AND [[revoked_reason]] = '' FROM {{leafen_switcher_keys}}
		WHERE [[user_id]] = {:user} AND [[holder]] = {:page} AND [[session_id]] IN ({:login}, '')
		ORDER BY [[session_id]] = {:login} DESC, [[revoked_at]] = 0 DESC, [[created]] DESC LIMIT 1`).
		Bind(dbx.Params{"user": shown.UserID, "page": page, "login": shown.SessionID}), &takenBack)
	return takenBack, err
}
