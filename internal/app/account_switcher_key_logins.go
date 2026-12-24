package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A list key (account_switcher_lists.go) belongs to the login that gave it,
// one for each other server's pages: a person who connects the same servers
// on two computers has a key on each, and connecting or taking back on one
// leaves the other's alone. It ends with that login, however the login is
// ended — logged out there or from another device, a password changed, an
// administrator — so nothing left on that device reads the list; where a
// device goes on in a new login, it takes its keys along. A login that only
// ran out leaves its keys: the person still reads that server's list from
// the other one's page, without having opened this server there for weeks.
//
// A key given before logins were kept names none. The browser that kept it
// puts its login on it as it is next open here (keepSwitcherKeyRoute); one
// no browser claims ends with the last login that could have given it. A key
// whose login is gone and that nothing read for a season ends too, and an
// account has no more of those for a server's pages than it may have logins,
// the ones read longest ago ending first: a login's own key is never the one
// to go.

const (
	// switcherKeyUnreadFor is how long a key with no login stays unread before it ends.
	switcherKeyUnreadFor = 90 * 24 * time.Hour
	// switcherKeysEndedKept is how many of an account's ended keys for one server's pages are kept, for a page that
	// still holds one to hear why it ended.
	switcherKeysEndedKept = 100
)

// switcherKeyLoginStandsSQL is whether the login that gave a key still stands.
const switcherKeyLoginStandsSQL = `EXISTS (SELECT 1 FROM {{leafen_auth_sessions}} [[login]]
	WHERE [[login]].[[id]] = {{leafen_switcher_keys}}.[[session_id]] AND [[login]].[[revoked_at]] = 0 AND [[login]].[[expires_at]] > {:now})`

// switcherKeyLapsedSQL is whether a key's login is gone and nothing read the key since {:unread}.
const switcherKeyLapsedSQL = `(MAX([[used_at]], [[created]]) < {:unread} AND NOT ` + switcherKeyLoginStandsSQL + `)`

// switcherKeyLapseParams are the times switcherKeyLapsedSQL goes by.
func switcherKeyLapseParams(now int64, params dbx.Params) dbx.Params {
	params["now"], params["unread"] = now, now-switcherKeyUnreadFor.Milliseconds()
	return params
}

// switcherKeyGiver is the login a request gives a key by, or the agent's
// connection it came with, and what its device calls itself.
func switcherKeyGiver(event *core.RequestEvent) (string, string) {
	giver := currentBrowserSessionID(event)
	if key, keyed := userKeyOf(event); keyed {
		giver = key.ConnectionID
	}
	return giver, boundedAuthSessionMetadata(event.Request.UserAgent(), maxAuthSessionUserAgentLength)
}

// endOtherSwitcherKeysOfGiver ends the keys a login gave the same pages
// before `kept`, and `replaced`, one its device names as its own.
func endOtherSwitcherKeysOfGiver(app core.App, userID, holder, giver, kept, replaced string, now int64) error {
	_, err := app.DB().NewQuery(`UPDATE {{leafen_switcher_keys}} SET [[revoked_at]] = {:now}
		WHERE [[user_id]] = {:user} AND [[holder]] = {:holder} AND [[revoked_at]] = 0 AND [[id]] != {:kept}
			AND ([[session_id]] = {:giver} OR [[id]] = {:replaced})`).
		Bind(dbx.Params{"now": now, "user": userID, "holder": holder, "giver": giver, "kept": kept, "replaced": replaced}).Execute()
	return err
}

// endSwitcherKeysPastRoom ends an account's keys for a server's pages that
// lapsed, or are past as many as it may have logins, and lets go of the
// ended ones past those kept.
func endSwitcherKeysPastRoom(app core.App, userID, holder string, now int64) error {
	params := func(limit int) dbx.Params {
		return switcherKeyLapseParams(now, dbx.Params{"user": userID, "holder": holder, "limit": limit})
	}
	if _, err := app.DB().NewQuery(`UPDATE {{leafen_switcher_keys}} SET [[revoked_at]] = {:now}
		WHERE [[user_id]] = {:user} AND [[holder]] = {:holder} AND [[revoked_at]] = 0 AND (` + switcherKeyLapsedSQL + ` OR [[id]] IN (
			SELECT [[id]] FROM {{leafen_switcher_keys}} WHERE [[user_id]] = {:user} AND [[holder]] = {:holder} AND [[revoked_at]] = 0
			ORDER BY ` + switcherKeyLoginStandsSQL + ` DESC, MAX([[used_at]], [[created]]) DESC, [[id]] LIMIT -1 OFFSET {:limit}
		))`).Bind(params(authSessionLimit)).Execute(); err != nil {
		return err
	}
	_, err := app.DB().NewQuery(`DELETE FROM {{leafen_switcher_keys}} WHERE [[id]] IN (
		SELECT [[id]] FROM {{leafen_switcher_keys}} WHERE [[user_id]] = {:user} AND [[holder]] = {:holder} AND [[revoked_at]] > 0
		ORDER BY [[revoked_at]] DESC, [[id]] LIMIT -1 OFFSET {:limit})`).
		Bind(dbx.Params{"user": userID, "holder": holder, "limit": switcherKeysEndedKept}).Execute()
	return err
}

// keepSwitcherKeyRoute puts the login of the browser that keeps a key on it:
// a key given before logins were kept, or by the login this one took the
// place of there.
func keepSwitcherKeyRoute(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	giver, userAgent := switcherKeyGiver(event)
	now := time.Now().UTC().UnixMilli()
	err := event.App.RunInTransaction(func(txApp core.App) error {
		id := event.Request.PathValue("keyId")
		if err := switcherKeysTakenBackGoOnIn(txApp, user.Id, `(SELECT [[session_id]] FROM {{leafen_switcher_keys}} WHERE [[id]] = {:ended})`, id, giver); err != nil {
			return err
		}
		holders := []string{}
		if err := txApp.DB().NewQuery(`UPDATE {{leafen_switcher_keys}} SET [[session_id]] = {:giver}, [[user_agent]] = {:agent}
			WHERE [[id]] = {:id} AND [[user_id]] = {:user} AND [[revoked_at]] = 0 RETURNING [[holder]]`).
			Bind(dbx.Params{"giver": giver, "agent": userAgent, "id": id, "user": user.Id}).Column(&holders); err != nil {
			return err
		}
		if len(holders) == 0 {
			return errSwitcherKeyUnknown
		}
		return endOtherSwitcherKeysOfGiver(txApp, user.Id, holders[0], giver, id, "", now)
	})
	if errors.Is(err, errSwitcherKeyUnknown) {
		return apiError(event, http.StatusNotFound, errorCodeSwitcherKeyUnknown, "No such key.")
	}
	if err != nil {
		return switcherFailure(event, err)
	}
	return event.NoContent(http.StatusNoContent)
}

// endSwitcherKeysOfLogins ends the keys the ended logins gave, in the change
// that ends them (endSignIns). `goesOn`, one of them, is the login of a
// device that goes on in a new one, whose keys wait for that
// (switcherKeysGoOnIn). An account with no login left, but for that, keeps
// none; a key that names no login goes with the last one that could have
// given it, made no later than the key.
func endSwitcherKeysOfLogins(app core.App, loginIDs, ownerIDs []string, goesOn, reason string, now int64) error {
	if len(loginIDs) == 0 {
		return nil
	}
	logins, err := json.Marshal(loginIDs)
	if err != nil {
		return err
	}
	owners, err := json.Marshal(ownerIDs)
	if err != nil {
		return err
	}
	const older = `[[login]].[[owner_id]] = {{leafen_switcher_keys}}.[[user_id]] AND [[login]].[[created_at]] <= {{leafen_switcher_keys}}.[[created]]`
	_, err = app.DB().NewQuery(`UPDATE {{leafen_switcher_keys}} SET [[revoked_at]] = {:now}, [[revoked_reason]] = {:reason}
		WHERE [[revoked_at]] = 0 AND [[user_id]] IN (SELECT [[value]] FROM json_each({:owners}))
			AND ({:goesOn} = '' OR [[session_id]] != {:goesOn} AND NOT ([[session_id]] = '' AND EXISTS (
				SELECT 1 FROM {{leafen_auth_sessions}} [[login]] WHERE [[login]].[[id]] = {:goesOn} AND ` + older + `)))
			AND ([[session_id]] IN (SELECT [[value]] FROM json_each({:logins}))
				OR NOT EXISTS (SELECT 1 FROM {{leafen_auth_sessions}} [[login]]
					WHERE [[login]].[[owner_id]] = {{leafen_switcher_keys}}.[[user_id]] AND [[login]].[[revoked_at]] = 0 AND [[login]].[[expires_at]] > {:now})
				OR [[session_id]] = ''
					AND EXISTS (SELECT 1 FROM {{leafen_auth_sessions}} [[login]]
						WHERE [[login]].[[id]] IN (SELECT [[value]] FROM json_each({:logins})) AND ` + older + `)
					AND NOT EXISTS (SELECT 1 FROM {{leafen_auth_sessions}} [[login]]
						WHERE [[login]].[[revoked_at]] = 0 AND [[login]].[[expires_at]] > {:now} AND ` + older + `))`).
		Bind(dbx.Params{"now": now, "reason": reason, "owners": string(owners), "logins": string(logins), "goesOn": goesOn}).Execute()
	return err
}

// switcherKeysGoOnIn puts the new login of a device on the keys its ended
// one gave, and on those naming none that it alone could have given.
func switcherKeysGoOnIn(app core.App, ownerID, endedLoginID, loginID string) error {
	if endedLoginID == "" || loginID == "" {
		return nil
	}
	_, err := app.DB().NewQuery(`UPDATE {{leafen_switcher_keys}} SET [[session_id]] = {:login}
		WHERE [[user_id]] = {:owner} AND [[revoked_at]] = 0 AND ([[session_id]] = {:ended} OR [[session_id]] = ''
			AND EXISTS (SELECT 1 FROM {{leafen_auth_sessions}} [[before]]
				WHERE [[before]].[[id]] = {:ended} AND [[before]].[[created_at]] <= {{leafen_switcher_keys}}.[[created]])
			AND NOT EXISTS (SELECT 1 FROM {{leafen_auth_sessions}} [[other]]
				WHERE [[other]].[[owner_id]] = {:owner} AND [[other]].[[revoked_at]] = 0 AND [[other]].[[expires_at]] > {:now}
					AND [[other]].[[created_at]] <= {{leafen_switcher_keys}}.[[created]]))`).
		Bind(dbx.Params{"login": loginID, "owner": ownerID, "ended": endedLoginID, "now": time.Now().UTC().UnixMilli()}).Execute()
	if err != nil {
		return err
	}
	return switcherKeysTakenBackGoOnIn(app, ownerID, `{:ended}`, endedLoginID, loginID)
}

// switcherKeysTakenBackGoOnIn puts a device's new login on the keys its ended
// one gave and the person took back, so that the pages those were given to
// stay without the list there (switcherKeyShown). `endedSQL` gives the ended
// login from {:ended}.
func switcherKeysTakenBackGoOnIn(app core.App, ownerID, endedSQL, ended, loginID string) error {
	if ended == "" || loginID == "" {
		return nil
	}
	_, err := app.DB().NewQuery(`UPDATE {{leafen_switcher_keys}} SET [[session_id]] = {:login}
		WHERE [[user_id]] = {:owner} AND [[revoked_at]] > 0 AND [[session_id]] != '' AND [[session_id]] != {:login} AND [[session_id]] = ` + endedSQL).
		Bind(dbx.Params{"login": loginID, "owner": ownerID, "ended": ended}).Execute()
	return err
}

func ensureNativeSwitcherKeyLoginsSchema(app core.App) error {
	for _, column := range []string{"session_id", "user_agent"} {
		if _, err := app.DB().NewQuery(`ALTER TABLE {{leafen_switcher_keys}} ADD COLUMN [[` + column + `]] TEXT NOT NULL DEFAULT ''`).Execute(); err != nil {
			return err
		}
	}
	return validateNativeSwitcherKeyLoginsSchema(app)
}

func validateNativeSwitcherKeyLoginsSchema(app core.App) error {
	var columns int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM pragma_table_info('leafen_switcher_keys')
		WHERE [[name]] IN ('session_id', 'user_agent') AND [[notnull]] = 1`).Row(&columns); err != nil {
		return err
	}
	if columns != 2 {
		return errors.New(errorCodeSchemaMigrationHistoryInvalid + ": leafen_switcher_keys doesn't keep the logins that gave its keys")
	}
	return nil
}
