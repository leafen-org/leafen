package delivery

import (
	"context"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"leafen.org/leafen/internal/tryapps"
)

// On a server started to try apps (internal/tryapps) no mail and no push
// leaves: each is kept there to be read as it is about to go, at the two
// places everything of them passes (sendMail, sendPush), so nothing a setting
// says, or an outbox made later, goes by them. An ordinary server that opens
// the folder such a server worked on lets go of what still waits in it: it was
// written while trying, to whoever the tries named.

// keptMail keeps a mail in place of sending it, false on an ordinary server.
func keptMail(recipient string, message []byte, pace mailPace) (kept bool, err error) {
	server := tryapps.Here()
	if server == nil {
		return false, nil
	}
	if pace.ending != nil {
		if err := pace.ending(); err != nil {
			return true, err
		}
	}
	server.Keep(tryapps.Mail, recipient, message)
	return true, nil
}

// apart is how far apart the mails from behind set out: at once where none leaves.
func apart() time.Duration {
	if tryapps.Here() != nil {
		return 0
	}
	return behindApart
}

// letGoOfTries lets go of what waits in an outbox's table, once, on an
// ordinary server that opened a folder apps were tried in.
func letGoOfTries(ctx context.Context, store Store, table string, claims bool) error {
	return tryapps.LetGo(table, func() error {
		set, waits := `[[status]] = 'skipped', [[settled_at]] = MAX([[created_at]], {:now})`, `[[status]] = 'pending'`
		if claims {
			set += `, [[error_code]] = 'tried', [[lease_token]] = '', [[lease_until]] = 0`
			waits = `[[status]] IN ('pending', 'claimed')`
		}
		_, err := store.DB().NewQuery(`UPDATE {{` + table + `}} SET ` + set + ` WHERE ` + waits).WithContext(ctx).
			Bind(dbx.Params{"now": time.Now().UnixMilli()}).Execute()
		return err
	})
}
