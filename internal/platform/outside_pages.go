package platform

import (
	"context"
	"net/http"
	"net/url"
	"slices"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/outbound"
)

// Pages outside Leafen a screen opens in a new tab (openOutside; the
// manifest's network.outside), as its person presses for one: the page around
// the screen asks here first, and opens the address this answers. It is held
// to what every way out is — the switch that shuts them, the organization's
// data rules — and kept in the app's record of what went outside, as an
// address may carry what the app knows.

func (service *Service) outsidePageRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST "+Prefix+"{slug}/_/outside", service.openOutsidePage)
	mux.HandleFunc("POST "+Prefix+"{slug}/_/guest/outside", service.guestOpensPage)
	mux.HandleFunc("GET "+Prefix+"{slug}/_/outside/{tab}", service.pressedTab)
}

// openOutsidePage answers whether the app's screen may open an address: POST
// /a/<slug>/_/outside {"url", "tab"}, the tab being the one opened for it
// (internal/pressedtabs), which then goes there.
func (service *Service) openOutsidePage(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.openApp(response, request)
	if !ok {
		return
	}
	// A page opens where a person is, never at their agent's word.
	if identity.SessionID == "" {
		refuse(response, http.StatusForbidden, "not_for_agents", "Only the person opens a page outside, on the app's own page.")
		return
	}
	service.answerOutsidePage(response, request, app, identity)
}

// guestOpensPage is openOutsidePage for someone with no account: POST /a/<slug>/_/guest/outside.
func (service *Service) guestOpensPage(response http.ResponseWriter, request *http.Request) {
	app, visit, ok := service.guestHere(response, request)
	if !ok {
		return
	}
	service.answerOutsidePage(response, request, app, account.Identity{UserID: visit.guest})
}

func (service *Service) answerOutsidePage(response http.ResponseWriter, request *http.Request, app *installed, person account.Identity) {
	asked := struct {
		URL string `json:"url"`
		Tab string `json:"tab"`
	}{}
	// Counted with the person's calls outside, as each is kept in their record.
	release, admitted := relayLimits.Admit(app.manifest.ID, person.UserID, appNow())
	if !admitted {
		response.Header().Set("Retry-After", "60")
		refuse(response, http.StatusTooManyRequests, reasonTooMany, "Pages outside were opened too often; wait a minute.")
		return
	}
	defer release()
	ctx, record := request.Context(), outbound.Record{Method: "OPEN", Outcome: "denied"}
	err := readJSON(request, &asked)
	if err != nil {
		err = saysNo(reasonRequest, `This takes {"url": "https://…"}.`)
	} else {
		var target *url.URL
		if target, err = service.outsidePage(ctx, app, person.UserID, asked.URL); target != nil {
			record.Host, record.Path, record.RequestBytes = target.Host, outbound.KeptPath(target.EscapedPath()), len(asked.URL)
			asked.URL = target.String()
		}
	}
	if err == nil {
		record.Outcome = "opened"
	}
	service.recordRelay(context.WithoutCancel(ctx), app.manifest.ID, person, record)
	if no := (*hostNo)(nil); err != nil {
		no = relayNo(err, "")
		refuse(response, http.StatusForbidden, no.Reason, no.Message)
		return
	}
	answer(response, map[string]any{"ok": true, "url": asked.URL, "sent": service.tabs.Sends(request, app.manifest.Slug, asked.Tab, asked.URL)})
}

// outsidePage is an address a screen may open, or why it may not, with the address where it could be read.
func (service *Service) outsidePage(ctx context.Context, app *installed, userID, address string) (*url.URL, error) {
	if err := service.doorOpen(ctx, app, "network.outside"); err != nil {
		return nil, err
	}
	if err := service.carriesOut(ctx, app, userID); err != nil {
		return nil, err
	}
	target, err := partOf(app.manifest.Network).Outside.opensPage(address)
	if err != nil {
		return nil, err
	}
	return target, service.mayLeave(ctx, userID, account.Leaving{To: target, Texts: []string{target.Fragment}})
}

// opensPage says whether a screen may open an address in a new tab: a web
// address of anyone's, or under one the manifest lists; nil where it may.
func (pages outsidePages) opensPage(address string) (*url.URL, error) {
	target, err := url.Parse(address)
	switch {
	case err != nil || len(address) > outbound.WebAddress || !slices.Contains([]string{"https", "http"}, target.Scheme) || target.Hostname() == "" || target.Opaque != "":
		return nil, saysNo(reasonRequest, "A page outside opens by an http or https address of at most %d bytes.", outbound.WebAddress)
	case target.User != nil:
		return nil, saysNo(reasonRequest, "An address with a user name in it isn't opened: it reads as another's.")
	case pages.Anywhere:
		return target, nil
	}
	entries := []outbound.Entry{}
	for _, each := range pages.Under {
		entries = append(entries, outbound.Entry{URL: each})
	}
	if _, under := outbound.EntryFor(entries, target); !under {
		return nil, saysNo(reasonNotDeclared, "The manifest doesn't list this address (network.outside).")
	}
	return target, nil
}
