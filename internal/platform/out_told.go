package platform

import (
	"context"
	"net/url"
	"slices"
)

// Where what an app sees as its person could go from this server, told to
// each person in one line as they let it (platform-web allow.ts): by the ways
// out open to it now, not all its version asks.

// outTold is that line's.
type outTold struct {
	// To is "anyone" for an app with a way out that reaches anyone, itself or
	// by another app it works with, "some" for one that reaches places its
	// manifest or the administrator names, and "none" for one with no way out.
	To string `json:"to"`
	// Places are the first of those named, and More how many there are beside.
	Places []string `json:"places,omitempty"`
	More   int      `json:"more,omitempty"`
}

// mostPlacesTold is how many places the line names.
const mostPlacesTold = 3

func (service *Service) outTold(ctx context.Context, app *installed) *outTold {
	manifest := app.manifest
	if service.outsideClosed(ctx) {
		// Every way out is shut by the server's switch, but those outside reaches in by.
		manifest.Network = nil
		if manifest.Realtime != nil {
			rooms := *manifest.Realtime
			rooms.WebRTC, manifest.Realtime = false, &rooms
		}
	}
	network := partOf(manifest.Network)
	if len(manifest.anywhere()) > 0 || service.sendsThrough(ctx, manifest) {
		return &outTold{To: "anyone"}
	}
	places, unnamed := []string{}, network.Mail != nil || len(manifest.Endpoints) > 0
	add := func(address string, private bool) {
		at, err := url.Parse(address)
		switch {
		case err != nil || at.Host == "" || private:
			// One the administrator sets, or on the private network, isn't told to everyone.
			unnamed = true
		case !slices.Contains(places, at.Host):
			places = append(places, at.Host)
		}
	}
	for _, entry := range network.Relay {
		add(entry.URL, entry.PrivateNetwork || atSetting(entry.URL))
	}
	for _, socket := range manifest.socketReach("en") {
		if socket.Setting != "" {
			unnamed = true
			continue
		}
		add(socket.URL, socket.PrivateNetwork)
	}
	for _, entry := range network.Direct {
		add(entry.URL, false)
	}
	for _, address := range network.Outside.Under {
		add(address, false)
	}
	switch {
	case len(places) > 0 && !unnamed:
		return &outTold{To: "some", Places: places[:min(len(places), mostPlacesTold)], More: max(len(places)-mostPlacesTold, 0)}
	case len(places) > 0 || unnamed || len(manifest.Uses.Apps) > 0 || service.guestsOn(ctx, app):
		// More than it can name, or people the app tells itself: other apps and guests.
		return &outTold{To: "some"}
	}
	return &outTold{To: "none"}
}

// sendsThrough says an app is let work with one that could send on, to anyone, what it tells it.
func (service *Service) sendsThrough(ctx context.Context, manifest Manifest) bool {
	wide := service.wideApps(manifest)
	if len(wide) == 0 {
		return false
	}
	links, err := readLinks(ctx, service.records(), `let = 1 AND (caller_id = ? OR callee_id = ?)`, manifest.ID, manifest.ID)
	return err != nil || slices.ContainsFunc(links, func(each link) bool {
		return slices.ContainsFunc(wide, func(app *installed) bool { return each.Caller == app.manifest.ID || each.Callee == app.manifest.ID })
	})
}
