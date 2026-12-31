package platform

import (
	"net/http"
	"strings"

	"leafen.org/leafen/internal/approoms"
	"leafen.org/leafen/internal/outbound"
)

// What a guest reaches of an app's rooms. One who came by an invite link has
// its room; and in an app open by its address, every guest joins and opens
// rooms by their names, reads the list of open ones and makes links to a room
// they are in. A name is all it takes to come in, so a guest's try at one says
// nothing by itself: their ticket is given without a look at the room, and
// one the room doesn't take them by is answered alike whatever stood in the
// way (approoms' guest_rooms.go has how many names they try, and how many
// rooms they open).

const (
	// guestLinksEach is how many links one guest has standing at a time.
	guestLinksEach = 10
	// roomListsPerMinute is how often one guest reads the list of open rooms.
	roomListsPerMinute = 60
	guestRoomSaid      = "This room can't take you now."
)

// guestReads counts the guests' reading of the lists of open rooms.
var guestReads = outbound.NewGate()

// countedGuest is whom a guest's limits count them with (approoms.Counted):
// where they come from, by the server's one rule for anyone (publicCaller).
// Behind an address that hides who is behind it, the people there with the
// same browser and language would count as one, so only the place's own, larger
// number counts them.
func (service *Service) countedGuest(request *http.Request) []approoms.Counted {
	caller := service.publicCaller(request)
	place := approoms.Counted{Key: caller.Place, Times: caller.PlaceTimes}
	switch {
	case caller.Place == "":
		return []approoms.Counted{{Key: caller.Own, Times: 1}}
	case caller.Hidden:
		return []approoms.Counted{place}
	}
	return []approoms.Counted{{Key: caller.Own, Times: 1}, place}
}

// guestHere is the guest a request comes from, with their app; it answers the
// refusal itself otherwise.
func (service *Service) guestHere(response http.ResponseWriter, request *http.Request) (*installed, guestVisit, bool) {
	if app, held := service.app(request.PathValue("slug")); held {
		if visit, stands := service.guestSession(request, app); stands {
			service.rooms.Seen.Saw(visit.guest, appNow())
			return app, visit, true
		}
	}
	refuse(response, http.StatusUnauthorized, "guest_session_over", "The guest's time ran out, or the link was revoked.")
	return nil, guestVisit{}, false
}

// guestRoom answers a guest a ticket to a room: POST /a/<slug>/_/guest/room
// {"room", "again"}. Without a room it is the one they came to; again is the
// ticket they came in by before their connection dropped.
func (service *Service) guestRoom(response http.ResponseWriter, request *http.Request) {
	app, visit, ok := service.guestHere(response, request)
	if !ok {
		return
	}
	asked := roomAsked(request)
	if asked.Room == "" {
		asked.Room = visit.room
	}
	grant := approoms.Grant{App: app.manifest.ID, Room: asked.Room, GuestLink: visit.link, Site: visit.site, SessionEnds: visit.ends, Again: asked.Again,
		Strange: visit.byAddress() || visit.ownLink() != "",
		Sender:  approoms.Sender{Guest: strings.TrimPrefix(visit.guest, "guest:")}, Counted: service.countedGuest(request)}
	// One only a pass opens is by the pass their action was answered.
	if approoms.Passed(asked.Room) {
		service.passedTicket(response, request, app, grant, asked)
		return
	}
	// The link's own room is open to them by the link; any other by the app's address.
	if visit.byAddress() || asked.Room != visit.room {
		if !service.opensByAddress(request.Context(), app) {
			refuse(response, http.StatusForbidden, "guest_refused", "A guest reaches only the link's room.")
			return
		}
		if !roomPattern.MatchString(asked.Room) {
			refuse(response, http.StatusNotFound, "room_not_found", "The app has no such room.")
			return
		}
		// A name they were given — their link's, or one the list has — is no
		// try at one, so many who guess where a server can't tell people apart
		// keep no one out of the rooms the list has.
		given := asked.Room == visit.room || service.rooms.Listed(approoms.Name(app.manifest.ID, "", asked.Room))
		if !given && !service.guestNames.Ask(visit.guest, grant.Counted, app.manifest.ID+"\x00"+asked.Room, appNow()) {
			response.Header().Set("Retry-After", "60")
			refuse(response, http.StatusTooManyRequests, "room_limited", "Too many rooms tried; wait a minute.")
			return
		}
		grant.Open = true
	}
	service.issueRoom(response, request, app, grant)
}

// guestRooms answers a guest the app's open rooms: GET /a/<slug>/_/guest/rooms.
func (service *Service) guestRooms(response http.ResponseWriter, request *http.Request) {
	app, visit, ok := service.guestHere(response, request)
	if !ok {
		return
	}
	if !service.opensByAddress(request.Context(), app) {
		refuse(response, http.StatusForbidden, "guest_refused", "A guest reaches only the link's room.")
		return
	}
	release, refused := guestReads.Admit("rooms", visit.guest, outbound.GateLimits{PerMinute: roomListsPerMinute, Concurrent: 1 << 20}, appNow(), new(uint64))
	if refused != 0 {
		response.Header().Set("Retry-After", "60")
		refuse(response, http.StatusTooManyRequests, "room_limited", "The list was read too often; wait a minute.")
		return
	}
	defer release()
	answer(response, map[string]any{"rooms": service.rooms.ListOf(app.manifest.ID, "", app.manifest.roomLimits(), true)})
}

// guestMakesLink makes an invite link for a guest, to a room they are in:
// POST /a/<slug>/_/guest/links {"room", "minutes"}. It lasts no longer than
// their visit, and lets people in only while that stands (linkMakerStands).
func (service *Service) guestMakesLink(response http.ResponseWriter, request *http.Request) {
	app, visit, ok := service.guestHere(response, request)
	if !ok {
		return
	}
	ctx := request.Context()
	if !service.opensByAddress(ctx, app) {
		refuse(response, http.StatusForbidden, "guest_refused", "A guest reaches only the link's room.")
		return
	}
	room, minutes, ok := inviteAsked(response, request)
	if !ok {
		return
	}
	if !service.rooms.Inside(approoms.Name(app.manifest.ID, "", room), approoms.Sender{Guest: strings.TrimPrefix(visit.guest, "guest:")}) {
		refuse(response, http.StatusForbidden, "guest_not_here", "A guest makes a link only to a room they are in.")
		return
	}
	if service.handOnOrigin(request) == "" {
		service.refuseHandOn(response, request, "")
		return
	}
	standing := 0
	if err := service.db.QueryRowContext(ctx, `SELECT count(*) FROM guest_links WHERE app_id = ? AND made_by = ? AND revoked_at = '' AND expires_at > ?`,
		app.manifest.ID, visit.guest, stamp(appNow())).Scan(&standing); err != nil {
		refuse(response, http.StatusInternalServerError, "guest_failed", "The link wasn't made.")
		return
	}
	if standing >= guestLinksEach {
		refuse(response, http.StatusConflict, "guest_links_full", "A guest has at most 10 links at a time.")
		return
	}
	expires := appNow().Add(minutes)
	if visit.ends.Before(expires) {
		expires = visit.ends
	}
	service.keepLink(response, request, app, room, visit.guest, expires)
}
