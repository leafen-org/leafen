package app

import (
	"cmp"
	"encoding/json"
	"math"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// A person's sign-ins by the day (account.Checks.SignInDays), from the two
// things the server keeps of them: the log's line of each sign-in, and each
// sign-in's last use. On what other days a sign-in was used is kept nowhere,
// so a day it was used on and neither made nor last used is not here.

// signInDay names one device's line on one day of the asker's zone.
type signInDay struct {
	owner, agent, ip, through string
	appWindow                 bool
	day                       time.Time
}

// signInDaysFirst is how far back the days are read at first; each time they
// don't fill a page, twice as far.
const signInDaysFirst = 7

// serviceSignInDays are the sign-ins of the people named, one line for each
// device on each day, newest first by what was last on that day, as
// serviceSignIns' rules let the one asking read them.
func serviceSignInDays(app core.App, by account.Identity, userIDs []string, zone *time.Location, before time.Time, limit int) ([]account.SignIn, error) {
	key, err := signInsAsker(app, by)
	if err != nil {
		return nil, err
	}
	if len(userIDs) == 0 {
		return []account.SignIn{}, nil
	}
	encoded, err := json.Marshal(userIDs)
	if err != nil {
		return nil, err
	}
	people := string(encoded)
	if zone == nil {
		zone = time.UTC
	}
	if limit < 1 || limit > account.MostSignIns {
		limit = account.MostSignIns
	}
	midnight := func(at time.Time, days int) time.Time {
		year, month, day := at.In(zone).Date()
		return time.Date(year, month, day+days, 0, 0, 0, 0, zone)
	}
	days := map[signInDay]*account.SignIn{}
	on := func(owner, agent, ip, through string, appWindow bool, at time.Time) *account.SignIn {
		name := signInDay{owner, agent, ip, through, appWindow, midnight(at, 0)}
		if days[name] == nil {
			days[name] = &account.SignIn{UserID: owner}
		}
		return days[name]
	}
	if err := addSignInUses(app, people, func(session usedSignIn, at time.Time) {
		if one := on(session.OwnerID, session.UserAgent, session.IP, "", session.AppWindow, at); at.After(one.Used) {
			one.Used = at
		}
	}); err != nil {
		return nil, err
	}
	var earliest int64
	if err := app.DB().NewQuery(`SELECT COALESCE(MIN([[first_at]]), {:none}) FROM {{leafen_sign_in_places}}
		WHERE [[owner_id]] IN (SELECT [[value]] FROM json_each({:people}))`).
		Bind(dbx.Params{"people": people, "none": int64(math.MaxInt64)}).Row(&earliest); err != nil {
		return nil, err
	}
	// Whole days alone are read: a page that begins within one must know what
	// was last on it, or a device the page before had would come again.
	to := midnight(time.Now(), 2)
	if !before.IsZero() {
		to = midnight(before, 1)
	}
	page := []account.SignIn{}
	for span := signInDaysFirst; ; span *= 2 {
		from := midnight(to, -span)
		if err := addSignInsMade(app, people, from, to, func(made madeSignIn, at time.Time) {
			one := on(made.OwnerID, made.UserAgent, made.IP, made.Through, made.AppWindow, at)
			if one.Count++; one.Count == 1 || at.Before(one.First) {
				one.First = at
			}
			if at.After(one.Last) {
				one.Last = at
			}
		}); err != nil {
			return nil, err
		}
		all := from.UnixNano() <= earliest
		page = page[:0]
		for name, one := range days {
			if !all && name.day.Before(from) || !before.IsZero() && !one.Latest().Before(before) {
				continue
			}
			line := *one
			line.Client = signInClient(name.through, name.agent, name.appWindow)
			line.Device, line.UserAgent, line.IP, line.Country = signInPlace(key, name.agent, name.ip, name.appWindow)
			page = append(page, line)
		}
		if all || len(page) >= limit {
			break
		}
		to = from
	}
	slices.SortFunc(page, func(a, b account.SignIn) int {
		return cmp.Or(b.Latest().Compare(a.Latest()), cmp.Compare(a.UserID, b.UserID), cmp.Compare(a.Device, b.Device), cmp.Compare(a.IP, b.IP))
	})
	return page[:min(len(page), limit)], nil
}

type madeSignIn struct {
	OwnerID   string `db:"owner_id"`
	UserAgent string `db:"user_agent"`
	IP        string `db:"ip"`
	Through   string `db:"through"`
	AppWindow bool   `db:"app_window"`
	At        int64  `db:"occurred_at"`
}

// addSignInsMade gives add each sign-in of theirs that went through from one
// moment to another, a line at a time: a program with an app password may
// have made very many.
func addSignInsMade(app core.App, people string, from, to time.Time, add func(madeSignIn, time.Time)) error {
	rows, err := app.DB().NewQuery(`
		SELECT [[owner_id]], [[user_agent]], [[ip]], CASE WHEN [[method]] = {:password} THEN {:password} ELSE '' END AS [[through]],
			[[app_window]], [[occurred_at]]
		FROM {{leafen_auth_audit_events}}
		WHERE [[owner_id]] IN (SELECT [[value]] FROM json_each({:people})) AND [[occurred_at]] >= {:from} AND [[occurred_at]] < {:to}
			AND [[outcome]] = {:success} AND [[phase]] = {:verify}
	`).Bind(dbx.Params{"people": people, "from": from.UnixNano(), "to": to.UnixNano(), "password": authAuditMethodAppPassword,
		"success": authAuditOutcomeSuccess, "verify": authAuditPhaseVerify}).Rows()
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		one := madeSignIn{}
		if err := rows.ScanStruct(&one); err != nil {
			return err
		}
		add(one, time.Unix(0, one.At).UTC())
	}
	return rows.Err()
}

type usedSignIn struct {
	ID         string `db:"id"`
	OwnerID    string `db:"owner_id"`
	UserAgent  string `db:"user_agent"`
	IP         string `db:"ip"`
	AppWindow  bool   `db:"app_window"`
	LastUsedAt int64  `db:"last_used_at"`
}

// addSignInUses gives add the last use of each of their sessions the server
// still has, ended ones too.
func addSignInUses(app core.App, people string, add func(usedSignIn, time.Time)) error {
	rows := []usedSignIn{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[owner_id]], [[user_agent]], [[ip]], [[app_window]], ` + authSessionLastUsedSQL + ` AS [[last_used_at]]
		FROM {{leafen_auth_sessions}} WHERE [[owner_id]] IN (SELECT [[value]] FROM json_each({:people}))
	`).Bind(dbx.Params{"people": people}).All(&rows); err != nil {
		return err
	}
	for _, one := range rows {
		add(one, time.UnixMilli(authSessionLastUse(one.ID, one.LastUsedAt)).UTC())
	}
	return nil
}
