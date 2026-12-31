package app

import (
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/outbound"
)

// The calls a page plugin's hooks refuse, counted as an app's on the app
// platform are (outbound.HookRefusals): in memory, and kept a line for each
// address and day, so that what is sent to one makes the data no larger. An
// organization's address has lines of its own.

const appHookRefusalsStoreKey = "leafenAppHookRefusals"

// appHookRefusalsOf counts the server's.
func appHookRefusalsOf(app core.App) *outbound.HookRefusals {
	return app.Store().GetOrSet(appHookRefusalsStoreKey, func() any {
		return outbound.NewHookRefusals(func(counted map[outbound.HookAt]outbound.HookRefused) error { return keepAppHookRefusals(app, counted) })
	}).(*outbound.HookRefusals)
}

// keepAppHookRefusals adds what was counted to the lines of its days, and lets
// go of the days no longer told of. An app removed meanwhile keeps none.
func keepAppHookRefusals(app core.App, counted map[outbound.HookAt]outbound.HookRefused) error {
	return app.RunInTransaction(func(tx core.App) error {
		for at, held := range counted {
			if _, err := tx.DB().NewQuery(`INSERT INTO {{` + appHookRefusalsTable + `}} ([[install_id]], [[hook]], [[tenancy]], [[day]], [[count]], [[last_at]], [[why]])
				SELECT [[id]], {:hook}, {:tenancy}, {:day}, {:count}, {:last}, {:why} FROM {{leafen_app_installs}} WHERE [[id]] = {:install}
				ON CONFLICT ([[install_id]], [[hook]], [[tenancy]], [[day]]) DO UPDATE SET [[count]] = [[count]] + excluded.[[count]],
					[[last_at]] = excluded.[[last_at]], [[why]] = excluded.[[why]]`).Bind(dbx.Params{"install": at.Owner, "hook": at.Hook, "tenancy": at.For,
				"day": at.Day, "count": held.Count, "last": held.Last.UnixMilli(), "why": held.Why}).Execute(); err != nil {
				return err
			}
		}
		first, last := outbound.HookDays(time.Now())
		_, err := tx.DB().NewQuery(`DELETE FROM {{` + appHookRefusalsTable + `}} WHERE [[day]] < {:first} OR [[day]] > {:last}`).
			Bind(dbx.Params{"first": first, "last": last}).Execute()
		return err
	})
}

// appHookPlace is one of an app's hooks' addresses: the hook's own, or the one
// made for an organization.
type appHookPlace struct{ Hook, Tenancy string }

// appHookRefusedCalls is what an address refused in the last days: how many
// calls, and when and why the last of them (outbound.HookUnmade and the others).
type appHookRefusedCalls struct {
	Count int
	Last  int64
	Why   string
}

// appHooksRefused is what each of an app's hooks' addresses refused.
func appHooksRefused(app core.App, installID string) (map[appHookPlace]appHookRefusedCalls, error) {
	// dropped error: what isn't kept yet stays counted, and is told a little later
	_ = appHookRefusalsOf(app).Keep()
	days := []struct {
		Hook    string `db:"hook"`
		Tenancy string `db:"tenancy"`
		Count   int    `db:"count"`
		Last    int64  `db:"last_at"`
		Why     string `db:"why"`
	}{}
	first, last := outbound.HookDays(time.Now())
	if err := app.DB().NewQuery(`SELECT [[hook]], [[tenancy]], [[count]], [[last_at]], [[why]] FROM {{` + appHookRefusalsTable + `}}
		WHERE [[install_id]] = {:install} AND [[day]] BETWEEN {:first} AND {:last} ORDER BY [[day]]`).
		Bind(dbx.Params{"install": installID, "first": first, "last": last}).All(&days); err != nil {
		return nil, err
	}
	refused := map[appHookPlace]appHookRefusedCalls{}
	for _, day := range days {
		at := appHookPlace{day.Hook, day.Tenancy}
		refused[at] = appHookRefusedCalls{refused[at].Count + day.Count, day.Last, day.Why}
	}
	return refused, nil
}
