package platform

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"net/http"
	"strings"
	"time"

	"leafen.org/leafen/internal/approoms"
	"leafen.org/leafen/internal/outbound"
)

// Guests (docs/platform-apps.md "Guests"), as a page plugin's: once the
// administrator lets an app take them, a person who uses it makes a link to
// one of its rooms that runs out — guestLink(room, minutes) in the screen
// module — its token after "#", so no server or log sees it. A guest opens
// the app's screen with no account at /a/<slug>/_/guest and reaches only that
// room — no Leafen data, actions or outside addresses; a room takes the
// app's declared number of guests, a guest's session lasts the link's time
// or two hours, and taking a link back ends its guests at once. Opening one
// is counted as the server counts anyone with no account, a link holds only
// its share of the server's places for guests (roomForGuest), and a session
// or a link that ended is cleared away (clearGuests).

const (
	// guestHeader carries a guest's session, never a cookie.
	guestHeader = "X-Leafen-Guest"
	// guestsCleared is how many ended sessions, and links, one look clears.
	guestsCleared = 1000
)

// guestOpens counts the sessions opened, all the apps' together.
var guestOpens = outbound.NewGate()

// admitsGuest counts a guest's opening of a session against its caller's
// minute and its place's (publicCaller); false once either is full.
func (service *Service) admitsGuest(request *http.Request) bool {
	caller := service.publicCaller(request)
	release, refused := guestOpens.AdmitPlaced("guests", caller.Own, caller.Place, outbound.GateLimits{PerMinute: approoms.GuestOpensPerMinute,
		PlacePerMinute: approoms.GuestOpensPerMinute * caller.PlaceTimes, Concurrent: math.MaxInt}, time.Now(), new(uint64))
	if refused != 0 {
		return false
	}
	release()
	return true
}

// roomForGuest makes room for one more session by a link, where the link
// holds its share or the server its most (approoms.GuestSessionsPerLink):
// the guests longest away from their rooms give their places up, the link's
// own or, on a full server, the fullest link's. False when there is none to.
// The caller holds guestDoor.
func (service *Service) roomForGuest(ctx context.Context, link string) (bool, error) {
	now, ofLink, all := stamp(time.Now()), 0, 0
	if err := service.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM guest_sessions WHERE link_id = ? AND expires_at > ?),
		(SELECT count(*) FROM guest_sessions WHERE expires_at > ?)`, link, now, now).Scan(&ofLink, &all); err != nil {
		return false, err
	}
	if over := ofLink - approoms.GuestSessionsPerLink + 1; over > 0 {
		left, err := service.letGuestsGo(ctx, link, over)
		return left == 0, err
	}
	over := all - approoms.GuestSessionsMost + 1
	if over <= 0 {
		return true, nil
	}
	rows, err := service.db.QueryContext(ctx, `SELECT link_id FROM guest_sessions WHERE expires_at > ? GROUP BY link_id ORDER BY count(*) DESC`, now)
	if err != nil {
		return false, err
	}
	fullest := []string{}
	for rows.Next() {
		each := ""
		if err := rows.Scan(&each); err != nil {
			rows.Close()
			return false, err
		}
		fullest = append(fullest, each)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return false, err
	}
	for _, each := range fullest {
		if over, err = service.letGuestsGo(ctx, each, over); err != nil || over == 0 {
			return over == 0, err
		}
	}
	return false, nil
}

// letGuestsGo ends so many sessions of a link, of the guests longest away
// from its room, and says how many more it was to end than it could.
func (service *Service) letGuestsGo(ctx context.Context, link string, so int) (int, error) {
	rows, err := service.db.QueryContext(ctx, `SELECT guest FROM guest_sessions WHERE link_id = ? AND expires_at > ? ORDER BY rowid`, link, stamp(time.Now()))
	if err != nil {
		return so, err
	}
	guests := []string{}
	for rows.Next() {
		guest := ""
		if err := rows.Scan(&guest); err != nil {
			rows.Close()
			return so, err
		}
		guests = append(guests, guest)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return so, err
	}
	for _, guest := range service.rooms.Seen.LetGo(guests, so) {
		if _, err := service.db.ExecContext(ctx, `DELETE FROM guest_sessions WHERE link_id = ? AND guest = ?`, link, guest); err != nil {
			return so, err
		}
		so--
	}
	return so, nil
}

// clearGuests clears away the sessions and the links that ended, so many at
// each look: an ended session opens nothing, and an ended link has none.
func (service *Service) clearGuests(ctx context.Context) {
	service.rooms.Seen.Forget(time.Now())
	now := stamp(time.Now())
	for _, table := range []string{"guest_sessions", "guest_links"} {
		_, _ = service.records().ExecContext(ctx, `DELETE FROM `+table+` WHERE rowid IN (SELECT rowid FROM `+table+` WHERE expires_at <= ? LIMIT ?)`,
			now, guestsCleared)
	}
}

// guestsPart is what an app declares of guests in its rooms: how many a
// room takes, and each room's name for the people who make links to it.
type guestsPart struct {
	MaxPerRoom int                          `json:"maxPerRoom"`
	Names      map[string]map[string]string `json:"names,omitempty"`
}

func (manifest Manifest) checkGuests() error {
	if guests := manifest.Guests; guests != nil && (manifest.Realtime == nil || guests.MaxPerRoom < 1 || guests.MaxPerRoom > 100) {
		return errors.New("guests takes maxPerRoom 1–100, with realtime rooms")
	}
	return nil
}

func guestHash(token string) string { return approoms.GuestTokenHash(token) }

// guestsOn says the administrator lets the app take guests.
func (service *Service) guestsOn(ctx context.Context, appID string) bool {
	on := false
	_ = service.db.QueryRowContext(ctx, `SELECT enabled FROM guest_policy WHERE app_id = ?`, appID).Scan(&on)
	return on
}

// guestLinkStands says a guest link of the app still lets guests in: neither
// run out nor taken back, the app running and taking guests, and given still
// to the person who made the link. A guest is there by that person, so the
// app taken back from them ends their guests too (endTakenBack), and the link
// opens again once it is given back.
func (service *Service) guestLinkStands(ctx context.Context, app *installed, link string) bool {
	maker := ""
	err := service.db.QueryRowContext(ctx, `SELECT made_by FROM guest_links WHERE id = ? AND app_id = ? AND revoked_at = '' AND expires_at > ?`,
		link, app.manifest.ID, stamp(time.Now())).Scan(&maker)
	if err != nil || !app.runs() || !service.guestsOn(ctx, app.manifest.ID) {
		return false
	}
	may, err := service.mayStay(ctx, app, maker)
	return err == nil && may
}

// endGuestSessions ends the sessions of an app's guests: of every one, or of
// those who came by links the person named made.
func (service *Service) endGuestSessions(ctx context.Context, appID, maker string) error {
	_, err := service.db.ExecContext(ctx, `DELETE FROM guest_sessions WHERE app_id = ?
		AND (? = '' OR link_id IN (SELECT id FROM guest_links WHERE app_id = ? AND made_by = ?))`, appID, maker, appID, maker)
	return err
}

// makeGuestLink makes a link to one of the app's rooms for its person:
// POST /a/<slug>/_/guests {"room", "minutes"} (5–1440, 60 if not given).
func (service *Service) makeGuestLink(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.allower(response, request)
	if !ok {
		return
	}
	asked := struct {
		Room    string `json:"room"`
		Minutes int    `json:"minutes"`
	}{}
	if err := readJSON(request, &asked); err != nil || !roomPattern.MatchString(asked.Room) {
		refuse(response, http.StatusBadRequest, "guest_invalid", `A guest link takes {"room", "minutes"}.`)
		return
	}
	if app.manifest.Guests == nil || !service.guestsOn(request.Context(), app.manifest.ID) {
		refuse(response, http.StatusForbidden, "guests_off", "The administrator hasn't let this app take guests.")
		return
	}
	minutes := asked.Minutes
	if minutes == 0 {
		minutes = 60
	}
	if minutes < 5 || minutes > 1440 {
		refuse(response, http.StatusBadRequest, "guest_invalid", "A guest link lasts 5 to 1440 minutes.")
		return
	}
	token, link := hookID()+hookID(), hookID()
	expires := time.Now().Add(time.Duration(minutes) * time.Minute)
	if _, err := service.db.ExecContext(request.Context(), `INSERT INTO guest_links (id, app_id, room, token_hash, made_by, made_at, expires_at, revoked_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, '')`, link, app.manifest.ID, asked.Room, guestHash(token), identity.UserID, stamp(time.Now()), stamp(expires)); err != nil {
		refuse(response, http.StatusInternalServerError, "guest_failed", "The link wasn't made.")
		return
	}
	origin, _ := service.origin(request)
	answer(response, map[string]any{"id": link, "url": origin + Prefix + app.manifest.Slug + "/_/guest#" + token, "room": asked.Room,
		"expires": expires.UTC().Format(time.RFC3339)})
}

// revokeGuestLink takes a link back, its maker or the administrator: its guests leave at once.
func (service *Service) revokeGuestLink(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.allower(response, request)
	if !ok {
		return
	}
	maker := ""
	link := request.PathValue("id")
	if err := service.db.QueryRowContext(request.Context(), `SELECT made_by FROM guest_links WHERE id = ? AND app_id = ?`, link, app.manifest.ID).Scan(&maker); err != nil {
		refuse(response, http.StatusNotFound, "guest_not_found", "No such guest link.")
		return
	}
	if maker != identity.UserID {
		if admin, err := service.checks.Administrator(request.Context(), identity.UserID); err != nil || !admin {
			refuse(response, http.StatusForbidden, "guest_not_yours", "Only who made the link, or the administrator, takes it back.")
			return
		}
	}
	_, _ = service.db.ExecContext(request.Context(), `UPDATE guest_links SET revoked_at = ? WHERE id = ?`, stamp(time.Now()), link)
	_, _ = service.db.ExecContext(request.Context(), `DELETE FROM guest_sessions WHERE link_id = ?`, link)
	service.rooms.Close(func(grant approoms.Grant) bool { return grant.GuestLink == link })
	answer(response, map[string]any{"ok": true})
}

// openGuestSession opens a guest's session by a link's token: POST
// /a/<slug>/_/guest/session {"token"}, no account. It answers the session —
// sent back in X-Leafen-Guest — the app's screen and the link's room.
func (service *Service) openGuestSession(response http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	if !service.admitsGuest(request) {
		response.Header().Set("Retry-After", "60")
		refuse(response, http.StatusTooManyRequests, "guest_limited", "Too many tries; wait a minute.")
		return
	}
	app, held := service.app(request.PathValue("slug"))
	asked := struct {
		Token string `json:"token"`
	}{}
	if err := readJSON(request, &asked); err != nil || !held || app.manifest.Guests == nil || !app.runs() {
		refuse(response, http.StatusNotFound, "guest_link_gone", "This link doesn't open anything now.")
		return
	}
	var link, room, expires string
	err := service.db.QueryRowContext(ctx, `SELECT id, room, expires_at FROM guest_links WHERE token_hash = ? AND app_id = ? AND revoked_at = ''`,
		guestHash(asked.Token), app.manifest.ID).Scan(&link, &room, &expires)
	ends, _ := time.Parse(time.RFC3339, expires)
	if err != nil || !ends.After(time.Now()) || !service.guestLinkStands(ctx, app, link) {
		refuse(response, http.StatusNotFound, "guest_link_gone", "This link ran out or was revoked.")
		return
	}
	if most := time.Now().Add(approoms.GuestVisit); most.Before(ends) {
		ends = most
	}
	session := hookID() + hookID()
	// Each guest is one of their own, by their session, as a page plugin's (approoms.GuestName).
	guest := approoms.GuestName(session)
	opened, err := func() (bool, error) {
		service.guestDoor.Lock()
		defer service.guestDoor.Unlock()
		if fits, err := service.roomForGuest(ctx, link); err != nil || !fits {
			return false, err
		}
		_, err := service.db.ExecContext(ctx, `INSERT INTO guest_sessions (token_hash, link_id, app_id, room, guest, expires_at) VALUES (?, ?, ?, ?, ?, ?)`,
			guestHash(session), link, app.manifest.ID, room, guest, stamp(ends))
		return err == nil, err
	}()
	if err != nil {
		refuse(response, http.StatusInternalServerError, "guest_failed", "The session didn't open.")
		return
	}
	if !opened {
		response.Header().Set("Retry-After", "60")
		refuse(response, http.StatusServiceUnavailable, "guests_full", "The server has too many guests right now; try again later.")
		return
	}
	service.rooms.Seen.Saw(guest, time.Now())
	answer(response, map[string]any{"session": session, "name": app.manifest.NameIn(service.languageOf(request)), "room": room,
		"screen": service.screenAddress(app.manifest.Slug, guest, app.manifest.Screen), "expires": ends.UTC().Format(time.RFC3339),
		"device": app.manifest.Device})
}

// guestSession is the guest a request's X-Leafen-Guest names.
func (service *Service) guestSession(request *http.Request, app *installed) (link, room, guest string, ends time.Time, ok bool) {
	token := request.Header.Get(guestHeader)
	if token == "" {
		return "", "", "", time.Time{}, false
	}
	var expires string
	err := service.db.QueryRowContext(request.Context(), `SELECT link_id, room, guest, expires_at FROM guest_sessions WHERE token_hash = ? AND app_id = ?`,
		guestHash(token), app.manifest.ID).Scan(&link, &room, &guest, &expires)
	ends, _ = time.Parse(time.RFC3339, expires)
	if err != nil || !ends.After(time.Now()) || !service.guestLinkStands(request.Context(), app, link) {
		return "", "", "", time.Time{}, false
	}
	return link, room, guest, ends, true
}

// Guest names the guest a request to a guest's route comes from — under
// /a/<slug>/_/guest/, by a session that stands —, "" for any other: the
// server's limits count it as that guest's (app.Service's Guest).
func (service *Service) Guest(request *http.Request) string {
	slug, route, _ := strings.Cut(strings.TrimPrefix(request.URL.Path, Prefix), "/")
	app, held := service.app(slug)
	if !held || !strings.HasPrefix(route, "_/guest/") {
		return ""
	}
	_, _, guest, _, _ := service.guestSession(request, app)
	return guest
}

// guestRoom answers a guest a ticket to its link's room: POST /a/<slug>/_/guest/room.
func (service *Service) guestRoom(response http.ResponseWriter, request *http.Request) {
	app, held := service.app(request.PathValue("slug"))
	if !held {
		refuse(response, http.StatusNotFound, "guest_link_gone", "This link doesn't open anything now.")
		return
	}
	link, room, guest, ends, ok := service.guestSession(request, app)
	if !ok {
		refuse(response, http.StatusUnauthorized, "guest_session_over", "The guest's time ran out, or the link was revoked.")
		return
	}
	service.rooms.Seen.Saw(guest, time.Now())
	service.issueRoom(response, request, app, approoms.Grant{App: app.manifest.ID, Room: room, GuestLink: link, SessionEnds: ends,
		Sender: approoms.Sender{Guest: strings.TrimPrefix(guest, "guest:")}})
}

// languageOf is the language a request's browser asks for, for one with no account.
func (service *Service) languageOf(request *http.Request) string {
	language, _, _ := strings.Cut(request.Header.Get("Accept-Language"), ",")
	language, _, _ = strings.Cut(language, ";")
	return strings.TrimSpace(language)
}

// adminGuests lets an app take guests or not: {"app", "enabled"}; off ends every guest's session.
func (service *Service) adminGuests(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorThemself(response, request)
	if !ok {
		return
	}
	asked := struct {
		App     string `json:"app"`
		Enabled bool   `json:"enabled"`
	}{}
	if err := readJSON(request, &asked); err != nil {
		refuse(response, http.StatusBadRequest, "guests_invalid", `This takes {"app": "app:<slug>", "enabled": true}.`)
		return
	}
	slug, ok := appSlug(asked.App)
	app, held := service.app(slug)
	if !ok || !held || app.manifest.Guests == nil {
		refuse(response, http.StatusNotFound, "app_not_found", "No such installed app that takes guests.")
		return
	}
	if _, err := service.db.ExecContext(request.Context(), `INSERT INTO guest_policy (app_id, enabled, set_by, set_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (app_id) DO UPDATE SET enabled = excluded.enabled, set_by = excluded.set_by, set_at = excluded.set_at`,
		app.manifest.ID, asked.Enabled, identity.UserID, stamp(time.Now())); err != nil {
		refuse(response, http.StatusInternalServerError, "guests_unsaved", "It wasn't saved.")
		return
	}
	if !asked.Enabled {
		// dropped write: a session left is refused while guests are off (guestLinkStands), and the rooms end below
		_ = service.endGuestSessions(request.Context(), app.manifest.ID, "")
		service.rooms.Close(func(grant approoms.Grant) bool { return grant.App == app.manifest.ID && grant.GuestLink != "" })
	}
	answer(response, map[string]any{"ok": true, "guests": asked.Enabled})
}

// dropGuests forgets an app's guests as it is removed.
func dropGuests(ctx context.Context, tx *sql.Tx, appID string) error {
	for _, table := range []string{"guest_policy", "guest_links", "guest_sessions"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE app_id = ?`, appID); err != nil {
			return err
		}
	}
	return nil
}
