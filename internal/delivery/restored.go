package delivery

import (
	"context"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
)

// What waits in an outbox as a backup is made — a mail put off by the mail
// server, a push on its way — is in the data a restore brings back, and went
// since, as like as not: it went a second time as the restored data opened
// (2026-12-30). So an outbox lets go of what was queued before its data came
// back from a backup, and sends what is queued from then on. A standby that
// takes over, a server that moved and one whose restore was undone go on where
// the data stood, and send all of it (Config.Restored says no time of theirs).

// RestoredUnsent is why a mail let go of so is settled skipped.
const RestoredUnsent = "restored"

// letGoOfRestored lets go of what waits in an outbox's table since before its
// data, the service's of that name ("" for the documents'), came back.
// Where the service keeps a record of a mail (MailBehind.Settled) it hears
// that each didn't go.
func (server *Server) letGoOfRestored(ctx context.Context, store Store, table, data string, claims bool, behind *MailBehind, now time.Time) error {
	if server.config.Restored == nil {
		return nil
	}
	at, err := server.config.Restored(ctx, data)
	if err != nil || at.IsZero() {
		return err
	}
	set, waits := `[[status]] = 'skipped', [[settled_at]] = MAX([[created_at]], {:now}), [[updated_at]] = MAX([[updated_at]], {:now})`, `[[status]] = 'pending'`
	if claims {
		set += `, [[error_code]] = '` + RestoredUnsent + `', [[lease_token]] = '', [[lease_until]] = 0`
		waits = `[[status]] IN ('pending', 'claimed')`
	}
	waits += ` AND [[created_at]] <= {:at}`
	params := dbx.Params{"now": now.UnixMilli(), "at": at.UnixMilli()}
	return store.RunInTransaction(func(in Store) error {
		told := []string{}
		if behind != nil {
			if err := in.DB().NewQuery(`SELECT [[notification_id]] FROM {{` + table + `}} WHERE ` + waits).WithContext(ctx).
				Bind(dbx.Params{"at": at.UnixMilli()}).Column(&told); err != nil {
				return err
			}
		}
		if _, err := in.DB().NewQuery(`UPDATE {{` + table + `}} SET ` + set + ` WHERE ` + waits).WithContext(ctx).Bind(params).Execute(); err != nil {
			return err
		}
		for _, id := range told {
			if err := behind.Settled(ctx, in, id, false); err != nil {
				return err
			}
		}
		return nil
	})
}
