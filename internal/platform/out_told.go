package platform

import (
	"cmp"
	"context"
	"net/url"
	"slices"
)

// Where what an app sees as its person could go from this server, told to
// each person in one line as they let it (platform-web allow.ts): by the ways
// out open to it now, not all its version asks. What they let it holds while
// the app goes no further than that line said (out_consent.go).

// outTo is where what an app sees could go now.
type outTo struct {
	// Anyone is a way out that reaches anyone, the app's own or by another app
	// it works with; Unnamed one to a place the line names no more than as the
	// administrator's choice, or the guests they let in; and Places the ones
	// its manifest names, all of them.
	Anyone  bool     `json:"anyone,omitempty"`
	Unnamed bool     `json:"unnamed,omitempty"`
	Places  []string `json:"places,omitempty"`
}

// none says nothing the app sees goes out.
func (now outTo) none() bool { return !now.Anyone && !now.Unnamed && len(now.Places) == 0 }

// within says that one told what told says was told of all of it.
func (now outTo) within(told outTo) bool {
	switch {
	case now.none(), told.Anyone:
		return true
	case now.Anyone:
		return false
	case told.Unnamed:
		// "Places your administrator allowed" is each of them, one the manifest names too.
		return true
	case now.Unnamed:
		return false
	}
	return !slices.ContainsFunc(now.Places, func(place string) bool { return !slices.Contains(told.Places, place) })
}

// outTold is the line a person is told.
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

// line is how it is told to a person told of told before: the places new to them first.
func (now outTo) line(told outTo) outTold {
	switch {
	case now.none():
		return outTold{To: "none"}
	case now.Anyone:
		return outTold{To: "anyone"}
	case now.Unnamed:
		return outTold{To: "some"}
	}
	places := slices.Clone(now.Places)
	slices.SortStableFunc(places, func(one, other string) int {
		return cmp.Compare(slices.Index(told.Places, one), slices.Index(told.Places, other))
	})
	return outTold{To: "some", Places: places[:min(len(places), mostPlacesTold)], More: max(len(places)-mostPlacesTold, 0)}
}

// same says a screen showed this very line.
func (line outTold) same(shown outTold) bool {
	return line.To == shown.To && line.More == shown.More && slices.Equal(line.Places, shown.Places)
}

func (service *Service) outTo(ctx context.Context, app *installed) outTo {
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
		return outTo{Anyone: true}
	}
	// Guests are people the app tells itself, whom the administrator lets in.
	now := outTo{Unnamed: network.Mail != nil || len(manifest.Endpoints) > 0 || service.guestsOn(ctx, app)}
	add := func(address string, private bool) {
		at, err := url.Parse(address)
		switch {
		case err != nil || at.Host == "" || private:
			// One the administrator sets, or on the private network, isn't told to everyone.
			now.Unnamed = true
		case !slices.Contains(now.Places, at.Host):
			now.Places = append(now.Places, at.Host)
		}
	}
	for _, entry := range network.Relay {
		add(entry.URL, entry.PrivateNetwork || atSetting(entry.URL))
	}
	for _, socket := range manifest.socketReach("en") {
		if socket.Setting != "" {
			now.Unnamed = true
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
	if now.none() && len(manifest.Uses.Apps) > 0 {
		// The other apps it tells of what it sees, which it can't name the ways of.
		now.Unnamed = true
	}
	return now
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
