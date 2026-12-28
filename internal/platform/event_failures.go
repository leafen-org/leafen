package platform

import (
	"context"
	"errors"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/outbound"
)

// The changes an app was handed (tables.go, follows.go) whose action failed every time:
// the pages hand each five times and then let it go, so nothing of it would
// be left but a line in the server's log. The platform keeps, for as long as
// a webhook's calls, that one was lost and why, and the administrator reads
// it where they read of the app's webhooks (hooks.go), in the same words.

// handed is deliver as the pages call it: a change that fails on its last
// try is kept as lost. One that panics failed as any other.
func (service *Service) handed(ctx context.Context, slug string, event account.AppEvent) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = &panicked{where: "the run", reference: logPanic("a change handed to "+slug, recovered)}
		}
		// What the pages hand again all the same: it wasn't a try (account.AppTables.Watch).
		if err == nil || !event.Last || ctx.Err() != nil || errors.Is(err, account.ErrAppNotRun) {
			return
		}
		service.keepLostEvent(ctx, slug, event.Rule, err)
	}()
	return service.deliver(ctx, slug, event)
}

func (service *Service) keepLostEvent(ctx context.Context, slug, event string, why error) {
	app, held := service.app(slug)
	if !held {
		return
	}
	// dropped write: the pages log the change they let go; unkept, the administrator's count is one short
	_, _ = service.records().ExecContext(ctx, `INSERT INTO event_failures (app_id, event, error, failed_at) VALUES (?, ?, ?, ?)`,
		app.manifest.ID, event, runFailureCode(why), stamp(appNow()))
}

// clearLostEvents clears away what was kept of them a week ago.
func (service *Service) clearLostEvents(ctx context.Context) {
	// dropped write: what stays is looked at again in the next look
	_, _ = service.records().ExecContext(ctx, `DELETE FROM event_failures WHERE id IN (SELECT id FROM event_failures WHERE failed_at < ? LIMIT ?)`,
		stamp(appNow().Add(-outbound.HookKeep)), hooksCleared)
}

// eventView is one of the changes an app hears of, as the administrator sees it.
type eventView struct {
	Key string `json:"key"`
	// Types are the changes, as the pages name them, or databaseRowsChanged
	// for the databases its people chose (perPerson).
	Types []string `json:"types"`
	// Table is the key of the app's table whose rows it is about, "" for any change.
	Table string `json:"table,omitempty"`
	// Failed is how many changes were lost in the last week, its action having
	// failed for good, and LastError why it did the last time (runFailureCode).
	Failed    int    `json:"failed,omitempty"`
	LastError string `json:"lastError,omitempty"`
}

// databaseRowsChanged is what a perPerson event hears of, named as the pages name a change.
const databaseRowsChanged = "database.rows_changed"

// eventsOf is what an app hears of, for the administrator.
func (service *Service) eventsOf(ctx context.Context, app *installed) []eventView {
	views := []eventView{}
	for _, event := range app.manifest.Events {
		view := eventView{Key: event.Key, Types: event.Types, Table: event.DataSource}
		if event.PerPerson {
			view.Types = []string{databaseRowsChanged}
		}
		_ = service.records().QueryRowContext(ctx, `SELECT count(*) FROM event_failures WHERE app_id = ? AND event = ?`,
			app.manifest.ID, event.Key).Scan(&view.Failed)
		if view.Failed > 0 {
			_ = service.records().QueryRowContext(ctx, `SELECT error FROM event_failures WHERE app_id = ? AND event = ?
				ORDER BY failed_at DESC, id DESC LIMIT 1`, app.manifest.ID, event.Key).Scan(&view.LastError)
		}
		views = append(views, view)
	}
	return views
}
