package app

import (
	"context"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A server that takes no changes of its own (server_changes_elsewhere.go) —
// one whose data moved to the server that took its replica over, a standby
// following its primary — does none of its own work on its own time either,
// and neither does a paired primary that can't reach its backup place, where
// its standby may take over, nor one that doesn't know yet, as it starts,
// whether its standby took over meanwhile (replica_start_hold.go). That work
// is the mail, pushes, Slack messages and webhooks that fall due, the
// automations' and the repeating templates' schedules and runs, reminders,
// digests and notices, the jobs, the files fetched from the addresses given
// for them, and the installed apps' schedules, hooks and long runs. What such
// a server holds is the data another server goes on with, or may: a server
// its standby took over from, started again, sent each mail that fell due and
// ran each automation beside the server that took over, so people got
// everything twice (2026-12-16). Its work waits, looked at again every couple
// of seconds, and goes on from where it was once the server takes changes of
// its own again; a moved server's never goes, its data being from before the
// move. The pair's own care — the replica, the backups, the standby's
// following and what administrators are told of them — isn't held: it is how
// the pair goes on.

// serverWorkHeldLook is how often held work looks whether it may go on.
const serverWorkHeldLook = 2 * time.Second

// serverWorkHeld is whether this server holds its own work now.
func serverWorkHeld(app core.App) bool {
	return serverChangesElsewhere(app) || replicationPaused(app) || replicaOwnerUnknown(app)
}

// waitWhileServerWorkHeld waits while the server holds its work: true once it
// may go on, false once ctx ends.
func waitWhileServerWorkHeld(ctx context.Context, app core.App) bool {
	for serverWorkHeld(app) {
		if !waitUnlessStopped(ctx, serverWorkHeldLook) {
			return false
		}
	}
	return ctx.Err() == nil
}
