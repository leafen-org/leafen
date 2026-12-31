package platform

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/approoms"
)

// Guests by an app's own address (docs/platform-apps.md "Guests"): where the
// administrator lets it, and the version says in its manifest that it knows
// what to do with someone who comes with no room (guests.byAddress), whoever
// opens /a/<slug>/ with no account gets the app's first screen, joins its
// rooms and opens some. A visit so begun has no link: it stands by the app
// being open by its address, and ends for everyone the moment it isn't. Such
// visits have a number of their own on the server, so however many come,
// invite links and the app's people lose none of theirs.
//
// Someone the address doesn't open for hears the same whatever the reason —
// no such app, a stopped one, one that takes no guests, or only by links —,
// so an address tells no one which apps are here.

// addressGuest is whom the files of an app's screen are opened to for its
// guests by its address, all of them alike: the app open by it is what opens them.
const addressGuest = "guest:by-address"

// opensByAddress says whether an app is open now to anyone with its address:
// its version takes them, the administrator lets it as the app is given now
// (opensTo), and the server doesn't block guests. One that can't be read is
// not, nor is none (nil) — read all the same, so that the time it takes tells
// no app from none.
func (service *Service) opensByAddress(ctx context.Context, app *installed) bool {
	id := ""
	if app != nil {
		id = app.manifest.ID
	}
	let, blocked := service.guestsLet(ctx, id), service.guestsBlocked(ctx)
	return app != nil && app.manifest.Guests != nil && app.manifest.Guests.ByAddress && app.runs() && let.opensTo(app.audience) && !blocked
}

// openByAddress opens a visit by an app's address: POST /a/<slug>/_/guest/visit,
// no account. Asked with a visit's session, by the guest's page loaded again,
// it goes on with that one while it stands. The page another website holds
// names it, {"embed": "https://www.example.com"}: a visit begun there goes on
// there alone, and none begun anywhere else goes on there (embed_sites.go).
func (service *Service) openByAddress(response http.ResponseWriter, request *http.Request) {
	ctx := request.Context()
	app, _ := service.app(request.PathValue("slug"))
	asked := struct {
		Embed string `json:"embed"`
	}{}
	// dropped read: with nothing said it is the app's own page
	_ = readJSON(request, &asked)
	open := service.opensByAddress(ctx, app) && service.siteStands(ctx, app, asked.Embed)
	if open && request.Header.Get(guestHeader) != "" {
		if visit, stands := service.guestSession(request, app); stands && visit.site == asked.Embed {
			service.answerGuest(response, request, app, request.Header.Get(guestHeader), visit)
			return
		}
	}
	// Counted before it says anything of the app, and apart from the links' (admitsGuest).
	if !service.admitsGuest(request, "guests by address") {
		response.Header().Set("Retry-After", "60")
		refuse(response, http.StatusTooManyRequests, "guest_limited", "Too many tries; wait a minute.")
		return
	}
	if !open {
		refuse(response, http.StatusNotFound, "guest_closed", "Log in to open this.")
		return
	}
	service.beginVisit(response, request, app, guestVisit{site: asked.Embed, ends: appNow().Add(approoms.AddressVisit)})
}

// guestVisit is a guest's visit to an app: the link it stands by, "" for one
// by the app's address, the room it begins in, if any, or the place in the app
// that a link of the app's own opens (open), who the guest is, the website on
// whose page it is, "" for none, and when it ends.
type guestVisit struct {
	link, room, open, guest, site string
	ends                          time.Time
}

// ownLink is the ID of the app's own link the visit stands by, "" for any other.
func (visit guestVisit) ownLink() string {
	id, own := strings.CutPrefix(visit.link, ownLink)
	if !own {
		return ""
	}
	return id
}

// guestMark begins a guest's name among people's (approoms.GuestName).
const guestMark = "guest:"

// told is the visit's guest as a run of theirs hears of them (started_by.go).
func (visit guestVisit) told() *toldGuest {
	guest := &toldGuest{ID: strings.TrimPrefix(visit.guest, guestMark)}
	if id := visit.ownLink(); id != "" {
		guest.Link = &toldGuestLink{ID: id, Open: visit.open}
	}
	return guest
}

// guestIn is a guest in a room, by the link their visit stands by, as a run
// that what they said there set going hears of them.
func (service *Service) guestIn(ctx context.Context, app *installed, link, guest string) *toldGuest {
	visit := guestVisit{link: link, guest: guest}
	if id := visit.ownLink(); id != "" {
		if own, stands := service.ownLinkBy(ctx, app, "id", id); stands {
			visit.open = own.open
		} else {
			visit.link = ""
		}
	}
	return visit.told()
}

// byAddress says the visit stands by the app being open by its address.
func (visit guestVisit) byAddress() bool { return visit.link == "" }

// beginVisit makes room for one more visit, keeps it and answers it.
func (service *Service) beginVisit(response http.ResponseWriter, request *http.Request, app *installed, visit guestVisit) {
	ctx, session := request.Context(), hookID()+hookID()
	// Each guest is one of their own, by their session, as a page plugin's (approoms.GuestName).
	visit.guest = approoms.GuestName(session)
	opened, err := func() (bool, error) {
		service.guestDoor.Lock()
		defer service.guestDoor.Unlock()
		fits, err := false, error(nil)
		switch own := visit.ownLink(); {
		case visit.byAddress():
			fits, err = service.roomForVisit(ctx, app.manifest.ID)
		case own != "":
			// Taken back since it was looked at, it begins none: the taking back holds guestDoor too.
			if _, stands := service.ownLinkBy(ctx, app, "id", own); !stands {
				return false, nil
			}
			fits, err = service.roomForOwn(ctx, app.manifest.ID, visit.link)
		default:
			fits, err = service.roomForGuest(ctx, visit.link)
		}
		if err != nil || !fits {
			return false, err
		}
		_, err = service.db.ExecContext(ctx, `INSERT INTO guest_sessions (token_hash, link_id, app_id, room, guest, expires_at, app_link, site) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			guestHash(session), visit.link, app.manifest.ID, visit.room, visit.guest, stamp(visit.ends), visit.ownLink(), visit.site)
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
	service.answerGuest(response, request, app, session, visit)
}

// guestCan is what a guest may do beside being in the room they came to, as
// the app's screen is told (context.can): open and join its other rooms, and
// make invite links.
type guestCan struct {
	Rooms  bool `json:"rooms"`
	Invite bool `json:"invite"`
}

// answerGuest answers a guest their visit: the session, the app's screen at
// an address of theirs, the room they came to, and what else they may do.
func (service *Service) answerGuest(response http.ResponseWriter, request *http.Request, app *installed, session string, visit guestVisit) {
	service.rooms.Seen.Saw(visit.guest, appNow())
	ctx, language := request.Context(), service.languageOf(request)
	files, open := visit.guest, service.opensByAddress(ctx, app)
	if visit.byAddress() {
		files = addressGuest
	}
	device, location, parts := app.manifest.frameDevice(), app.manifest.asksLocation(), service.guestsCan(ctx, app)
	if visit.site != "" {
		files, device, location = embeddedGuest, []string{}, false
		for name := range parts {
			parts[name] = parts[name] && !keptFromEmbedded(name)
		}
	}
	can := guestCan{Rooms: open && app.manifest.Realtime != nil, Invite: open && app.manifest.Realtime != nil}.with(parts)
	opened := map[string]any{"session": session, "name": app.manifest.NameIn(language), "room": visit.room,
		"ways":   service.waysAtFirst(request, app, files),
		"screen": service.screenAddress(app.manifest.Slug, files, app.manifest.Screen), "expires": visit.ends.UTC().Format(time.RFC3339),
		"device": device, "can": can, "location": location, "linksAt": service.handOnOrigin(request)}
	if visit.open != "" {
		opened["open"] = visit.open
	}
	if places := partOf(app.manifest.Guests).Places; len(places) > 0 {
		opened["places"] = places
	}
	// An app that takes what someone with no account writes says whose it is, around its screen (platform-web/src/guestHost.ts);
	// and its screen covers that with nothing.
	if app.guestsWrite() {
		opened["host"] = service.guestHostOf(ctx, language)
		opened["device"] = slices.DeleteFunc(device, func(each string) bool { return app.keptFromGuests(deviceKind + each) })
	}
	answer(response, opened)
}

// guestHost is who has an app open to people with no account, as they are
// told beside its screen: what the server is called, and whom its
// administrator says to ask.
type guestHost struct {
	Server      string `json:"server"`
	ContactName string `json:"contactName,omitempty"`
	Contact     string `json:"contact,omitempty"`
}

func (service *Service) guestHostOf(ctx context.Context, language string) guestHost {
	host := guestHost{}
	if service.checks.ServerName != nil {
		if name, _, err := service.checks.ServerName(ctx, language); err == nil {
			host.Server = oneLine(name)
		}
	}
	// dropped reads: unread, no one is named
	host.ContactName, _ = service.platformSetting(ctx, settingContactName)
	host.Contact, _ = service.platformSetting(ctx, settingContact)
	return host
}

// roomForVisit makes room for one more visit by an app's address, where the
// app holds its share or the server its most: the guests longest away from
// their rooms give their places up, the app's own or, on a full server, the
// app's with the most. The caller holds guestDoor.
func (service *Service) roomForVisit(ctx context.Context, appID string) (bool, error) {
	now, ofApp, all := stamp(appNow()), 0, 0
	if err := service.db.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE app_id = ?), count(*) FROM guest_sessions WHERE link_id = '' AND expires_at > ?`,
		appID, now).Scan(&ofApp, &all); err != nil {
		return false, err
	}
	if over := ofApp - approoms.AddressVisitsPerApp + 1; over > 0 {
		left, err := service.letVisitsGo(ctx, appID, "", over+approoms.AddressVisitsFreed)
		return left <= approoms.AddressVisitsFreed, err
	}
	over := all - approoms.AddressVisitsMost + 1
	if over <= 0 {
		return true, nil
	}
	fullest, err := texts(service.db.QueryContext(ctx, `SELECT app_id FROM guest_sessions WHERE link_id = '' AND expires_at > ? GROUP BY app_id ORDER BY count(*) DESC`, now))
	if err != nil {
		return false, err
	}
	left := over + approoms.AddressVisitsFreed
	for _, each := range fullest {
		if left, err = service.letVisitsGo(ctx, each, "", left); err != nil || left <= approoms.AddressVisitsFreed {
			return err == nil, err
		}
	}
	return false, nil
}

// linkMakerStands says whether whoever made an invite link still lets guests
// in by it: a person who may use the app, or a guest whose own visit stands,
// in an app open by its address.
func (service *Service) linkMakerStands(ctx context.Context, app *installed, maker string) bool {
	if !strings.HasPrefix(maker, "guest:") {
		may, err := service.mayStay(ctx, app, maker)
		return err == nil && may
	}
	if !service.opensByAddress(ctx, app) {
		return false
	}
	link, site := "", ""
	err := service.db.QueryRowContext(ctx, `SELECT link_id, site FROM guest_sessions WHERE guest = ? AND app_id = ? AND expires_at > ?`,
		maker, app.manifest.ID, stamp(appNow())).Scan(&link, &site)
	// A visit stands by a person's link or the app's alone, never by a guest's (visitBy), so this asks once more at most.
	return err == nil && (link == "" || service.visitStands(ctx, app, link)) && service.siteStands(ctx, app, site)
}

// roomForOwn makes room for one more visit by a link of the app's own, where
// the link holds its share, the app its own or the server its most: the guests
// longest away give their places up, the link's, the app's or, on a full
// server, the app's with the most. Such visits have a number of their own: one
// lasts as long as its link, which may be a year, and pushes out no one who
// came by an invite link or by an address. The caller holds guestDoor.
func (service *Service) roomForOwn(ctx context.Context, appID, link string) (bool, error) {
	now, ofLink, ofApp, all := stamp(appNow()), 0, 0, 0
	if err := service.db.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE app_id = ? AND link_id = ?), count(*) FILTER (WHERE app_id = ?), count(*)
		FROM guest_sessions WHERE app_link <> '' AND expires_at > ?`, appID, link, appID, now).Scan(&ofLink, &ofApp, &all); err != nil {
		return false, err
	}
	if over := ofLink - approoms.OwnLinkVisitsPerLink + 1; over > 0 {
		left, err := service.letVisitsGo(ctx, appID, link, over)
		return left == 0, err
	}
	over, from := ofApp-approoms.OwnLinkVisitsPerApp+1, []string{appID}
	if over <= 0 {
		if over = all - approoms.OwnLinkVisitsMost + 1; over <= 0 {
			return true, nil
		}
		fullest, err := texts(service.db.QueryContext(ctx, `SELECT app_id FROM guest_sessions WHERE app_link <> '' AND expires_at > ? GROUP BY app_id ORDER BY count(*) DESC`, now))
		if err != nil {
			return false, err
		}
		from = fullest
	}
	// More go than are to, as each look reads every such visit of the app.
	left := over + approoms.AddressVisitsFreed
	for _, each := range from {
		guests, err := texts(service.db.QueryContext(ctx, `SELECT guest FROM guest_sessions WHERE app_id = ? AND app_link <> '' AND expires_at > ? ORDER BY rowid`, each, now))
		if err != nil {
			return false, err
		}
		for _, guest := range service.rooms.Seen.LetGo(guests, left) {
			if _, err := service.db.ExecContext(ctx, `DELETE FROM guest_sessions WHERE guest = ? AND app_id = ?`, guest, each); err != nil {
				return false, err
			}
			left--
		}
		if left <= approoms.AddressVisitsFreed {
			return true, nil
		}
	}
	return false, nil
}

// keepToLinks ends the visits by an app's address, with the links their
// guests made and their places in rooms, once it isn't open by it any more.
func (service *Service) keepToLinks(ctx context.Context, app *installed) {
	if len(partOf(app.manifest.Guests).Actions) == 0 {
		// Nothing is left for whoever came by a link of the app's own.
		// dropped write: a visit left is refused as its link lets no one in (ownLinkStands)
		_, _ = service.records().ExecContext(context.WithoutCancel(ctx), `DELETE FROM guest_sessions WHERE app_id = ? AND app_link <> ''`, app.manifest.ID)
		service.rooms.Close(func(grant approoms.Grant) bool {
			return grant.App == app.manifest.ID && strings.HasPrefix(grant.GuestLink, ownLink)
		})
	}
	if service.opensByAddress(ctx, app) {
		service.keepToSites(ctx, app)
		return
	}
	ctx = context.WithoutCancel(ctx)
	// dropped writes: a visit left is refused while the app isn't open by its address (guestSession), and so is a link (linkMakerStands)
	_, _ = service.records().ExecContext(ctx, `DELETE FROM guest_sessions WHERE app_id = ? AND link_id = ''`, app.manifest.ID)
	_, _ = service.records().ExecContext(ctx, `DELETE FROM guest_links WHERE app_id = ? AND made_by LIKE 'guest:%'`, app.manifest.ID)
	service.rooms.Close(func(grant approoms.Grant) bool { return grant.App == app.manifest.ID && grant.ByAddress() })
}

// texts reads a query's one column of text.
func texts(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
	Close() error
}, err error) ([]string, error) {
	if err != nil {
		return nil, err
	}
	found := []string{}
	for rows.Next() {
		each := ""
		if err := rows.Scan(&each); err != nil {
			_ = rows.Close()
			return nil, err
		}
		found = append(found, each)
	}
	return found, errors.Join(rows.Err(), rows.Close())
}
