package platform

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"slices"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/approoms"
)

// Who lets strangers in. An app takes guests only while the server's
// administrator lets it — in Server admin › Apps, in the review as they
// install it, on the app's own page where a link was asked for, or from a
// member's request in their inbox — and while the server's switch doesn't
// block guest links for every app. Each of these is the administrator's own
// press on a screen of Leafen's: a member, an agent's key, an API key and an
// app acting as someone are refused, whatever they were given else, and an
// install made by a key leaves guests off. The app's own screen may only ask
// for a link (platform-web/src/guestAsk.ts); what allows it is drawn by the
// page around it.

// guestsOn says whether an app takes guests now: the administrator lets it,
// and the server's switch doesn't block every app's. One that can't be read
// takes none.
func (service *Service) guestsOn(ctx context.Context, app *installed) bool {
	return app.manifest.Guests != nil && service.guestsLet(ctx, app.manifest.ID).Links && !service.guestsBlocked(ctx)
}

// guestsAllowed is how the administrator lets an app take guests, one said
// apart from the other: by its people's invite links, and by the app's own
// address too, for a version that takes them so (opensByAddress).
type guestsAllowed struct {
	Links, Address bool
	// whose is whom the app was given to as the administrator opened its
	// address (audience.mark), 0 where they didn't.
	whose int64
}

// letGuestsIn is what the administrator lets as they say it now, of an app
// given to some people or to everyone.
func letGuestsIn(links, address bool, to audience) guestsAllowed {
	let := guestsAllowed{Links: links, Address: links && address}
	if let.Address {
		let.whose = to.mark()
	}
	return let
}

// opensTo says the app's address is open while the app is given to those named:
// to everyone, once the administrator opened it; and to some of the server's
// people alone, only where they opened it with the app given to those very ones,
// or to them and others who are gone since (keepAudience). An app kept to some
// is so closed outside until they say it is open all the same.
func (let guestsAllowed) opensTo(to audience) bool {
	return let.Links && let.Address && (!to.narrowed() || let.whose == to.mark())
}

// shutSince says the administrator opened the app's address and it is shut now
// for whom the app is given to since: they are told so where they open it again.
func (let guestsAllowed) shutSince(to audience) bool {
	return let.Links && let.Address && !let.opensTo(to)
}

// everyoneMark is the mark of an app given to every account of the server.
const everyoneMark = 1

// mark is a number for whom an app is given to, another for any others.
func (to audience) mark() int64 {
	if !to.narrowed() {
		return everyoneMark
	}
	sum := sha256.Sum256([]byte(to.kept()))
	return int64(binary.BigEndian.Uint32(sum[:4])) + everyoneMark + 1
}

// guestsLet is how the administrator lets an app take guests, the app's own
// setting: the server's switch leaves it as it is.
func (service *Service) guestsLet(ctx context.Context, appID string) guestsAllowed {
	let := guestsAllowed{}
	_ = service.records().QueryRowContext(ctx, `SELECT enabled, by_address FROM guest_policy WHERE app_id = ?`, appID).Scan(&let.Links, &let.whose)
	let.Address = let.whose != 0
	return let
}

// guestsIn says why an app takes no one without an account now, "" where it
// does (door.ready), and guestsByAddress why no one comes by its address.
func guestsIn(ctx context.Context, service *Service, app *installed) string {
	if service.guestsOn(ctx, app) {
		return ""
	}
	return reasonNotApproved
}

func guestsByAddress(ctx context.Context, service *Service, app *installed) string {
	if service.opensByAddress(ctx, app) {
		return ""
	}
	return reasonNotApproved
}

// guestsBlocked says whether the server's switch blocks the guest links of
// every app; unread, it does.
func (service *Service) guestsBlocked(ctx context.Context) bool {
	blocked := false
	err := service.records().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM guests_blocked)`).Scan(&blocked)
	return err != nil || blocked
}

// administratorPresses is the server's administrator at a screen of theirs:
// who alone may let people with no account in. No key does, one whose person
// said yes among them, nor an app acting as them.
func (service *Service) administratorPresses(response http.ResponseWriter, request *http.Request) (account.Identity, bool) {
	identity, ok := service.administrator(response, request)
	if ok && !pressed(identity) {
		refuse(response, http.StatusForbidden, guestsPersonOnly, guestsPersonOnlySaid)
		return identity, false
	}
	return identity, ok
}

// pressed says a request comes from a person signed in on a screen, not by a
// key or an app password, nor by an app acting as them.
func pressed(identity account.Identity) bool {
	return identity.SessionID != "" && identity.App.ID == ""
}

const (
	guestsPersonOnly     = "guests_person_only"
	guestsPersonOnlySaid = "Only the server's administrator, pressing it on a Leafen screen, lets an app take guests: a key or an app doesn't."
	guestsBlockedCode    = "guests_blocked"
	guestsBlockedSaid    = "The server's administrator keeps people without an account out of every app."
)

// executor runs a statement: platform.db, or a transaction on it.
type executor interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// keepGuests writes how an app takes guests, as the administrator says
// (letGuestsIn). One open by its address takes them by links too, and one that
// takes none forgets its address was open: links let again are links alone, as
// a press that speaks of links says no more.
func keepGuests(ctx context.Context, db executor, appID string, let guestsAllowed, by string) error {
	if !let.Links {
		let.whose = 0
	}
	_, err := db.ExecContext(ctx, `INSERT INTO guest_policy (app_id, enabled, by_address, set_by, set_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (app_id) DO UPDATE SET enabled = excluded.enabled, by_address = excluded.by_address, set_by = excluded.set_by, set_at = excluded.set_at`,
		appID, let.Links, let.whose, by, stamp(appNow()))
	return err
}

// guestsChanged carries out what the administrator said of an app's guests,
// once it is kept: off, its guests' visits end; on, those who asked for it
// hear so — once the server doesn't block every app's (adminGuestBlock).
func (service *Service) guestsChanged(ctx context.Context, app *installed, let guestsAllowed, by string) {
	ctx = context.WithoutCancel(ctx)
	if let.Links && service.guestsOn(ctx, app) {
		service.answerAsks(ctx, app, "", guestsAskAllowed, by)
		service.doorsAnswered(ctx, app, by)
	}
	if !let.Links {
		// dropped write: a session left is refused while guests are off (visitStands), and the rooms end below
		_ = service.endGuestSessions(ctx, app.manifest.ID, "")
		service.rooms.Close(func(grant approoms.Grant) bool { return grant.App == app.manifest.ID && grant.Guest() })
	}
	service.keepToLinks(ctx, app)
	service.appsChanged()
}

// appsChanged tells everyone's open screens that how the apps stand changed,
// and the pages around the apps' to look at what those reach (screen_ways.go).
func (service *Service) appsChanged() {
	service.waysMoved.all()
	if changed := service.checks.Apps.Changed; changed != nil {
		changed()
	}
}

// letGuests lets an app take guests, or not, as the administrator says.
func (service *Service) letGuests(ctx context.Context, app *installed, let guestsAllowed, by string) error {
	before := service.guestsLet(ctx, app.manifest.ID).said(app.audience)
	if err := keepGuests(ctx, service.records(), app.manifest.ID, let, by); err != nil {
		return err
	}
	service.notedGuests(ctx, by, before, app)
	service.guestsChanged(ctx, app, let, by)
	return nil
}

// adminGuests lets an app take guests or not: {"app", "enabled", "address"},
// address for anyone with the app's address too, left as it is where it isn't
// said. Off ends every guest's visit, and without address those of the guests
// who came by it. While the server blocks guest links the app keeps what is
// set here, for when it blocks them no more.
func (service *Service) adminGuests(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorPresses(response, request)
	if !ok {
		return
	}
	asked := struct {
		App     string `json:"app"`
		Enabled bool   `json:"enabled"`
		Address *bool  `json:"address"`
	}{}
	if err := readJSON(request, &asked); err != nil {
		refuse(response, http.StatusBadRequest, "guests_invalid", `This takes {"app": "app:<slug>", "enabled": true, "address": false}.`)
		return
	}
	slug, ok := appSlug(asked.App)
	app, held := service.app(slug)
	if !ok || !held || app.whole.Guests == nil {
		refuse(response, http.StatusNotFound, "app_not_found", "No such installed app that takes guests.")
		return
	}
	let := service.guestsLet(request.Context(), app.manifest.ID)
	let.Links = asked.Enabled
	if asked.Address != nil {
		if *asked.Address && !app.whole.Guests.ByAddress {
			refuse(response, http.StatusConflict, "guests_only_links", "This version of the app takes guests only by invite links.")
			return
		}
		let = letGuestsIn(asked.Enabled, *asked.Address, app.audience)
	}
	// What they may do is said beside the choice: letting them in opens it to them.
	if opened, err := service.openGuestParts(request.Context(), app, let, identity.UserID); err != nil {
		refuse(response, http.StatusInternalServerError, "guests_unsaved", "It wasn't saved.")
		return
	} else if opened != nil {
		service.notedGuestParts(request.Context(), identity.UserID, app, opened)
		app = opened
	}
	if err := service.letGuests(request.Context(), app, let, identity.UserID); err != nil {
		refuse(response, http.StatusInternalServerError, "guests_unsaved", "It wasn't saved.")
		return
	}
	answer(response, map[string]any{"ok": true, "guests": asked.Enabled, "address": let.opensTo(app.audience)})
}

// letGuestsHere lets an app take guests by links, from the app's own page
// where the administrator asked for one while they were off: POST
// /a/<slug>/_/guests/let. The page then makes the link they asked for.
func (service *Service) letGuestsHere(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorPresses(response, request)
	if !ok {
		return
	}
	app, _, ok := service.openApp(response, request)
	if !ok {
		return
	}
	switch {
	case app.manifest.Guests == nil:
		refuse(response, http.StatusNotFound, "app_not_found", "The app takes no guests.")
	case service.guestsBlocked(request.Context()):
		refuse(response, http.StatusForbidden, guestsBlockedCode, guestsBlockedSaid)
	default:
		if err := service.letGuests(request.Context(), app, service.linksToo(request.Context(), app), identity.UserID); err != nil {
			refuse(response, http.StatusInternalServerError, "guests_unsaved", "It wasn't saved.")
			return
		}
		answer(response, map[string]any{"ok": true, "guests": true})
	}
}

// linksToo is an app let take guests by links, open by its address where it was.
func (service *Service) linksToo(ctx context.Context, app *installed) guestsAllowed {
	let := service.guestsLet(ctx, app.manifest.ID)
	let.Links = true
	return let
}

// guestParts are the parts of an app its version gives people with no account
// something to do by, that stand shut and that letting them in opens: the
// administrator reads what those are beside the choice. What they said to keep
// off stays so, for its own press: but for the app's address, where that is
// the very choice.
func (app *installed) guestParts(let guestsAllowed) []string {
	if !let.Links {
		return nil
	}
	asks := asksOf(app.whole)
	return slices.DeleteFunc(append([]string{"guests"}, guestDoorNames...), func(name string) bool {
		kept := name != "guests" && slices.Contains(app.opened.closed, name) && !(name == guestsAddress && let.Address)
		return kept || !hasPart(asks, name) || app.opened.opens(asks, name)
	})
}

// openGuestParts opens those to an app as the administrator lets them in, nil
// where nothing of it was shut.
func (service *Service) openGuestParts(ctx context.Context, app *installed, let guestsAllowed, by string) (*installed, error) {
	if len(app.guestParts(let)) == 0 {
		return nil, nil
	}
	service.installing.Lock()
	defer service.installing.Unlock()
	return service.change(app.manifest.Slug, func(now *installed) (*installed, error) {
		if now == nil || now.digest != app.digest {
			return nil, errOtherwise
		}
		changed, err := now.withDoors(true, now.guestParts(let)...)
		if err != nil {
			return nil, err
		}
		return changed, keepOpened(ctx, service.db, now.whole.ID, changed.opened, by)
	})
}

// adminGuestBlock blocks the guest links of every app on the server, or no
// more: {"blocked": true}. Blocking ends every guest's visit now and has no
// link open; each app's own setting stays, for when it blocks them no more.
func (service *Service) adminGuestBlock(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorPresses(response, request)
	if !ok {
		return
	}
	asked := struct {
		Blocked *bool `json:"blocked"`
	}{}
	if err := readJSON(request, &asked); err != nil || asked.Blocked == nil {
		refuse(response, http.StatusBadRequest, "guests_invalid", `This takes {"blocked": true} or {"blocked": false}.`)
		return
	}
	ctx := request.Context()
	statement, values := `DELETE FROM guests_blocked`, []any{}
	if *asked.Blocked {
		statement = `INSERT INTO guests_blocked (id, set_by, set_at) VALUES (1, ?, ?) ON CONFLICT DO NOTHING`
		values = []any{identity.UserID, stamp(appNow())}
	}
	was := service.guestsBlocked(ctx)
	if _, err := service.records().ExecContext(ctx, statement, values...); err != nil {
		refuse(response, http.StatusInternalServerError, "guests_unsaved", "It wasn't saved.")
		return
	}
	service.turned(ctx, identity.UserID, account.Administered{What: account.AppsGuestsBlocked, From: onOff(was), To: onOff(*asked.Blocked)})
	if *asked.Blocked {
		// dropped writes: a session left is refused while guests are blocked (visitStands), as is a guest's link, and the rooms end below
		_, _ = service.records().ExecContext(context.WithoutCancel(ctx), `DELETE FROM guest_sessions`)
		_, _ = service.records().ExecContext(context.WithoutCancel(ctx), `DELETE FROM guest_links WHERE made_by LIKE 'guest:%'`)
		service.rooms.Close(func(grant approoms.Grant) bool { return grant.Guest() })
	} else {
		// An app let take guests meanwhile takes them from now on: who asked for it hears so.
		for _, app := range service.installedApps() {
			if service.guestsOn(ctx, app) {
				service.answerAsks(context.WithoutCancel(ctx), app, "", guestsAskAllowed, identity.UserID)
			}
		}
		service.ServerSet(context.WithoutCancel(ctx), identity.UserID)
	}
	service.appsChanged()
	answer(response, map[string]any{"ok": true, "blocked": *asked.Blocked})
}

// refuseGuestLink says why an app makes no guest link now, and what the
// person who asked may do of it, which their page then offers them: "let"
// lets it here, as the administrator; "ask" asks the administrators, "asked"
// once they did, and "declined" where they were told no lately. Blocked for the whole server, "unblock" tells the
// administrator it is theirs to undo.
func (service *Service) refuseGuestLink(response http.ResponseWriter, request *http.Request, app *installed, identity account.Identity) {
	ctx := request.Context()
	if app.manifest.Guests == nil {
		refuse(response, http.StatusForbidden, "guests_off", "The app takes no guests.")
		return
	}
	administrator := false
	if service.checks.Administrator != nil {
		// dropped read: unread, they are offered to ask the administrators
		administrator, _ = service.checks.Administrator(ctx, identity.UserID)
	}
	body := refusalBody("guests_off", "The administrator hasn't allowed invite links in this app.")
	switch {
	case service.guestsBlocked(ctx):
		body = refusalBody(guestsBlockedCode, guestsBlockedSaid)
		if administrator {
			body["may"] = "unblock"
		}
	case administrator:
		body["may"] = "let"
		// dropped read: unread, the window says nothing of who is asked again; each hears it on their own page of the app
		if people := service.countsAgain(ctx).byGuests(app); people > 0 {
			body["asksAgain"] = people
		}
	default:
		body["may"] = service.mayAsk(ctx, app, "", identity.UserID)
	}
	response.Header().Set("Content-Type", "application/json")
	response.Header().Set("Cache-Control", "no-store")
	response.WriteHeader(http.StatusForbidden)
	_ = json.NewEncoder(response).Encode(body)
}
