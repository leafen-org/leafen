package platform

import (
	"context"

	"leafen.org/leafen/internal/tryapps"
)

// An ordinary server that opens a folder apps were tried in goes by the wall's
// clock, which the apps' may have been far ahead of: what is written under a
// time still to come would hold back what is really due then, fill a day's
// number of mails before it began, or keep a visit open for months. So what the
// tries did beyond now is let go of once, and what else has such a time has now
// instead. What an app is to do later stays, due when it said.

// afterTries lets go of it, in this order; ?1 is now.
var afterTries = []string{
	`DELETE FROM schedule_runs WHERE due_at > ?1`,
	`DELETE FROM schedule_clock WHERE at > ?1`,
	`DELETE FROM app_mails WHERE at > ?1`,
	// The words of those that waited: the line lets go of the mails themselves (delivery).
	`UPDATE app_mails SET address = '', mail = '` + mailUnsent + `' WHERE json_valid(mail) AND json_type(mail, '$.subject') IS NOT NULL`,
	`DELETE FROM app_requests WHERE at > ?1`,
	`DELETE FROM asks WHERE asked_at > ?1`,
	`DELETE FROM guest_sessions`,
	`UPDATE guest_links SET revoked_at = ?1 WHERE revoked_at = '' AND made_at > ?1`,
	`UPDATE notices SET at = min(at, ?1), seen_at = min(seen_at, ?1) WHERE at > ?1 OR seen_at > ?1`,
	`UPDATE hook_events SET received_at = min(received_at, ?1), next_at = '', ended_at = min(ended_at, ?1) WHERE received_at > ?1 OR next_at > ?1 OR ended_at > ?1`,
	`UPDATE event_failures SET failed_at = ?1 WHERE failed_at > ?1`,
	`UPDATE calls SET at = ?1 WHERE at > ?1`,
	`UPDATE app_people SET last_used_at = ?1 WHERE last_used_at > ?1`,
}

// leaveTries does it, on an ordinary server's first start on such a folder.
func (service *Service) leaveTries(ctx context.Context) error {
	return tryapps.LetGo(Name, func() error {
		tx, err := service.records().BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		for _, statement := range afterTries {
			if _, err := tx.ExecContext(ctx, statement, stamp(appNow())); err != nil {
				return err
			}
		}
		return tx.Commit()
	})
}
