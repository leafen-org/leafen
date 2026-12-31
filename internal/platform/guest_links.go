package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"leafen.org/leafen/internal/appengine"
	"leafen.org/leafen/internal/approoms"
)

// The links an app makes for people with no account (leafen_guest_link): one
// for whoever booked something to come back to it, say. Such a link is the
// app's own, not its maker's: it stands for the days the app gave it, whoever
// leaves meanwhile, and lets in whoever has it for as long, to the actions the
// manifest gives them (guests.actions) and to the place in the app it was made
// for (open), which the app's worker is told and neither the guest nor a screen
// can change. It is kept in the app's own file, in a table its SQL doesn't
// reach, by a digest of its token: the token itself is in its address alone,
// after "#", so no server and no log ever has it.
//
// A visit by one is named by it (ownLink) wherever a visit is named by what it
// stands by, and is asked of the link anew each time: taken back, run out, or
// the app's door shut, it is over at once.

const (
	// ownLink starts what a visit by a link of the app's own stands by
	// (guest_sessions.link_id, approoms' Grant.GuestLink): no invite link's ID
	// has a colon.
	ownLink = "app:"
	// ownLinksMost is how many of an app's links stand at a time, and
	// ownLinksOfGuests how many of them people with no account had made: the
	// rest stay for its people's work.
	ownLinksMost     = 100_000
	ownLinksOfGuests = ownLinksMost / 2
	// ownLinksNameless is whose a link is that a run with no visit had made: a
	// room's loop's, or an endpoint's anyone may call.
	ownLinksNameless = "guest"
	// linkAskLimit is how long one asking of a link in the app's file takes at most.
	linkAskLimit = 5 * time.Second
	// ownLinksCleared is how often the links that ended are cleared.
	ownLinksCleared = time.Hour
)

// ownLinkRow is a link of an app's own.
type ownLinkRow struct {
	id, open string
	ends     time.Time
}

// guestLinker is the host function leafen_guest_link for a run. A link is
// made only while the app takes people with no account, and taken back
// whether it does or not: one taken back while the door was shut stays so.
func (service *Service) guestLinker(run performance) appengine.HostFunc {
	nameless := 0
	return func(ctx context.Context, payload []byte) ([]byte, error) {
		asked, err := readGuestLink(payload)
		if err != nil {
			return nil, err
		}
		if asked.Drop {
			return []byte("{}"), service.dropOwnLink(ctx, run.app, asked.ID)
		}
		if run.kind() == runOfGuest && run.guest == nil {
			if nameless++; nameless > guestLinksAVisit {
				return nil, saysNo(reasonTooMany, "one run makes at most %d links", guestLinksAVisit)
			}
		}
		made, err := service.makeOwnLink(ctx, run, asked.Open, asked.Days)
		if err != nil {
			return nil, err
		}
		return json.Marshal(made)
	}
}

// makeOwnLink makes a link of the app's own to a place in it, for so many days.
func (service *Service) makeOwnLink(ctx context.Context, run performance, open string, days int) (guestLinkMade, error) {
	app := run.app
	if err := service.doorOpen(ctx, app, "guests.actions"); err != nil {
		return guestLinkMade{}, err
	}
	origin := service.othersOrigin(run)
	if origin == "" {
		return guestLinkMade{}, saysNo(reasonNotSet, "This server has no address people elsewhere open it at.")
	}
	if app.data == nil || !app.data.keepsLater.Load() {
		return guestLinkMade{}, saysNo(reasonFailed, "the app's data can't keep a link")
	}
	now, token, id := appNow(), hookID()+hookID(), hookID()
	ends := now.AddDate(0, 0, days)
	maker := ""
	if run.kind() == runOfGuest {
		if maker = ownLinksNameless; run.guest != nil {
			maker = run.guest.ID
		}
	}
	err := app.data.changeHidden(ctx, func(ctx context.Context, tx *sql.Tx) error {
		standing, guests, theirs := 0, 0, 0
		if err := tx.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM _leafen_guest_links WHERE ends > ? AND dropped = 0),
			(SELECT count(*) FROM _leafen_guest_links WHERE made_by <> ''), (SELECT count(*) FROM _leafen_guest_links WHERE made_by <> '' AND made_by = ?)`,
			now.UnixMilli(), maker).Scan(&standing, &guests, &theirs); err != nil {
			return err
		}
		switch {
		case maker != "" && maker != ownLinksNameless && theirs >= guestLinksAVisit:
			return saysNo(reasonTooMany, "one visit has at most %d links made", guestLinksAVisit)
		case standing >= ownLinksMost || maker != "" && guests >= ownLinksOfGuests:
			return saysNo(reasonTooMany, "as many of the app's links stand as may: revoke those no one needs")
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO _leafen_guest_links (id, token_hash, open, made_by, made, ends) VALUES (?, ?, ?, ?, ?, ?)`,
			id, guestHash(token), open, maker, now.UnixMilli(), ends.UnixMilli())
		return err
	})
	if err != nil {
		return guestLinkMade{}, err
	}
	return guestLinkMade{ID: id, URL: origin + Prefix + app.manifest.Slug + "/_/guest#" + token, Expires: ends.UTC().Format(time.RFC3339)}, nil
}

// othersOrigin is the address people elsewhere open the server at, or for a
// run that answers a request the one it came to, where the server knows that as
// its own (account.Checks.KnownOrigin): the link goes to someone else, as in a
// mail to whoever a guest names. "" where no one but this computer opens it.
func (service *Service) othersOrigin(run performance) string {
	service.notices.mu.Lock()
	server := service.notices.server
	service.notices.mu.Unlock()
	if server != nil {
		if origin := strings.TrimRight(server.LinkOrigin(), "/"); origin != "" {
			return origin
		}
	}
	if run.made == nil || service.checks.KnownOrigin == nil {
		return ""
	}
	return strings.TrimRight(service.checks.KnownOrigin(run.made, true), "/")
}

// dropOwnLink takes a link back: it opens nothing more, and whoever came by it
// leaves at once. One that isn't there, or was taken back, is no failure. What
// was taken back is written in platform.db too, so that the app's data brought
// back from a backup made before doesn't open it again.
func (service *Service) dropOwnLink(ctx context.Context, app *installed, id string) error {
	if app.data == nil || !app.data.keepsLater.Load() {
		return nil
	}
	hash, ends, held := "", int64(0), false
	// No visit by it begins as it goes (beginVisit).
	service.guestDoor.Lock()
	err := app.data.changeHidden(ctx, func(ctx context.Context, tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT token_hash, ends FROM _leafen_guest_links WHERE id = ?`, id).Scan(&hash, &ends)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		held = true
		// Where it opened is no one's to know any more.
		defer app.data.letGo()
		_, err = tx.ExecContext(ctx, `UPDATE _leafen_guest_links SET dropped = 1, open = '' WHERE id = ?`, id)
		return err
	})
	ctx = context.WithoutCancel(ctx)
	if err == nil && held {
		_, err = service.records().ExecContext(ctx, `INSERT INTO guest_links (id, app_id, room, token_hash, made_by, made_at, expires_at, revoked_at)
			VALUES (?, ?, '', ?, '', ?, ?, ?) ON CONFLICT DO NOTHING`, ownLink+id, app.manifest.ID, hash, stamp(appNow()), stamp(time.UnixMilli(ends)), stamp(appNow()))
	}
	if err == nil {
		// dropped write: a visit left is refused as its link stands no more (visitStands)
		_, _ = service.records().ExecContext(ctx, `DELETE FROM guest_sessions WHERE app_id = ? AND app_link = ?`, app.manifest.ID, id)
	}
	service.guestDoor.Unlock()
	if err != nil {
		return saysNo(reasonFailed, "the link wasn't revoked: try again")
	}
	service.rooms.Close(func(grant approoms.Grant) bool { return grant.App == app.manifest.ID && grant.GuestLink == ownLink+id })
	return nil
}

// changeHidden is a transaction of the platform's on its tables in an app's file.
func (data *appData) changeHidden(ctx context.Context, change func(ctx context.Context, tx *sql.Tx) error) error {
	ctx, end := context.WithTimeout(ctx, linkAskLimit)
	defer end()
	if err := data.take(ctx); err != nil {
		return saysNo(reasonBusy, "the app's data is busy")
	}
	defer data.give()
	tx, err := data.conn.BeginTx(context.WithoutCancel(ctx), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if err := change(context.WithoutCancel(ctx), tx); err != nil {
		return err
	}
	return tx.Commit()
}

// ownLinkBy is the app's link that a column of its line names, false for none
// that stands: taken back, run out, or never made.
func (service *Service) ownLinkBy(ctx context.Context, app *installed, column, value string) (ownLinkRow, bool) {
	found, ends := ownLinkRow{}, int64(0)
	if app.data == nil || !app.data.keepsLater.Load() || app.data.readers == nil {
		return found, false
	}
	ctx, end := context.WithTimeout(ctx, linkAskLimit)
	defer end()
	reader, err := app.data.readers.take(ctx)
	if err != nil {
		return found, false
	}
	defer app.data.readers.give(reader)
	if err := reader.conn.QueryRowContext(ctx, `SELECT id, open, ends FROM _leafen_guest_links WHERE `+column+` = ? AND dropped = 0 AND ends > ?`,
		value, appNow().UnixMilli()).Scan(&found.id, &found.open, &ends); err != nil {
		return found, false
	}
	found.ends = time.UnixMilli(ends)
	// Taken back after the backup its data came back from.
	gone := false
	err = service.records().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM guest_links WHERE id = ?)`, ownLink+found.id).Scan(&gone)
	return found, err == nil && !gone
}

// opensOwnLinks says whether an app's own links let people in now: the app
// runs, its version has something for them to do, and the administrator lets
// them come by links.
func (service *Service) opensOwnLinks(ctx context.Context, app *installed) bool {
	return app.runs() && len(partOf(app.manifest.Guests).Actions) > 0 && service.guestsOn(ctx, app)
}

// ownLinkStands is the app's own link of an ID, while it lets its guest in.
func (service *Service) ownLinkStands(ctx context.Context, app *installed, id string) (ownLinkRow, bool) {
	if !service.opensOwnLinks(ctx, app) {
		return ownLinkRow{}, false
	}
	return service.ownLinkBy(ctx, app, "id", id)
}

// clearOwnLinks clears away the links that ended, each app's now and then.
func (service *Service) clearOwnLinks(ctx context.Context) {
	now := appNow()
	if last := service.ownLinksLooked.Load(); now.Sub(time.UnixMilli(last)) < ownLinksCleared {
		return
	}
	service.ownLinksLooked.Store(now.UnixMilli())
	service.eachLater(func(app *installed) {
		_ = app.data.changeHidden(ctx, func(ctx context.Context, tx *sql.Tx) error {
			cleared, err := tx.ExecContext(ctx, `DELETE FROM _leafen_guest_links WHERE rowid IN (SELECT rowid FROM _leafen_guest_links WHERE ends <= ? LIMIT ?)`,
				now.UnixMilli(), guestsCleared)
			if err == nil {
				if gone, _ := cleared.RowsAffected(); gone > 0 {
					app.data.letGo()
				}
			}
			return err
		})
	})
}
