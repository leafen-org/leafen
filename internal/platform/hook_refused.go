package platform

import (
	"context"
	"database/sql"
	"errors"
	"net/http"

	"leafen.org/leafen/internal/outbound"
)

// The calls an app's webhooks refuse. A call without the webhook's secret is
// answered one way whatever is wrong with it, and as one to an address that
// isn't there: an address says nothing of the app behind it to whoever tries
// it. So the administrator is told instead, beside the webhook in the app's
// window — how many were refused in the last days, when the last one was and
// why —, for a sender given the wrong secret goes silent there and nowhere
// else. They are counted in memory and kept a line for each webhook and day
// (outbound.HookRefusals): what is sent to an address makes the file no larger.

const stepHookRefusals = `
	-- How many calls each webhook of an app's refused on a day, and when and
	-- why the last of them (hook_refused.go).
	CREATE TABLE hook_refusals (
		app_id TEXT NOT NULL,
		hook TEXT NOT NULL,
		day TEXT NOT NULL,
		count INTEGER NOT NULL,
		last_at TEXT NOT NULL,
		why TEXT NOT NULL,
		PRIMARY KEY (app_id, hook, day)
	) WITHOUT ROWID;`

// refuseHook answers a call that isn't taken for its address or its secret.
func refuseHook(response http.ResponseWriter) {
	refuse(response, http.StatusUnauthorized, "hook_refused", "No webhook takes this call: its address or its secret isn't right.")
}

// hookSecret is a webhook's secret, or why there is none to check a call by;
// err is that not read, which says nothing of the call.
func (service *Service) hookSecret(ctx context.Context, app *installed, hook hookPart) (secret, why string, err error) {
	sealed := ""
	err = service.db.QueryRowContext(ctx, `SELECT sealed FROM hook_secrets WHERE app_id = ? AND key = ?`, app.manifest.ID, hook.Key).Scan(&sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return "", outbound.HookUnmade, nil
	}
	if err != nil {
		return "", "", err
	}
	if service.checks.Unseal != nil {
		secret, err = service.checks.Unseal(sealed)
	}
	if err != nil || secret == "" {
		return "", outbound.HookUnread, nil
	}
	return secret, "", nil
}

// keepHookRefusals adds what was counted to the lines of its days.
func (service *Service) keepHookRefusals(counted map[outbound.HookAt]outbound.HookRefused) error {
	db := service.records()
	if db == nil {
		return errors.New("platform.db isn't open")
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for at, held := range counted {
		if _, err := tx.Exec(`INSERT INTO hook_refusals (app_id, hook, day, count, last_at, why) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT (app_id, hook, day) DO UPDATE SET count = count + excluded.count, last_at = excluded.last_at, why = excluded.why`,
			at.Owner, at.Hook, at.Day, held.Count, stamp(held.Last), held.Why); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// clearHookRefusals keeps what was counted since, and lets go of the days no
// longer told of.
func (service *Service) clearHookRefusals(ctx context.Context) {
	_ = service.hookRefusals.Keep()
	first, last := outbound.HookDays(appNow())
	_, _ = service.records().ExecContext(ctx, `DELETE FROM hook_refusals WHERE day < ? OR day > ?`, first, last)
}

// hookRefusedView is what an administrator is told of a webhook's refused calls.
type hookRefusedView struct {
	// Refused is how many calls it refused in the last days, RefusedLast when
	// the last of them came, and RefusedWhy why it wasn't taken (outbound.HookUnmade
	// and the others).
	Refused     int    `json:"refused,omitzero"`
	RefusedLast string `json:"refusedLast,omitempty"`
	RefusedWhy  string `json:"refusedWhy,omitempty"`
}

// hooksRefused is what each of an app's webhooks refused, by its key.
func (service *Service) hooksRefused(ctx context.Context, appID string) map[string]hookRefusedView {
	_ = service.hookRefusals.Keep()
	refused := map[string]hookRefusedView{}
	first, last := outbound.HookDays(appNow())
	rows, err := service.records().QueryContext(ctx, `SELECT hook, count, last_at, why FROM hook_refusals WHERE app_id = ? AND day BETWEEN ? AND ? ORDER BY day`, appID, first, last)
	if err != nil {
		return refused
	}
	defer rows.Close()
	for rows.Next() {
		hook, day := "", hookRefusedView{}
		if rows.Scan(&hook, &day.Refused, &day.RefusedLast, &day.RefusedWhy) == nil {
			day.Refused += refused[hook].Refused
			refused[hook] = day
		}
	}
	return refused
}
