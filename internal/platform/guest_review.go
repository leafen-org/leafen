package platform

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
)

// What an install says of the people with no account an app takes: the line
// its review has of them, how the administrator's answer comes back with the
// install, and what waits for that answer where none came (guest_lets.go).

// guestDoorNames are the parts of a manifest that say what people with no account
// do in the app beside being in its rooms.
var guestDoorNames = []string{guestsAddress, guestsActions, "guests.files"}

// guestsAddress is the part that opens an app by its own address, and
// guestsActions what they may do there.
const (
	guestsAddress = "guests.byAddress"
	guestsActions = "guests.actions"
)

// guestsAsLet holds those parts to what was let of them before, for an install
// that says nothing of the app's guests — an agent's, or a window's from before
// they were asked of. Who comes in with no account, and to what, is the
// administrator's own press: a part grown wider goes on as it was till then.
func (is opened) guestsAsLet(next Manifest, was opened) {
	asks := asksOf(next)
	for _, name := range guestDoorNames {
		wanted, let := partNamed(asks, name), partNamed(was.parts, name)
		if wanted == nil || asksWithin(wanted, let) || takePart(is.parts, name) == nil {
			continue
		}
		if kept, left := narrow(name, wanted, let, runsStill(next.Actions)); left {
			_, field, _ := strings.Cut(name, ".")
			putPart(is.parts, map[string]any{"guests": map[string]any{field: kept}}, name)
		}
	}
}

// guestsLine is what an install's review asks of an app's guests, nil where
// it asks nothing.
type guestsLine struct {
	// Ticked is how its box stands as the review opens, and Yes and No what
	// the install then says of guests (guestsAnswered), ticked and not.
	Ticked bool   `json:"ticked"`
	Yes    string `json:"yes"`
	No     string `json:"no"`
	// On says the app takes guests now, by links at least: the update asks
	// again, or asks for the app's address.
	On bool `json:"on,omitempty"`
	// Blocked says the server blocks every app's guest links, so what is
	// ticked here holds only once it doesn't.
	Blocked bool `json:"blocked,omitempty"`
	// Acts are what the version gives people with no account to do, beside being in its rooms.
	Acts []guestActView `json:"acts,omitempty"`
}

// How an install says an app takes guests: ?guests=.
const (
	guestsSaidOff     = "off"
	guestsSaidLinks   = "on"
	guestsSaidAddress = "address"
)

// guestsLineOf is the line a package's review has of guests: for an app that
// takes them in its rooms, or has them run actions of its, ticked where startsWithGuests says so and the
// server doesn't block them, and ticked it opens to anyone with its address
// where the version takes them so. An update keeps what is set, and asks
// nothing where it has them do no more than was let, whatever was answered
// before. Where it does more the line is there again, ticked where the
// administrator had let the version installed, but for one that started with
// guests by itself. And where it is the first to open by its address the line
// asks that, ticked where the app takes guests: until they press it, and where
// they leave it out, it takes them by links alone, as it did.
func (service *Service) guestsLineOf(ctx context.Context, pack Package, from source, language string) *guestsLine {
	guests := pack.Manifest.Guests
	if guests == nil || pack.Manifest.Realtime == nil && len(guests.Actions) == 0 {
		return nil
	}
	starts, blocked := startsWithGuests(pack.Files[ManifestName], from), service.guestsBlocked(ctx)
	line := &guestsLine{Yes: guestsSaidLinks, No: guestsSaidOff, Blocked: blocked, Acts: guests.shown(language)}
	if guests.ByAddress {
		line.Yes = guestsSaidAddress
	}
	app, held := service.app(pack.Manifest.Slug)
	if !held {
		line.Ticked = starts && !blocked
		return line
	}
	if app.opened.keptShut(guestsActions) {
		line.Acts = nil // kept off, letting them in opens none of it
	}
	let, first := guestsAllowed{}, opensFirst(pack.Manifest, app)
	if app.whole.Guests != nil {
		let = service.guestsLet(ctx, app.manifest.ID)
	}
	if !first && (starts || !service.guestsAskMore(ctx, pack, app) && !(let.Links && app.startsWithGuests())) {
		return nil
	}
	line.On, line.Ticked = let.Links, let.Links && (starts || !app.startsWithGuests())
	if !first && !let.opensTo(app.audience) {
		line.Yes = guestsSaidLinks
	}
	if first && line.Ticked {
		line.No = guestsSaidLinks
	}
	return line
}

// guestsAside is a version's manifest as people with no account meet it in an
// app: without the parts its administrator said to keep off, and without the
// others that stand shut, through which nothing they do goes either.
func (app *installed) guestsAside(asks Manifest) Manifest {
	for _, each := range app.shutDoors() {
		if each.Closed || each.Door != "guests" && !strings.HasPrefix(each.Door, "guests.") {
			asks = asks.without(each.Door)
		}
	}
	return asks
}

// guestsAskMore says a version has people with no account do more in an app, or
// see more through it, than its administrator let: but for what they said to
// keep off, which isn't asked about again.
func (service *Service) guestsAskMore(ctx context.Context, pack Package, app *installed) bool {
	asks := app.guestsAside(pack.Manifest)
	if slices.ContainsFunc(asks.readsOf(), func(each string) bool { return !slices.Contains(app.manifest.readsOf(), each) }) && service.guestsLet(ctx, app.manifest.ID).Links {
		return true
	}
	none := func(string) []byte { return nil }
	next, was := service.askedOf(ctx, asks, "en", none), service.askedOf(ctx, app.manifest, "en", none)
	return slices.ContainsFunc(askedRows, func(row askedRow) bool {
		if row.head != headGuests || slices.Contains([]string{askedNoGuests, askedPublicEndpoints, askedImagesAnywhere, askedFrames}, row.kind) {
			return false
		}
		before := row.asks(was)
		return slices.ContainsFunc(row.asks(next), func(item askedItem) bool { return item.changedFrom(before) != "" })
	})
}

// opensFirst says whether a version is the first of an app to open by its
// address: what was let of the one installed says nothing of that.
func opensFirst(next Manifest, app *installed) bool {
	return next.Guests != nil && next.Guests.ByAddress && !partOf(app.whole.Guests).ByAddress
}

// guestsAnswered is what an install says of the app's guests: ?guests=on,
// ?guests=address or ?guests=off, as the administrator left the line of its
// review, nil for one that says nothing — a new app takes none then, and an
// update leaves it as it is, but not open by an address no version before it
// opened by (keepPackage). The refusal is of a key that says it, or of what
// it can't mean.
func guestsAnswered(query url.Values, identity account.Identity, pack Package) (*guestsAllowed, *account.AppRefusal) {
	said, guests := query.Get("guests"), pack.Manifest.Guests
	switch {
	case said == "":
		return nil, nil
	case !pressed(identity):
		return nil, &account.AppRefusal{Status: http.StatusForbidden, Body: refusalBody(guestsPersonOnly, guestsPersonOnlySaid)}
	case guests == nil || said != guestsSaidOff && said != guestsSaidLinks && !(said == guestsSaidAddress && guests.ByAddress):
		return nil, &account.AppRefusal{Status: http.StatusBadRequest, Body: refusalBody("guests_invalid",
			"guests is on or off, for an app that takes guests, or address for one that opens by its address.")}
	}
	// Whom the app is given to is known as it is kept (keepPackage).
	return &guestsAllowed{Links: said != guestsSaidOff, Address: said == guestsSaidAddress}, nil
}

// guestsInstalled is what an install answers of the app's guests, "" for one
// that takes them now or never does: an agent reads there whose press it is.
func (service *Service) guestsInstalled(ctx context.Context, manifest Manifest) string {
	switch app, held := service.app(manifest.Slug); {
	case manifest.Guests == nil || held && service.guestsOn(ctx, app):
		return ""
	case service.guestsBlocked(ctx):
		return "off: the administrator keeps people without an account out of every app, in Server admin › Apps"
	}
	return "off: the administrator allows its invite links themself, on the app's own page in Server admin › Apps"
}
