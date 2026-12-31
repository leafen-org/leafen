package platform

import (
	"context"
	"net/http"
	"strings"
)

// Why a part of an app doesn't work for someone with no account. What their
// screen is told of (can) and what the page around it says as they press
// something drawn dimmed (explain) go by the one answer here, read as they
// press: their page's own list is from when their visit began, and what the
// administrator turned on or off since isn't in it.

// The names a screen's can has beside the manifest's parts (guestCan).
const (
	canRooms  = "rooms"
	canInvite = "invite"
)

// What a guest's page is told of a part beside the names of refusals.go: that
// something here keeps it closed, and not what, which is the server's own; and
// that the invite link they came by is to its one room.
const (
	whyClosed   = "closed"
	whyLinkRoom = "link_room"
	// whyEmbedded: it works for no one on another website's page (embed_sites.go).
	whyEmbedded = "embedded"
)

// toldToGuests says whether a part is one a guest's screen is told of: what it
// does itself, and what its guest may have done. Any other is for people with
// an account, whether or not the app has it.
func toldToGuests(name string) bool {
	return strings.HasPrefix(name, "guests") || strings.HasPrefix(name, "realtime") || strings.HasPrefix(name, deviceKind) || name == "network.outside" || name == "network.direct"
}

// guestsCan are the parts a guest's screen is told of, and whether each works for them.
func (service *Service) guestsCan(ctx context.Context, app *installed) map[string]bool {
	can := service.canOf(ctx, app)
	for name, open := range can {
		switch {
		case !toldToGuests(name):
			delete(can, name)
		case open && app.keptFromGuests(name):
			can[name] = false
		}
	}
	return can
}

// keptFromGuests says a part a guest's screen is told of works for people with
// an account alone: the whole screen, in an app that takes what a guest writes,
// as nothing covers whose it is there (guestHost).
func (app *installed) keptFromGuests(name string) bool {
	return name == deviceKind+deviceFullscreen && app.guestsWrite()
}

// guestsWrite says the app has actions for people with no account, so takes what they write.
func (app *installed) guestsWrite() bool { return len(partOf(app.whole.Guests).Actions) > 0 }

// whyNotGuests is why a part of an app, or one of what can says beside those,
// doesn't work for a guest now, "" where it does.
func (service *Service) whyNotGuests(ctx context.Context, app *installed, visit guestVisit, name string) string {
	if name == canRooms || name == canInvite {
		if why := service.whyNotGuests(ctx, app, visit, "realtime"); why != "" || service.opensByAddress(ctx, app) {
			return why
		}
		if name == canRooms && visit.room != "" {
			return whyLinkRoom
		}
		return reasonGuests
	}
	if _, known := partCalled(name); !known {
		return reasonNotHere
	}
	if !toldToGuests(name) {
		return reasonGuests
	}
	why, _ := service.whyShut(ctx, app, name)
	switch why {
	case "":
		if app.keptFromGuests(name) {
			return reasonGuests
		}
		if visit.site != "" && keptFromEmbedded(name) {
			return whyEmbedded
		}
		return ""
	case reasonNotHere, reasonNotDeclared, whyByUpload:
		return why
	}
	return whyClosed
}

// explainToGuest answers a guest's page why a part doesn't work for them: GET
// /a/<slug>/_/guest/explain?part=network.outside.
func (service *Service) explainToGuest(response http.ResponseWriter, request *http.Request) {
	app, visit, ok := service.guestHere(response, request)
	if !ok {
		return
	}
	part := request.URL.Query().Get("part")
	answer(response, explained{Part: part, Why: service.whyNotGuests(request.Context(), app, visit, part)})
}
