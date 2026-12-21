package app

import (
	"context"
	"strings"
	"unicode"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// For the server's administrators the start screen offers one app that isn't
// installed yet: the app on the app platform that Leafen's official catalog
// features first (app_platform_catalog_featured_pick.go). It stands faded
// before "Add app", pressing it reviews the app's package and installs it as
// Browse does, and once installed it is an app like any other, on everyone's
// start screen. No one else is offered it, nor is anyone where the server's
// outside connections are off or the catalog couldn't be read. An
// administrator who sets it aside isn't offered one again: that is theirs
// alone, on this server, kept with their start screen (featuredSetAside).

// accountStartScreenFeatured is the app a start screen offers: its id and the
// catalog it installs from, its name by language, its version and its icon.
type accountStartScreenFeatured struct {
	App     string            `json:"app"`
	Catalog string            `json:"catalog"`
	Name    map[string]string `json:"name"`
	Version string            `json:"version"`
	IconURL string            `json:"iconUrl"`
}

// startScreenFeaturedPick is the app the official catalog features that isn't
// installed here, nil for none; a build without apps has no catalogs, and none.
var startScreenFeaturedPick = func(context.Context, core.App) *accountStartScreenFeatured { return nil }

// startScreenFeaturedFor is the app a person's start screen offers: an
// administrator's, until they set one aside.
func startScreenFeaturedFor(ctx context.Context, app core.App, userID string, kept keptStartScreen) *accountStartScreenFeatured {
	if kept.FeaturedSetAside != "" {
		return nil
	}
	administrator, err := isAdministrator(app, userID)
	// dropped read: an offer only; unread, the start screen comes without it this time
	if err != nil || !administrator {
		return nil
	}
	return startScreenFeaturedPick(ctx, app)
}

// startScreenSetAsideProblem is what is wrong with the app set aside, "" for
// nothing: an app's id, as a catalog names it.
func startScreenSetAsideProblem(id string) string {
	if len(id) > 128 || strings.IndexFunc(id, func(letter rune) bool {
		return unicode.IsSpace(letter) || unicode.IsControl(letter) || letter == '/' || letter == '\\'
	}) >= 0 {
		return "setAside names the featured app by its id"
	}
	return ""
}
