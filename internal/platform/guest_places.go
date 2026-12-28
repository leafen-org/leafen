package platform

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// The places in an app that are its guests' too (guests.places in the
// manifest; docs/platform-apps.md "Places that are for guests too"): where
// someone books, say, while the bookings themselves are for the app's people.
//
// Someone with an account who opens one, and hasn't let the app use anything
// as them, comes in as a guest does (guest_visits.go): the app is told of a
// guest and of nothing more, and asks to know them with logIn() as it asks any
// guest, which has Leafen ask them what the app wants to do as them
// (platform-web/src/main.ts). Being asked that before they have seen what they
// came for is being asked by a stranger.
//
// A place named here opens to no one it was shut to: guests come by the app's
// address wherever it opens to them (opensByAddress), and what a place says is
// the app's screen's to read.
//
// Its address says it in the path, /a/booking/book/alice, for whoever is told it
// or types it (appLink). Nothing of Leafen's under an app's address is a place:
// all of it is under "_/", and a place begins with a letter or a digit.

const maxGuestPlaces = 20

// guestPlace is a place of guests' in the manifest: words of small letters,
// digits and hyphens with "/" between them, and "/" at its end for every place
// that begins so.
var guestPlace = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*(/[a-z0-9][a-z0-9-]*)*/?$`)

// plainPlace is a place an address says in its path as it is, nothing in it
// written another way there.
var plainPlace = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._~-]*(/[A-Za-z0-9][A-Za-z0-9._~-]*)*$`)

func (guests guestsPart) checkPlaces() error {
	switch {
	case len(guests.Places) == 0:
		return nil
	case !guests.ByAddress:
		return errors.New("guests.places are for who comes by the app's address: guests.byAddress lets them")
	case len(guests.Places) > maxGuestPlaces:
		return fmt.Errorf("guests.places may name at most %d", maxGuestPlaces)
	}
	for index, each := range guests.Places {
		if len(each) > maxNoticeOpen || !guestPlace.MatchString(each) || slices.Contains(guests.Places[:index], each) {
			return fmt.Errorf(`guests.places %q must be a place in small letters, digits and hyphens, as "book" or "terms/privacy", with "/" at its end for every place that begins so ("book/"), given once`, each)
		}
	}
	return nil
}

// holds says whether a place in the app is its guests' too.
func (guests guestsPart) holds(open string) bool {
	return slices.ContainsFunc(guests.Places, func(each string) bool {
		return open == each || strings.HasSuffix(each, "/") && strings.HasPrefix(open, each)
	})
}

// comesAsGuest says whether someone with an account who opens the app at a
// place comes in as a guest does: the place is its guests' too, the app is open
// to them by its address now, and it asks for something the person hasn't let it.
func (service *Service) comesAsGuest(ctx context.Context, app *installed, open string, allowed bool) bool {
	return open != "" && !allowed && partOf(app.manifest.Guests).holds(open) && service.opensByAddress(ctx, app)
}
