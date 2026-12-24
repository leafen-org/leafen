package platform

import (
	"context"
	"net/http"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/outbound"
)

// One switch shuts every app's ways out of Leafen at once, for the day an
// administrator would rather ask later: its calls through the relay and its
// reads of the web, its sockets, its mail, its outside logins, the pages its
// screen opens, the addresses its screen reaches itself and its peer
// connections. What is open ends as it is turned on. It stands above what each
// app was let, which stays as it is for when it is off again, and beside the
// two switches there are: "Apps connect only through this server"
// (throughServer) keeps a screen from going out by itself while its worker
// goes on, and the server's own outside connections (netproxy.Guard) keep the
// whole server to its network, where an app's address there goes on. Off, as
// it is until someone turns it on, it opens nothing either of those shuts.

// errOutsideClosed is every way out's no while the switch is on.
var errOutsideClosed = saysNo(reasonNotApproved, "The server's administrator shut every app's ways out of Leafen.")

// outsideClosed says the switch is on; unread, it is taken as on.
func (service *Service) outsideClosed(ctx context.Context) bool {
	value, err := service.platformSetting(ctx, settingOutsideClosed)
	return err != nil || value != ""
}

// waysOut is why an app reaches nothing outside now, nil while it may.
func (service *Service) waysOut(ctx context.Context) func() error {
	return func() error {
		if service.outsideClosed(context.WithoutCancel(ctx)) {
			return errOutsideClosed
		}
		return nil
	}
}

// outOpen is a way out's ready (doors.go): shut while the switch is on.
func outOpen(ctx context.Context, service *Service, _ *installed) string {
	if service.outsideClosed(ctx) {
		return reasonNotApproved
	}
	return ""
}

// outDirect is the ready of the addresses a screen reaches itself, which
// "Apps connect only through this server" shuts too.
func outDirect(ctx context.Context, service *Service, _ *installed) string {
	if service.throughServer(ctx) {
		return reasonNotApproved
	}
	return ""
}

// outsideOwner names an app's connections among those under way (outbound.Cut).
func outsideOwner(appID string) string { return ownPrefix + appID }

// adminOutside turns the switch on or off: {"closed": true}.
func (service *Service) adminOutside(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorPresses(response, request)
	if !ok {
		return
	}
	asked := struct {
		Closed *bool `json:"closed"`
	}{}
	if err := readJSON(request, &asked); err != nil || asked.Closed == nil {
		refuse(response, http.StatusBadRequest, "outside_invalid", `This takes {"closed": true} or {"closed": false}.`)
		return
	}
	value := ""
	if *asked.Closed {
		value = "on"
	}
	was := service.outsideClosed(request.Context())
	if err := service.setPlatformSetting(request.Context(), settingOutsideClosed, value, identity.UserID); err != nil {
		refuse(response, http.StatusInternalServerError, "outside_unsaved", "It wasn't saved.")
		return
	}
	service.turned(request.Context(), identity.UserID, account.Administered{What: account.AppsOutsideClosed, From: onOff(was), To: onOff(*asked.Closed)})
	if *asked.Closed {
		outbound.Cut(func(open outbound.Underway) bool {
			return len(open.Owner) > len(ownPrefix) && open.Owner[:len(ownPrefix)] == ownPrefix
		})
	}
	service.appsChanged()
	if !*asked.Closed {
		for _, app := range service.installedApps() {
			service.doorsAnswered(context.WithoutCancel(request.Context()), app, identity.UserID)
		}
	}
	answer(response, map[string]any{"ok": true, "closed": *asked.Closed})
}
