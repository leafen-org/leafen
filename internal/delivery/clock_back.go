package delivery

import (
	"context"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"

	"leafen.org/leafen/internal/clockback"
)

// What an outbox holds waits by the clock: a mail to go in a minute, or to be
// tried again in five. A server whose clock ran ahead and was put back left it
// waiting for as long as the clock had been ahead — a mail refused once, ten
// days ahead, went ten days later (2026-12-29). So once such a clock has stayed
// back for a while (internal/clockback) every outbox of the server is told, and
// before its next turn has what was written down ahead wait as long as it was
// to from now on: it goes once, as it would have.

// ClockPutBack tells every outbox the server runs that its clock ran ahead and
// was put back, and stayed so.
func (server *Server) ClockPutBack() {
	server.mu.Lock()
	runners := append([]*runner(nil), server.runners...)
	server.mu.Unlock()
	for _, runner := range runners {
		runner.putBack.Store(true)
		runner.Wake()
	}
}

// goOnBack has what an outbox holds go on by a clock put back, before a turn of
// it; one that couldn't yet tries before its next.
func (runner *runner) goOnBack(ctx context.Context, now time.Time) error {
	if !runner.putBack.Swap(false) {
		return nil
	}
	err := runner.back(ctx, now)
	if err != nil {
		runner.putBack.Store(true)
	}
	return err
}

func (outbox *MailOutbox) goOnBack(ctx context.Context, now time.Time) error {
	outbox.turnMu.Lock()
	defer outbox.turnMu.Unlock()
	// None is on its way between turns: what is claimed was as the server ended.
	return waitFromNow(ctx, outbox.queue.Store, outbox.table(), now, `[[status]] IN ('pending', 'claimed')`,
		`, [[lease_until]] = MIN([[lease_until]], {:now}), [[due_at]] = MIN([[due_at]], {:now} + MAX(0, [[next_attempt_at]] - [[updated_at]]))`)
}

func (outbox *PushOutbox) goOnBack(ctx context.Context, now time.Time) error {
	outbox.turnMu.Lock()
	defer outbox.turnMu.Unlock()
	return waitFromNow(ctx, outbox.queue.Store, outbox.table(), now, `[[status]] = 'pending'`, "")
}

// waitFromNow has the rows of an outbox's table that were written down at a
// time still to come wait from now on for as long as they did from then.
func waitFromNow(ctx context.Context, store Store, table string, now time.Time, waits, also string) error {
	_, err := store.DB().NewQuery(`
		UPDATE ` + table + ` SET [[next_attempt_at]] = MIN([[next_attempt_at]], {:now} + MAX(0, [[next_attempt_at]] - [[updated_at]])),
			[[created_at]] = MIN([[created_at]], {:now}), [[updated_at]] = {:now}` + also + `
		WHERE ` + waits + ` AND [[updated_at]] > {:ahead}
	`).WithContext(ctx).Bind(dbx.Params{"now": now.UnixMilli(), "ahead": now.Add(clockback.Slack).UnixMilli()}).Execute()
	return err
}
