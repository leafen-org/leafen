package app

import (
	"maps"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/account"
)

// endSignIns ends the sign-ins still open that where picks, with its
// params, and answers how many: every way a sign-in ends goes through here —
// its person ending one, the rest, or those without a second factor, an
// administrator or a service's, a password changed, an account blocked, a
// new device taking the oldest one's place, the server's new address taking
// the earlier one's, and the connection that made one ending — so what
// follows is told each time alike, once the change commits: the open
// collaboration sockets are checked again, and the people's open screens ask
// at once and hear that they are logged out. The list keys they gave other
// servers' pages end with them (account_switcher_key_logins.go).
func endSignIns(app core.App, where string, params dbx.Params) (int64, error) {
	return endSignInsAnd(app, where, params, "", "")
}

// endOwnSignIn ends a sign-in its own device logs out of: the pages its list
// keys were given drop the account.
func endOwnSignIn(app core.App, sessionID, ownerID string) (int64, error) {
	ended, err := endSignInsAnd(app, `[[id]] = {:id} AND [[owner_id]] = {:ownerId}`, dbx.Params{"id": sessionID, "ownerId": ownerID}, "", switcherKeySignedOut)
	if err == nil && ended > 0 {
		tellSignInNews(app, ownerID, account.SignedOut)
	}
	return ended, err
}

// endSignInsAnd ends sign-ins as endSignIns: `goesOn`, one of them, is a
// device's that goes on in a new one, its list keys with it
// (switcherKeysGoOnIn); `keysEnded` is what the pages holding the others'
// keys hear.
func endSignInsAnd(app core.App, where string, params dbx.Params, goesOn, keysEnded string) (int64, error) {
	now := time.Now().UTC().UnixMilli()
	bound := dbx.Params{"endedNow": now}
	for name, value := range params {
		bound[name] = value
	}
	ended := []struct {
		ID    string `db:"id"`
		Owner string `db:"owner_id"`
	}{}
	ids, owners := []string{}, []string{}
	if err := app.RunInTransaction(func(txApp core.App) error {
		if err := txApp.DB().NewQuery(`UPDATE {{leafen_auth_sessions}} SET [[revoked_at]] = {:endedNow}, [[updated_at]] = {:endedNow}
			WHERE [[revoked_at]] = 0 AND (` + where + `) RETURNING [[id]], [[owner_id]]`).Bind(bound).All(&ended); err != nil {
			return err
		}
		for _, signIn := range ended {
			ids, owners = append(ids, signIn.ID), append(owners, signIn.Owner)
		}
		return endSwitcherKeysOfLogins(txApp, ids, owners, goesOn, keysEnded, now)
	}); err != nil {
		return 0, err
	}
	recheckCollaborationAccessAfterCommit(app)
	endSignInWaits(app, owners...)
	return int64(len(ended)), nil
}

// endSignInWaits ends the waits of a person's open screens once one of
// their sign-ins ends (endSignIns, or another process's end the server
// follows, sign_in_ends_follow.go), so each screen asks again at once and
// the ended one hears it is signed out then, rather than when its wait runs
// out. After the change commits; several people's at once in one pass over
// the open waits.
func endSignInWaits(app core.App, ownerIDs ...string) {
	owners := make(map[string]struct{}, len(ownerIDs))
	for _, ownerID := range ownerIDs {
		if ownerID != "" {
			owners[ownerID] = struct{}{}
		}
	}
	if len(owners) == 0 {
		return
	}
	end := func() {
		workspacePageListWatches.Range(func(_, watch any) bool {
			watch.(*workspacePageListWatch).endUsers(owners)
			return true
		})
		tellSignInsEnded(app, owners)
		documentsDeliveryOf(app).server.DesktopWaitsOver(slices.Collect(maps.Keys(owners))...)
	}
	if transaction := app.TxInfo(); transaction != nil {
		transaction.OnComplete(func(err error) error {
			if err == nil {
				end()
			}
			return nil
		})
		return
	}
	end()
}
