package app

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A computer asleep shows each notice once as it wakes. While the desktop app
// asks, its computer's browsers are left what it shows
// (desktop_notice_watches.go); a computer asleep asks nothing, and its app,
// as it wakes, shows what came meanwhile. Had the browsers been pushed again
// a minute into its sleep, their push service would hand them the same
// notices as the computer woke, and each would show twice. So the app tells
// the server just before its computer sleeps (the Mac's sleep notice, a
// Windows suspend), and that computer's browsers stay left out of what the
// app was asking for until the computer is awake again: its app asks, or a
// page there keeps its push subscription with the mark (web_push.go) — at
// most a day, so a computer that never comes back, or whose app no longer
// asks, has its browsers pushed again by then; meanwhile the notices wait in
// the inbox and on the badge. A sleep the app couldn't tell the server of
// goes by the minute as before. The app tells it as it ends too, or when it
// can no longer show notifications, and the browsers are pushed again at
// once. What a computer asleep asked for last is kept in the log database,
// which no backup carries, past a restart, read once, as it is first asked
// of.

// desktopNoticeAsleepMost is the longest a computer's browsers are left out
// after its app said it goes to sleep.
const desktopNoticeAsleepMost = 24 * time.Hour

// The states the app tells a computer is in.
const (
	desktopComputerAsleep = "asleep"
	desktopComputerAway   = "away"
)

type desktopComputerStateInput struct {
	Computer string `json:"computer"`
	State    string `json:"state"`
}

// tellDesktopComputerState is the desktop app saying its computer goes to
// sleep ("asleep") or that it no longer shows the person's notices there,
// ending or unable to ("away").
func tellDesktopComputerState(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	input := desktopComputerStateInput{}
	if err := event.BindBody(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, "Check the body: computer and state, as JSON.")
	}
	if strings.TrimSpace(input.Computer) == "" {
		return refuseMissingInput(event, errorCodeInvalidInput, "computer", "the desktop app's mark for this computer, as it names it asking for notices.")
	}
	mark := desktopComputerMark(input.Computer)
	if mark == "" {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, "Check computer: the desktop app's mark for this computer, as it names it asking for notices.")
	}
	watches := desktopNoticeWatchesOf(event.App)
	switch input.State {
	case desktopComputerAsleep:
		watches.sleeps(user.Id, mark, time.Now())
	case desktopComputerAway:
		watches.leaves(user.Id, mark)
	default:
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, `Check state: "asleep" as the computer goes to sleep, or "away" as the app ends.`)
	}
	return event.NoContent(http.StatusNoContent)
}

// sleeps keeps that the computer the mark names goes to sleep now: what its
// app asked for within the minute stays left to it.
func (watches *desktopNoticeWatches) sleeps(userID, mark string, now time.Time) {
	watches.mu.Lock()
	watches.load(now)
	names := []string{}
	for name, at := range watches.byPerson[userID][mark] {
		if now.Sub(at) <= desktopNoticeWatchFresh {
			names = append(names, name)
		}
	}
	if len(names) > 0 {
		if watches.asleep[userID] == nil {
			watches.asleep[userID] = map[string]time.Time{}
		}
		watches.asleep[userID][mark] = now
	}
	watches.mu.Unlock()
	if len(names) == 0 {
		return
	}
	sort.Strings(names)
	listed, err := json.Marshal(names)
	if err == nil {
		_, err = watches.app.AuxDB().NewQuery(`INSERT INTO {{leafen_desktop_asleep_computers}}
			([[user_id]], [[computer]], [[watches]], [[asleep_at]]) VALUES ({:userId}, {:computer}, {:watches}, {:asleepAt})
			ON CONFLICT ([[user_id]], [[computer]]) DO UPDATE SET [[watches]] = excluded.[[watches]], [[asleep_at]] = excluded.[[asleep_at]]`).
			Bind(dbx.Params{"userId": userID, "computer": mark, "watches": string(listed), "asleepAt": now.UnixMilli()}).Execute()
	}
	// One that isn't written is kept in the server's memory till a restart.
	if err != nil {
		watches.app.Logger().Warn("leafen desktop app's computer asleep not kept", "cause", err.Error())
	}
}

// leaves lets go at once of what the app with this mark asked for: that
// computer's browsers are pushed again.
func (watches *desktopNoticeWatches) leaves(userID, mark string) {
	watches.mu.Lock()
	watches.load(time.Now())
	_, asleep := watches.asleep[userID][mark]
	delete(watches.byPerson[userID], mark)
	delete(watches.asleep[userID], mark)
	watches.mu.Unlock()
	if asleep {
		watches.forgetAsleep(userID, mark)
	}
}

// awake keeps that a page on the computer the mark names asked: it doesn't
// sleep.
func (watches *desktopNoticeWatches) awake(userID, mark string, now time.Time) {
	if userID == "" || mark == "" {
		return
	}
	watches.mu.Lock()
	watches.load(now)
	woke := watches.wake(userID, mark, now)
	watches.mu.Unlock()
	if woke {
		watches.forgetAsleep(userID, mark)
	}
}

// wake ends the computer's sleep, if it slept: what it asked for as it went
// to sleep goes on by the minute from now. Held under mu.
func (watches *desktopNoticeWatches) wake(userID, mark string, now time.Time) bool {
	if _, asleep := watches.asleep[userID][mark]; !asleep {
		return false
	}
	for name, at := range watches.byPerson[userID][mark] {
		if watches.heldAsleep(userID, mark, at, now) {
			watches.byPerson[userID][mark][name] = now
		}
	}
	delete(watches.asleep[userID], mark)
	return true
}

// heldAsleep says whether what the app with this mark last asked for at
// `at` is still left to it because its computer sleeps: it asked within the
// minute before it said so, less than a day ago. Held under mu.
func (watches *desktopNoticeWatches) heldAsleep(userID, mark string, at, now time.Time) bool {
	asleepAt, asleep := watches.asleep[userID][mark]
	return asleep && now.Sub(asleepAt) <= desktopNoticeAsleepMost && asleepAt.Sub(at) <= desktopNoticeWatchFresh
}

// forgetAsleep takes a computer that woke out of the log database.
func (watches *desktopNoticeWatches) forgetAsleep(userID, mark string) {
	if _, err := watches.app.AuxDB().NewQuery(`DELETE FROM {{leafen_desktop_asleep_computers}}
		WHERE [[user_id]] = {:userId} AND [[computer]] = {:computer}`).
		Bind(dbx.Params{"userId": userID, "computer": mark}).Execute(); err != nil {
		watches.app.Logger().Warn("leafen desktop app's computer awake not kept", "cause", err.Error())
	}
}

// load reads the computers asleep the log database keeps, once, letting go
// of those past a day; held under mu. A read that fails leaves the server's
// memory alone.
func (watches *desktopNoticeWatches) load(now time.Time) {
	if watches.loaded {
		return
	}
	watches.loaded = true
	db := watches.app.AuxDB()
	warn := func(err error) {
		watches.app.Logger().Warn("leafen desktop apps' computers asleep not read", "cause", err.Error())
	}
	if _, err := db.NewQuery(`CREATE TABLE IF NOT EXISTS {{leafen_desktop_asleep_computers}} (
		[[user_id]] TEXT NOT NULL,
		[[computer]] TEXT NOT NULL,
		[[watches]] TEXT NOT NULL,
		[[asleep_at]] INTEGER NOT NULL,
		PRIMARY KEY ([[user_id]], [[computer]])
	)`).Execute(); err != nil {
		warn(err)
		return
	}
	since := now.Add(-desktopNoticeAsleepMost).UnixMilli()
	if _, err := db.NewQuery(`DELETE FROM {{leafen_desktop_asleep_computers}} WHERE [[asleep_at]] < {:since}`).
		Bind(dbx.Params{"since": since}).Execute(); err != nil {
		warn(err)
		return
	}
	rows := []struct {
		UserID   string `db:"user_id"`
		Computer string `db:"computer"`
		Watches  string `db:"watches"`
		AsleepAt int64  `db:"asleep_at"`
	}{}
	if err := db.NewQuery(`SELECT [[user_id]], [[computer]], [[watches]], [[asleep_at]] FROM {{leafen_desktop_asleep_computers}}`).
		All(&rows); err != nil {
		warn(err)
		return
	}
	for _, row := range rows {
		names := []string{}
		if json.Unmarshal([]byte(row.Watches), &names) != nil || len(names) == 0 {
			continue
		}
		marks := watches.byPerson[row.UserID]
		if marks == nil {
			marks = map[string]map[string]time.Time{}
			watches.byPerson[row.UserID] = marks
		}
		if marks[row.Computer] == nil && len(marks) >= desktopNoticeWatchesPerPersonMax {
			continue
		}
		asleepAt := time.UnixMilli(row.AsleepAt)
		if marks[row.Computer] == nil {
			marks[row.Computer] = map[string]time.Time{}
		}
		for _, name := range names {
			if at, kept := marks[row.Computer][name]; !kept || at.Before(asleepAt) {
				marks[row.Computer][name] = asleepAt
			}
		}
		if watches.asleep[row.UserID] == nil {
			watches.asleep[row.UserID] = map[string]time.Time{}
		}
		watches.asleep[row.UserID][row.Computer] = asleepAt
	}
}
