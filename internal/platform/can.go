package platform

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
)

// What an app may do here now, by the names its manifest's parts have (can):
// its screen draws what needs one as it finds it, and its worker goes on
// without. A part is true where this Leafen does it, the manifest asks for it,
// the administrator opened it, it works on this server now and its person
// didn't say no to it; one the manifest names is false otherwise, and one it
// doesn't isn't named.

// with is what a screen is told of its person (context.can): what they
// may do with the app's rooms (guestCan), beside the manifest's parts.
func (rooms guestCan) with(parts map[string]bool) map[string]bool {
	can := map[string]bool{}
	for name, open := range parts {
		can[name] = open
	}
	can["rooms"], can["invite"] = rooms.Rooms, rooms.Invite
	return can
}

// canOf is what an app may do now, by its manifest's parts.
func (service *Service) canOf(ctx context.Context, app *installed) map[string]bool {
	can, _ := service.canRead(ctx, app)
	return can
}

// canRead is canOf, and whether all of it could be read: a part that couldn't is one it may not do.
func (service *Service) canRead(ctx context.Context, app *installed) (can map[string]bool, read bool) {
	can, read = map[string]bool{}, true
	for _, each := range slices.Concat(doors, service.endpointDoors(ctx, app)) {
		if each.has(app.whole) {
			err, no := service.partOpen(ctx, app, each), (*hostNo)(nil)
			can[each.name], read = err == nil, read && (err == nil || errors.As(err, &no) && no.Reason != reasonFailed)
		}
	}
	// A part the version goes without, as this Leafen doesn't know it, or what it says.
	for _, name := range app.whole.Optional {
		if _, named := can[name]; !named {
			can[name] = false
		}
	}
	return can, read
}

// ofWorkers are the parts of what an app may do that say something to its
// worker: not those its screen alone goes by.
func ofWorkers(can map[string]bool) map[string]bool {
	parts := maps.Clone(can)
	maps.DeleteFunc(parts, func(name string, _ bool) bool {
		return strings.HasPrefix(name, deviceKind) || slices.Contains([]string{"network.direct", "network.outside", "realtime.webrtc"}, name)
	})
	return parts
}

// canFor is what an app may do now for its person: what it may do, without what they said no to.
func (service *Service) canFor(ctx context.Context, app *installed, userID string) map[string]bool {
	can := service.canOf(ctx, app)
	if name := deviceKind + deviceLocation; can[name] && service.locationDeclined(ctx, app, userID) {
		can[name] = false
	}
	return can
}
