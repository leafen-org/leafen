//go:build !leafen_noapps

package app

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A person's own key — their agent — reports a guest as they would at the
// app's screen (app_platform_guest_reports.go), in the organization the key
// reaches the app in. A screen learns a guest's ID from the guest's messages;
// an agent reads no room, so it lists the guests there now by their IDs.
// Reporting and blocking ask no one, as the screen asks nothing.

// myAppGuestsRoute lists the guests the app has now in the organization.
func myAppGuestsRoute(event *core.RequestEvent) error {
	usable, _, ok, failure := appGuestPersonUse(event)
	if !ok {
		return failure
	}
	after, err := decodeTimeIDCursor(event.Request.URL.Query().Get("cursor"))
	if err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeInvalidInput, "Give the nextCursor of the last list, or none to start.")
	}
	guests, next := presentAppGuests(usable.Install.ID, usable.TenancyKey, after, time.Now())
	event.Response.Header().Set("Cache-Control", "no-store")
	return event.JSON(http.StatusOK, appPresentGuestsWindow{Guests: guests, NextCursor: next})
}

// reportMyAppGuestRoute reports, and may block, one of those guests.
func reportMyAppGuestRoute(event *core.RequestEvent) error {
	usable, authority, ok, failure := appGuestPersonUse(event)
	if !ok {
		return failure
	}
	return reportAppGuest(event, usable.Install, usable.TenancyKey, authority.OwnerID)
}

// appGuestPersonUse is the app the person's own key uses, for their guests
// there; it answers a call that may not.
func appGuestPersonUse(event *core.RequestEvent) (usableApp, userKeyAuthority, bool, error) {
	authority, ok := appGuestLinkKey(event)
	if !ok {
		return usableApp{}, authority, false, nil
	}
	usable, ok, failure := appUsableForPersonKey(event, authority, errorCodeAppGuestRefused)
	return usable, authority, ok, failure
}

// presentAppGuests is a window of the guest sessions of the app in the
// organization that haven't run out, the latest to end first, from after on.
func presentAppGuests(installID, tenancy string, after timeIDCursor, now time.Time) ([]appPresentGuestWire, string) {
	guests := []appPresentGuestWire{}
	appGuests.mu.Lock()
	for token, session := range appGuests.sessions {
		if session.InstallID != installID || session.Tenancy != tenancy || !session.Expires.After(now) {
			continue
		}
		guest := appPresentGuestWire{Guest: appGuestID(token), Room: session.Room, LinkID: session.LinkID,
			ExpiresAt: session.Expires.UnixMilli()}
		if after.ID == "" || guest.ExpiresAt < after.At || guest.ExpiresAt == after.At && guest.Guest > after.ID {
			guests = append(guests, guest)
		}
	}
	appGuests.mu.Unlock()
	slices.SortFunc(guests, func(left, right appPresentGuestWire) int {
		if left.ExpiresAt != right.ExpiresAt {
			if left.ExpiresAt > right.ExpiresAt {
				return -1
			}
			return 1
		}
		return strings.Compare(left.Guest, right.Guest)
	})
	return appWindowOf(guests, appGuestLinksPerWindow, func(guest appPresentGuestWire) (int64, string) { return guest.ExpiresAt, guest.Guest })
}
