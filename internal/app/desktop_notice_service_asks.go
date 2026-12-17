package app

import (
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/delivery"
)

// How long a desktop app reaches its person. The services queue their
// pushes only for people they reach, and a desktop app reaches its person by
// asking for the services' notices (desktop_notice_services.go). A computer
// asleep asks nothing until it wakes, when its app asks for what came since
// it last asked: for the pushes of that time to be there to read back, the
// person stays reached for as long as the delivery counts after the app's
// last ask (delivery.DesktopReach), so the messages that came while the
// computer slept show as it wakes, as the pages' notices do. The server
// remembers, by person, when an app of theirs last asked so with its
// computer's mark — an app that can't show notifications asks without one —,
// past a restart too: in the log database, which no backup carries, written
// for a person at most once an hour, as the reach is counted in days, and
// read once, as it is first asked of.

const (
	desktopServiceAsksStoreKey  = "leafenDesktopServiceAsks"
	desktopServiceAsksSaveEvery = time.Hour
)

type desktopServiceAsks struct {
	app    core.App
	mu     sync.Mutex
	loaded bool
	// asked is when each person's app last asked; saved, when the log
	// database was last told.
	asked, saved map[string]time.Time
}

func desktopServiceAsksOf(app core.App) *desktopServiceAsks {
	return app.Store().GetOrSet(desktopServiceAsksStoreKey, func() any {
		return &desktopServiceAsks{app: app, asked: map[string]time.Time{}, saved: map[string]time.Time{}}
	}).(*desktopServiceAsks)
}

// note keeps that an app of the person asked now.
func (asks *desktopServiceAsks) note(userID string, now time.Time) {
	asks.mu.Lock()
	asks.load(now)
	if now.After(asks.asked[userID]) {
		asks.asked[userID] = now
	}
	save := now.Sub(asks.saved[userID]) >= desktopServiceAsksSaveEvery
	if save {
		asks.saved[userID] = now
	}
	asks.mu.Unlock()
	if !save {
		return
	}
	// One that isn't written is tried again in an hour; till then the
	// server's memory holds it.
	if _, err := asks.app.AuxDB().NewQuery(`INSERT INTO {{leafen_desktop_service_asks}} ([[user_id]], [[asked_at]])
		VALUES ({:userId}, {:askedAt})
		ON CONFLICT ([[user_id]]) DO UPDATE SET [[asked_at]] = MAX([[asked_at]], excluded.[[asked_at]])`).
		Bind(dbx.Params{"userId": userID, "askedAt": now.UnixMilli()}).Execute(); err != nil {
		asks.app.Logger().Warn("leafen desktop app's ask not kept", "cause", err.Error())
	}
}

// askedAt is when an app of the person last asked, the zero time for none
// known.
func (asks *desktopServiceAsks) askedAt(userID string) time.Time {
	asks.mu.Lock()
	defer asks.mu.Unlock()
	asks.load(time.Now())
	return asks.asked[userID]
}

// load reads what the log database keeps, once, letting go of asks past the
// reach; held under mu. A read that fails leaves the server's memory alone.
func (asks *desktopServiceAsks) load(now time.Time) {
	if asks.loaded {
		return
	}
	asks.loaded = true
	db := asks.app.AuxDB()
	rows := []struct {
		UserID  string `db:"user_id"`
		AskedAt int64  `db:"asked_at"`
	}{}
	if _, err := db.NewQuery(`CREATE TABLE IF NOT EXISTS {{leafen_desktop_service_asks}} (
		[[user_id]] TEXT PRIMARY KEY NOT NULL,
		[[asked_at]] INTEGER NOT NULL
	)`).Execute(); err != nil {
		asks.app.Logger().Warn("leafen desktop apps' asks not read", "cause", err.Error())
		return
	}
	since := now.Add(-delivery.DesktopReach).UnixMilli()
	if _, err := db.NewQuery(`DELETE FROM {{leafen_desktop_service_asks}} WHERE [[asked_at]] < {:since}`).
		Bind(dbx.Params{"since": since}).Execute(); err != nil {
		asks.app.Logger().Warn("leafen desktop apps' asks not read", "cause", err.Error())
		return
	}
	if err := db.NewQuery(`SELECT [[user_id]], [[asked_at]] FROM {{leafen_desktop_service_asks}}`).All(&rows); err != nil {
		asks.app.Logger().Warn("leafen desktop apps' asks not read", "cause", err.Error())
		return
	}
	for _, row := range rows {
		at := time.UnixMilli(row.AskedAt)
		if at.After(asks.asked[row.UserID]) {
			asks.asked[row.UserID] = at
		}
		if at.After(asks.saved[row.UserID]) {
			asks.saved[row.UserID] = at
		}
	}
}
