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
// administrator lets an app take them (guest_lets.go), a person who uses it makes a link to
// one of its rooms that runs out — guestLink(room, minutes) in the screen
// module — its token after "#", so no server or log sees it. A guest opens
// the app's screen with no account at /a/<slug>/_/guest and reaches only that
// room — no Leafen data, actions or outside addresses; a room takes the
// app's declared number of guests, a guest's session lasts the link's time
// or two hours, and taking a link back ends its guests at once. Opening one
// is counted as the server counts anyone with no account, a link holds only
// its share of the server's places for guests (roomForGuest), and a session
// or a link that ended is cleared away (clearGuests). An app open by its own
// address takes guests with no link, who reach its other rooms too
// (guest_visits.go, guest_rooms.go). And an app may give them actions of its to
// run (guest_runs.go), files to put in (guest_files.go), and links of its own
// to come back by (guest_links.go).

const (
	// guestHeader carries a guest's session, never a cookie.
	guestHeader = "X-Leafen-Guest"
	// guestsCleared is how many ended sessions, and links, one look clears.
	guestsCleared = 1000
)

// guestOpens counts the sessions opened, all the apps' together.
var guestOpens = outbound.NewGate()

// admitsGuest counts a guest's opening of a session against its caller's
// minute and its place's (publicCaller), those of one kind — by links, or by
// an app's address — together; false once either is full.
func (service *Service) admitsGuest(request *http.Request, kind string) bool {
	caller := service.publicCaller(request)
	release, refused := guestOpens.AdmitPlaced(kind, caller.Own, caller.Place, outbound.GateLimits{PerMinute: approoms.GuestOpensPerMinute,
		PlacePerMinute: approoms.GuestOpensPerMinute * caller.PlaceTimes, Concurrent: math.MaxInt}, appNow(), new(uint64))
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
	now, ofLink, all := stamp(appNow()), 0, 0
	if err := service.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM guest_sessions WHERE link_id = ? AND expires_at > ?),
		(SELECT count(*) FROM guest_sessions WHERE link_id <> '' AND app_link = '' AND expires_at > ?)`, link, now, now).Scan(&ofLink, &all); err != nil {
		return false, err
	}
	if over := ofLink - approoms.GuestSessionsPerLink + 1; over > 0 {
		left, err := service.letVisitsGo(ctx, "", link, over)
		return left == 0, err
	}
	over := all - approoms.GuestSessionsMost + 1
	if over <= 0 {
		return true, nil
	}
	fullest, err := texts(service.db.QueryContext(ctx, `SELECT link_id FROM guest_sessions WHERE link_id <> '' AND app_link = '' AND expires_at > ? GROUP BY link_id ORDER BY count(*) DESC`, now))
	if err != nil {
		return false, err
	}
	for _, each := range fullest {
		if over, err = service.letVisitsGo(ctx, "", each, over); err != nil || over == 0 {
			return over == 0, err
		}
	}
	return false, nil
}

// letVisitsGo ends so many visits by a link — or, with none, by the address
// of the app named —, of the guests longest away from their rooms, and says
// how many more it was to end than it could.
func (service *Service) letVisitsGo(ctx context.Context, appID, link string, so int) (int, error) {
	guests, err := texts(service.db.QueryContext(ctx, `SELECT guest FROM guest_sessions WHERE link_id = ? AND (? = '' OR app_id = ?) AND expires_at > ? ORDER BY rowid`,
		link, appID, appID, stamp(appNow())))
	if err != nil {
		return so, err
	}
	for _, guest := range service.rooms.Seen.LetGo(guests, so) {
		if _, err := service.db.ExecContext(ctx, `DELETE FROM guest_sessions WHERE guest = ? AND link_id = ?`, guest, link); err != nil {
			return so, err
		}
		so--
	}
	return so, nil
}

// clearGuests clears away the sessions and the links that ended, so many at
// each look — an ended session opens nothing, and an ended link has none —,
// and the requests for guests answered long ago (guest_asks.go).
func (service *Service) clearGuests(ctx context.Context) {
	service.rooms.Seen.Forget(appNow())
	now := stamp(appNow())
	for _, table := range []string{"guest_sessions", "guest_links"} {
		_, _ = service.records().ExecContext(ctx, `DELETE FROM `+table+` WHERE rowid IN (SELECT rowid FROM `+table+` WHERE expires_at <= ? LIMIT ?)`,
			now, guestsCleared)
	}
	_, _ = service.records().ExecContext(ctx, `DELETE FROM guest_asks WHERE answer <> '' AND answered_at <= ?`, stamp(appNow().Add(-guestAsksKept)))
	service.clearOwnLinks(ctx)
}

// guestsPart is what an app declares of guests in its rooms: how many a
// room takes, and each room's name for the people who make links to it.
type guestsPart struct {
	MaxPerRoom int                          `json:"maxPerRoom,omitzero"`
	Names      map[string]map[string]string `json:"names,omitempty"`
	// ByAddress says the version takes guests who come by the app's address,
	// with no room to begin in (guest_visits.go).
	ByAddress bool `json:"byAddress,omitzero"`
	// Embed says its screen can be used on another website's page, in as much
	// room as that leaves it, for the administrator to name some (embed_sites.go).
	Embed bool `json:"embed,omitzero"`
	// Places are the places in the app that are theirs too (guest_places.go).
	Places []string `json:"places,omitempty"`
	// Actions are what they may do beside being in its rooms, and Files what
	// they may put in its files (guest_actions.go).
	Actions []guestAction `json:"actions,omitempty"`
	Files   *guestFiles   `json:"files,omitempty"`
}

func (manifest Manifest) checkGuests() error {
	guests := manifest.Guests
	switch {
	case guests == nil:
		return nil
	case manifest.Realtime != nil && (guests.MaxPerRoom < 1 || guests.MaxPerRoom > 100):
		return errors.New("guests takes maxPerRoom 1–100, with realtime rooms")
	case manifest.Realtime == nil && len(guests.Actions) == 0:
		return errors.New("guests come to the app's rooms (realtime) or to run its actions (guests.actions), and the manifest has neither")
	case manifest.Realtime == nil && guests.MaxPerRoom != 0:
		return errors.New("guests takes maxPerRoom with realtime rooms alone")
	case guests.Embed && !guests.ByAddress:
		return errors.New("guests.embed is for who comes by the app's address, on another website's page: guests.byAddress lets them")
	}
	return guests.checkPlaces()
}

func guestHash(token string) string { return approoms.GuestTokenHash(token) }

// guestLinkStands says a guest link of the app still lets guests in: neither
// run out nor taken back, the app running and taking guests, and given still
// to the person who made the link. A guest is there by that person, so the
// app taken back from them ends their guests too (endTakenBack), and the link
// opens again once it is given back.
func (service *Service) guestLinkStands(ctx context.Context, app *installed, link string) bool {
	maker := ""
	err := service.db.QueryRowContext(ctx, `SELECT made_by FROM guest_links WHERE id = ? AND app_id = ? AND revoked_at = '' AND expires_at > ?`,
		link, app.manifest.ID, stamp(appNow())).Scan(&maker)
	return err == nil && app.runs() && service.guestsOn(ctx, app) && service.linkMakerStands(ctx, app, maker)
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
	room, minutes, ok := inviteAsked(response, request)
	if !ok {
		return
	}
	// Said before the administrator is asked to let guests in: their link would open nothing yet.
	if app.manifest.Guests != nil && service.handOnOrigin(request) == "" {
		service.refuseHandOn(response, request, identity.UserID)
		return
	}
	if !service.guestsOn(request.Context(), app) {
		service.refuseGuestLink(response, request, app, identity)
		return
	}
	service.keepLink(response, request, app, room, identity.UserID, appNow().Add(minutes))
}

// inviteAsked is what an invite link is asked for, how long as given or an
// hour; it answers the refusal itself.
func inviteAsked(response http.ResponseWriter, request *http.Request) (room string, lasts time.Duration, ok bool) {
	asked := struct {
		Room    string `json:"room"`
		Minutes int    `json:"minutes"`
	}{}
	if err := readJSON(request, &asked); err != nil || !roomPattern.MatchString(asked.Room) {
		refuse(response, http.StatusBadRequest, "guest_invalid", `An invite link takes {"room", "minutes"}.`)
		return "", 0, false
	}
	minutes := asked.Minutes
	if minutes == 0 {
		minutes = 60
	}
	if minutes < 5 || minutes > 1440 {
		refuse(response, http.StatusBadRequest, "guest_invalid", "An invite link lasts 5 to 1440 minutes.")
		return "", 0, false
	}
	return asked.Room, time.Duration(minutes) * time.Minute, true
}

// keepLink makes an invite link to a room, for the person or the guest named,
// and answers it.
func (service *Service) keepLink(response http.ResponseWriter, request *http.Request, app *installed, room, maker string, expires time.Time) {
	token, link := hookID()+hookID(), hookID()
	if _, err := service.db.ExecContext(request.Context(), `INSERT INTO guest_links (id, app_id, room, token_hash, made_by, made_at, expires_at, revoked_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, '')`, link, app.manifest.ID, room, guestHash(token), maker, stamp(appNow()), stamp(expires)); err != nil {
		refuse(response, http.StatusInternalServerError, "guest_failed", "The link wasn't made.")
		return
	}
	// open has Leafen's window over the app not say its address lets no one in (platform-web/src/guestLink.ts).
	answer(response, map[string]any{"id": link, "url": service.handOnOrigin(request) + Prefix + app.manifest.Slug + "/_/guest#" + token, "room": room,
		"expires": expires.UTC().Format(time.RFC3339), "open": service.opensByAddress(request.Context(), app)})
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
		refuse(response, http.StatusNotFound, "guest_not_found", "No such invite link.")
		return
	}
	if maker != identity.UserID {
		if admin, err := service.checks.Administrator(request.Context(), identity.UserID); err != nil || !admin {
			refuse(response, http.StatusForbidden, "guest_not_yours", "Only who made the link, or the administrator, takes it back.")
			return
		}
	}
	// Begun, it is taken back to the end, whether or not who asked waits for it.
	ctx := context.WithoutCancel(request.Context())
	if _, err := service.db.ExecContext(ctx, `UPDATE guest_links SET revoked_at = ? WHERE id = ?`, stamp(appNow()), link); err != nil {
		refuse(response, http.StatusInternalServerError, "guests_unsaved", "The link wasn't revoked.")
		return
	}
	// dropped write: a session left is refused as its link stands no more
	_, _ = service.db.ExecContext(ctx, `DELETE FROM guest_sessions WHERE link_id = ?`, link)
	service.rooms.Close(func(grant approoms.Grant) bool { return grant.GuestLink == link })
	answer(response, map[string]any{"ok": true})
}

// openGuestSession opens a guest's session by a link's token: POST
// /a/<slug>/_/guest/session {"token"}, no account. It answers the session —
// sent back in X-Leafen-Guest — the app's screen and the link's room. Asked
// with a session, by the guest's page loaded again, it goes on with that one
// (resumeGuestSession).
func (service *Service) openGuestSession(response http.ResponseWriter, request *http.Request) {
	if request.Header.Get(guestHeader) != "" {
		service.resumeGuestSession(response, request)
		return
	}
	ctx := request.Context()
	if !service.admitsGuest(request, "guests") {
		response.Header().Set("Retry-After", "60")
		refuse(response, http.StatusTooManyRequests, "guest_limited", "Too many tries; wait a minute.")
		return
	}
	app, held := service.app(request.PathValue("slug"))
	asked := struct {
		Token string `json:"token"`
	}{}
	visit, why := guestVisit{}, linkGone
	if err := readJSON(request, &asked); err == nil && held && app.whole.Guests != nil {
		visit, why = service.visitBy(ctx, app, guestHash(asked.Token))
	}
	switch why {
	case "":
		service.beginVisit(response, request, app, visit)
	case linkClosed:
		refuse(response, http.StatusForbidden, linkClosed, "No one comes in by this link just now.")
	default:
		// The same words where there is no such app, or one that takes no guests: a made-up link tells no one which are there.
		refuse(response, http.StatusNotFound, linkGone, "This link ran out or was revoked.")
	}
}

// Why a link lets no one in: linkClosed to whoever has one that stands, while
// the app is stopped or the administrator lets no one come by links, and
// linkGone for one that ran out or was taken back, or never was.
const (
	linkClosed = "guest_link_closed"
	linkGone   = "guest_link_gone"
)

// visitBy is the visit a link begins, by its token's digest: an invite link to
// a room, or one the app made itself (guest_links.go). why says it lets no one in.
func (service *Service) visitBy(ctx context.Context, app *installed, hash string) (visit guestVisit, why string) {
	var link, room, maker, expires string
	err := service.db.QueryRowContext(ctx, `SELECT id, room, made_by, expires_at FROM guest_links WHERE token_hash = ? AND app_id = ? AND revoked_at = ''`,
		hash, app.manifest.ID).Scan(&link, &room, &maker, &expires)
	if err != nil {
		own, stands := service.ownLinkBy(ctx, app, "token_hash", hash)
		switch {
		case !stands:
			return visit, linkGone
		case !service.opensOwnLinks(ctx, app):
			return visit, linkClosed
		}
		return guestVisit{link: ownLink + own.id, open: own.open, ends: own.ends}, ""
	}
	ends, _ := time.Parse(time.RFC3339, expires)
	switch {
	case !ends.After(appNow()):
		return visit, linkGone
	case !app.runs() || !service.guestsOn(ctx, app):
		return visit, linkClosed
	case !service.guestLinkStands(ctx, app, link):
		return visit, linkGone
	}
	visit = guestVisit{link: link, room: room, ends: ends}
	if strings.HasPrefix(maker, "guest:") {
		// Another guest's link says which room to begin in; the visit is one
		// by the app's address, which it is open by, so no visit stands by
		// another's that stands by another's.
		visit.link, visit.ends = "", appNow().Add(approoms.AddressVisit)
	} else if most := appNow().Add(approoms.GuestVisit); most.Before(ends) {
		visit.ends = most
	}
	return visit, ""
}

// resumeGuestSession answers a session that stands as its opening did, the
// same guest for no longer: one run out, or whose link was taken back, is
// refused as it is everywhere. Nothing is made and no try at a link's token
// is spent, so a page loaded again and again takes no place of anyone's.
func (service *Service) resumeGuestSession(response http.ResponseWriter, request *http.Request) {
	if app, held := service.app(request.PathValue("slug")); held {
		if visit, ok := service.guestSession(request, app); ok && visit.site == "" {
			service.answerGuest(response, request, app, request.Header.Get(guestHeader), visit)
			return
		}
	}
	refuse(response, http.StatusUnauthorized, "guest_session_over", "The guest's time ran out, or the link was revoked.")
}

// guestSession is the visit a request's X-Leafen-Guest names, false for one
// that doesn't stand: run out, its link taken back, or by the address of an
// app that isn't open by it any more.
func (service *Service) guestSession(request *http.Request, app *installed) (guestVisit, bool) {
	token := request.Header.Get(guestHeader)
	if token == "" {
		return guestVisit{}, false
	}
	return service.visitKept(request.Context(), app, "token_hash", guestHash(token))
}

// visitKept is an app's visit by its session (token_hash) or by who its guest is
// (guest), false for one that doesn't stand now.
func (service *Service) visitKept(ctx context.Context, app *installed, column, value string) (guestVisit, bool) {
	visit, expires := guestVisit{}, ""
	err := service.db.QueryRowContext(ctx, `SELECT link_id, room, guest, expires_at, site FROM guest_sessions WHERE `+column+` = ? AND app_id = ?`,
		value, app.manifest.ID).Scan(&visit.link, &visit.room, &visit.guest, &expires, &visit.site)
	visit.ends, _ = time.Parse(time.RFC3339, expires)
	if err != nil || !visit.ends.After(appNow()) {
		return guestVisit{}, false
	}
	if id := visit.ownLink(); id != "" {
		link, stands := service.ownLinkStands(ctx, app, id)
		visit.open = link.open
		return visit, stands
	}
	return visit, service.visitStands(ctx, app, visit.link) && service.siteStands(ctx, app, visit.site)
}

// visitStands says whether visits by a link, one of the app's own by its name
// with ownLink before it, or with "" by the app's address, stand now.
func (service *Service) visitStands(ctx context.Context, app *installed, link string) bool {
	if link == "" {
		return service.opensByAddress(ctx, app)
	}
	if id, own := strings.CutPrefix(link, ownLink); own {
		_, stands := service.ownLinkStands(ctx, app, id)
		return stands
	}
	return service.guestLinkStands(ctx, app, link)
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
	visit, _ := service.guestSession(request, app)
	return visit.guest
}

// languageOf is the language someone with no account reads Leafen in, by its
// code: a run of theirs is told it as a person's is told theirs (language),
// so an app finds its words by the same name for both.
func (service *Service) languageOf(request *http.Request) string {
	if service.checks.LanguageAsked == nil {
		return "en"
	}
	return service.checks.LanguageAsked(request)
}

// dropGuests forgets an app's guests as it is removed.
func dropGuests(ctx context.Context, tx *sql.Tx, appID string) error {
	for _, table := range []string{"guest_policy", "guest_links", "guest_sessions", "guest_asks", "rooms_standing", "embed_sites"} {
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE app_id = ?`, appID); err != nil {
			return err
		}
	}
	return nil
}
