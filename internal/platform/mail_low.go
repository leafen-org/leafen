package platform

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/clockback"
)

// The day's mail as it runs low. The server's administrators are told once a
// day, in one notice, as four fifths of the server's number are gone, or of
// one app's half: while there is still time to raise it. A mail there was no
// room for is counted, by a digest of it alone, until it goes or its day is
// over, so the notice and Server admin › Apps say how many are left behind.
// What people with no account may set going running out is said there alone:
// that is what the number is for.

const (
	// mailLowPercent is how much of a day's number is gone as the administrators are told.
	mailLowPercent = 80
	// mailLooksApart is how far apart the day's mail is looked at for it.
	mailLooksApart = 30 * time.Second
	// settingMailTold is what the administrators were last told of the day's mail (mailTold).
	settingMailTold = "mail.told"
	// mailLeft begins the name, as a run's own (once), of a mail there was no room for.
	mailLeft = "left:"
	// mostMailsLeft bounds how many of those are kept of an app.
	mostMailsLeft = 10_000
	// mailPlace is where the day's number is set.
	mailPlace = "/server/apps?part=app-mails"
)

// appDayMail is what an app sent in the last 24 hours.
type appDayMail struct {
	app string
	// sent went or waits to go, and guests are those of it people with no account set going.
	sent, guests int
	// left are those there was no room for.
	left int
}

// mailsByApp is the last day's mail of every app that has some.
func (service *Service) mailsByApp(ctx context.Context, now time.Time) ([]appDayMail, error) {
	rows, err := service.records().QueryContext(ctx, `SELECT app_id, SUM(went), SUM(went AND guest), SUM(left_behind) FROM (
		SELECT app_id, guest, substr(mail, 1, 1) <> '`+mailUnsent+`' AS went, substr(once, 1, 5) = '`+mailLeft+`' AS left_behind
		FROM app_mails WHERE at > ? AND at <= ?) GROUP BY app_id ORDER BY app_id`, stamp(now.Add(-mailDay)), yetToCome(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	all := []appDayMail{}
	for rows.Next() {
		each := appDayMail{}
		if err := rows.Scan(&each.app, &each.sent, &each.guests, &each.left); err != nil {
			return nil, err
		}
		all = append(all, each)
	}
	return all, rows.Err()
}

// appMailsPerDay is one app's part of the server's day, and guestMailsPerDay
// what people with no account may set going of it.
func appMailsPerDay(perDay int) int   { return (perDay + 1) / 2 }
func guestMailsPerDay(perDay int) int { return (perDay + 3) / 4 }

// runsLow says whether so many of a day's number are gone that it is told.
func runsLow(sent, most int) bool { return most > 0 && sent*100 >= most*mailLowPercent }

// leaveMail counts a mail there was no room for, where that is the day's
// number of the server or of the app: asked again, it is the same one.
func (service *Service) leaveMail(ctx context.Context, appID, name, address string, now time.Time) {
	full := (*hostNo)(nil)
	if err := service.mailRoom(ctx, appID, address, false, now); !errors.As(err, &full) || full.Reason != reasonTooMany {
		return
	}
	// dropped write: the app is told there was no room all the same; the count alone is one short
	_, _ = service.records().ExecContext(ctx, `INSERT INTO app_mails (id, app_id, once, mail, at)
		SELECT ?, ?, ?, '`+mailUnsent+`', ? WHERE (SELECT COUNT(*) FROM app_mails WHERE app_id = ? AND substr(once, 1, 5) = '`+mailLeft+`') < ?
		ON CONFLICT (app_id, once) WHERE once <> '' DO UPDATE SET at = excluded.at`,
		hookID(), appID, mailLeft+name, stamp(now), appID, mostMailsLeft)
}

// mailTold is what the administrators were last told of the day's mail.
type mailTold struct {
	// At is when, which names the notice.
	At string `json:"at"`
	// App is the one whose number ran low, "" for the server's.
	App string `json:"app,omitempty"`
	// Left is how many mails it said there was no room for.
	Left int `json:"left,omitempty"`
}

// lookAtMails tells the administrators as the day's mail runs low, and has the
// notice they were told by say how many mails are left behind since. It looks
// where a mail was sent, or left, since it last did; next is when to look
// again, -1 for not before another.
func (service *Service) lookAtMails(ctx context.Context, wall, now time.Time) (next int64) {
	mails := &service.mails
	mails.mu.Lock()
	since, waits := mails.looked.Add(mailLooksApart), mails.unlooked
	if waits && !wall.Before(since) {
		mails.looked, mails.unlooked = wall, false
	}
	mails.mu.Unlock()
	switch {
	case !waits:
		return -1
	case wall.Before(since):
		return since.UnixMilli()
	}
	// dropped write: Server admin › Apps says the same
	_ = service.tellMailsLow(ctx, now)
	return -1
}

// mailsMoved has the day's mail looked at.
func (service *Service) mailsMoved() {
	service.mails.mu.Lock()
	outbox := service.mails.outbox
	service.mails.unlooked = true
	service.mails.mu.Unlock()
	if outbox != nil {
		outbox.Wake()
	}
}

func (service *Service) tellMailsLow(ctx context.Context, now time.Time) error {
	if service.checks.TellAdministrators == nil {
		return nil
	}
	perDay, err := service.mailsPerDay(ctx)
	if err != nil {
		return err
	}
	apps, err := service.mailsByApp(ctx, now)
	if err != nil {
		return err
	}
	low, whole, sent, left := "", false, 0, 0
	for _, each := range apps {
		sent, left = sent+each.sent, left+each.left
		if runsLow(each.sent, appMailsPerDay(perDay)) {
			low = each.app
		}
	}
	// Both at once is one line, the server's: its number is the one to raise either way.
	if runsLow(sent, perDay) {
		low, whole = "", true
	}
	before, told := mailTold{}, false
	if kept, err := service.platformSetting(ctx, settingMailTold); err != nil {
		return err
	} else if kept != "" && json.Unmarshal([]byte(kept), &before) == nil {
		at, err := time.Parse(time.RFC3339, before.At)
		told = err == nil && now.Sub(at) < mailDay && !clockback.Ahead(at, now)
	}
	say := mailTold{At: stamp(now), App: low, Left: left}
	switch {
	case told:
		// The day's one notice, saying what has come of it.
		say.At = before.At
		if !whole {
			say.App = before.App
		}
		if say == before {
			return nil
		}
	case !whole && low == "":
		return nil
	}
	notice := account.AppNotice{Kind: account.AppMailLow, Key: say.At, Target: mailPlace, Count: say.Left}
	if say.App != "" {
		here := service.installedApps()
		at := slices.IndexFunc(here, func(app *installed) bool { return app.manifest.ID == say.App })
		if at < 0 {
			return nil
		}
		notice.Names = here[at].manifest.Name
	}
	// Kept before it is told, so a server that stops between the two tells it once at most.
	kept, err := json.Marshal(say)
	if err != nil {
		return err
	}
	if err := service.setPlatformSetting(ctx, settingMailTold, string(kept), ""); err != nil {
		return err
	}
	if err := service.checks.TellAdministrators(ctx, notice); err != nil {
		if !told {
			_ = service.setPlatformSetting(context.WithoutCancel(ctx), settingMailTold, "", "")
		}
		return err
	}
	return nil
}

// appMailView is an app whose mail its administrator has something to see of.
type appMailView struct {
	Name string `json:"name"`
	// Sent went in the last 24 hours, or waits to go, and Most is what one app
	// may send; both only where the first is near the second.
	Sent int `json:"sent,omitempty"`
	Most int `json:"most,omitempty"`
	// Guests is what people with no account may have an app send in a day, where they had this one send as many.
	Guests int `json:"guests,omitempty"`
}

// appMailsViewed are the apps whose day is near its end.
func (service *Service) appMailsViewed(apps []appDayMail, perDay int, language string) []appMailView {
	near := []appMailView{}
	for _, app := range service.installedApps() {
		at := slices.IndexFunc(apps, func(each appDayMail) bool { return each.app == app.manifest.ID })
		if at < 0 {
			continue
		}
		view := appMailView{Name: app.manifest.NameIn(language)}
		if most := appMailsPerDay(perDay); runsLow(apps[at].sent, most) {
			view.Sent, view.Most = apps[at].sent, most
		}
		if most := guestMailsPerDay(perDay); most > 0 && apps[at].guests >= most {
			view.Guests = most
		}
		if view.Most > 0 || view.Guests > 0 {
			near = append(near, view)
		}
	}
	return near
}
