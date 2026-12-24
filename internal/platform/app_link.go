package platform

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appengine"
)

// Addresses into an app: leafen_link makes the one of a place in it for its
// people (go and link in the screen module make the same), and
// leafen_guest_link one that also lets in someone with no account, for a
// time. A place is the app's own words for where to look (open, up to 200
// bytes), and nothing is changed by opening it alone.

// placeAsked is what a worker sends leafen_link, and placeMade its answer.
type placeAsked struct {
	Open string `json:"open"`
}

type placeMade struct {
	URL string `json:"url"`
}

func readPlace(payload []byte) (placeAsked, error) {
	asked := placeAsked{}
	if json.Unmarshal(payload, &asked) != nil {
		return asked, saysNo(reasonRequest, `leafen_link takes {"open": "…"}`)
	}
	if len(asked.Open) > maxNoticeOpen {
		return asked, saysNo(reasonSize, "open is at most %d bytes", maxNoticeOpen)
	}
	return asked, nil
}

// linker is the host function leafen_link for an app: an address its people
// open it by, wherever they read it — so one only they can come in by, as
// every address of the app's, which says nothing of what is there to anyone
// else.
func (service *Service) linker(app *installed) appengine.HostFunc {
	return func(_ context.Context, payload []byte) ([]byte, error) {
		asked, err := readPlace(payload)
		if err != nil {
			return nil, err
		}
		origin := service.linkOrigin()
		if origin == "" {
			return nil, saysNo(reasonNotSet, "This server has no address people elsewhere open it at.")
		}
		return json.Marshal(placeMade{URL: origin + appLink(app.manifest.Slug, asked.Open)})
	}
}

// placeAddress answers the address of a place in an app for its screen's
// person to hand on, as others reach the server: {"open": "…"}.
func (service *Service) placeAddress(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.openApp(response, request)
	if !ok {
		return
	}
	asked := placeAsked{}
	if err := readJSON(request, &asked); err != nil {
		refuse(response, http.StatusBadRequest, reasonRequest, `The address of a place in an app takes {"open": "…"}.`)
		return
	}
	if len(asked.Open) > maxNoticeOpen {
		refuse(response, http.StatusBadRequest, reasonSize, "A place in an app is at most 200 bytes of text.")
		return
	}
	origin := service.handOnOrigin(request)
	if origin == "" {
		service.refuseHandOn(response, request, identity.UserID)
		return
	}
	answer(response, placeMade{URL: origin + appLink(app.manifest.Slug, asked.Open)})
}

// handOnOrigin is the address a link made with a request opens the server at
// for others (account.Checks.HandOnOrigin), "" where no one else opens it.
func (service *Service) handOnOrigin(request *http.Request) string {
	if service.checks.HandOnOrigin == nil {
		return ""
	}
	return strings.TrimRight(service.checks.HandOnOrigin(request), "/")
}

// refuseHandOn answers that a link would open nothing for whoever it is sent
// to: this server opens on its own computer alone. An administrator is told
// where outside access is turned on; userID is "" for someone with no account.
func (service *Service) refuseHandOn(response http.ResponseWriter, request *http.Request, userID string) {
	body := refusalBody(reasonNotSet, "This server opens only on the computer it runs on: a link to it opens nothing for anyone else.")
	body["onlyHere"] = true
	if userID != "" && service.checks.Administrator != nil {
		// dropped read: unread, they are told to ask the administrators
		if administrator, _ := service.checks.Administrator(request.Context(), userID); administrator {
			body["at"] = "/server/tunnel"
		}
	}
	refuseAs(response, &account.AppRefusal{Status: http.StatusConflict, Body: body})
}

// guestLinksAVisit is how many links someone with no account has made in one visit.
const guestLinksAVisit = 10

// guestLinkAsked is what a worker sends leafen_guest_link: where the link
// opens the app and for how many days it stands, or one to take back.
type guestLinkAsked struct {
	Open string `json:"open"`
	Days int    `json:"days"`
	ID   string `json:"id"`
	Drop bool   `json:"drop"`
}

// guestLinkMade is its answer; one taken back answers {}.
type guestLinkMade struct {
	ID      string `json:"id,omitempty"`
	URL     string `json:"url,omitempty"`
	Expires string `json:"expires,omitempty"`
}

func readGuestLink(payload []byte) (guestLinkAsked, error) {
	asked := guestLinkAsked{}
	made := json.Unmarshal(payload, &asked) == nil
	switch {
	case !made, asked.Drop != (asked.ID != ""), asked.Drop && (asked.Open != "" || asked.Days != 0):
		return asked, saysNo(reasonRequest, `leafen_guest_link takes {"open", "days"}, or {"id", "drop": true}`)
	case asked.Drop:
	case asked.Days < 1 || asked.Days > linkDaysMost:
		return asked, saysNo(reasonRequest, "a link says for how many days it stands: days, 1–%d", linkDaysMost)
	case len(asked.Open) > maxNoticeOpen:
		return asked, saysNo(reasonSize, "open is at most %d bytes", maxNoticeOpen)
	}
	return asked, nil
}
