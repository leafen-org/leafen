package app

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/outbound"
)

// appOutside is the app a call writes for, as what it writes is held to where
// the app may go (app_pictures_outside.go).
type appOutside struct {
	key userKeyAuthority
}

// appCalling is the app whose own words a call writes, false for anyone else's
// call and for what the server itself brings (bringingStored).
func appCalling(ctx context.Context) (appOutside, bool) {
	key, keyed := ctx.Value(userKeyContextKey{}).(userKeyAuthority)
	return appOutside{key: key}, keyed && key.AppInstallID != "" && ctx.Value(bringsStoredKey{}) == nil
}

type bringsStoredKey struct{}

// bringingStored is an app's call as it brings what is stored to another place
// — a template's body, a row's values, a page copied — as people made it.
func bringingStored(ctx context.Context) context.Context {
	return context.WithValue(ctx, bringsStoredKey{}, true)
}

// appBringsPaths are the routes that only bring what is stored, their requests
// naming what and where: any other route's writing is the app's own.
var appBringsPaths = regexp.MustCompile(`^/(?:` + strings.Join([]string{
	`pages/[^/]+/(?:duplicate|workspace-move|database-starter|database-mutations|wiki-mutations|teamspace-conversion)`,
	`pages/[^/]+/history/[^/]+/(?:restore|revert)`,
	`pages/[^/]+/data-sources/[^/]+/(?:move|move-back|trash|restore)`,
	`pages/[^/]+/database-properties/[^/]+/(?:conversion/restore|restore|trash|delete-permanently)`,
	`pages/[^/]+/databases/[^/]+/(?:toolbar-config/template-rows|sprints)`,
	`pages/[^/]+/synced-blocks/[^/]+/unsync`,
	`pages/[^/]+/templates/[^/]+/execute`,
	`pages/[^/]+/blocks/[^/]+/move(?:/parts)?`,
	`database-rows/[^/]+/(?:apply-template|page/(?:duplicate|move|restore|trash|archive|delete-permanently))`,
	`workspaces/[^/]+/deleted-pages/[^/]+/recover`,
}, "|") + `)$`)

// no is why the app may not have what a need names read, run or sent, "" where
// it may: an installed app as its pictures in the messenger are asked
// (account.Checks.AppPictures), a page plugin by the addresses its
// administrator approved, those its screen loads from (network.direct, while
// the server lets screens) and those Leafen relays to for it (network.relay).
func (caller appOutside) no(ctx context.Context, app core.App, need appOutsideNeed) (string, error) {
	key, address := caller.key, need.address
	if address == "" {
		address = account.AnywhereOutside
	}
	if !plainAddress(address) {
		return "What is outside Leafen is named by a whole http or https address, not " + strconv.Quote(shortened(address)) + ".", nil
	}
	if key.personApp() {
		person := account.Identity{UserID: key.OwnerID, ConnectionID: key.ConnectionID, App: account.App{ID: key.AppInstallID, Name: key.Name}}
		return appPicturesOutside(ctx, person, []string{address})
	}
	// Leafen's own apps write what their person gave them — the page they clip,
	// the file they bring in — whose pictures stand as they do in what the
	// person puts in themselves. What sends or runs is held in theirs too.
	if need.sends == "" && need.file == "" {
		install, err := loadAppInstall(app, key.AppInstallID)
		if err != nil {
			return "", err
		}
		if appInstallBuiltin(app, install) {
			return "", nil
		}
	}
	at := "An address of its own choosing isn't read for this app: "
	target, err := url.Parse(address)
	if err != nil || target.Host == "" {
		return "What is outside Leafen is named by a whole http or https address.", nil
	}
	if address != account.AnywhereOutside {
		at = "What is at " + target.Host + " isn't read for this app: "
		entries, err := caller.pluginEntries(app)
		if err != nil {
			return "", err
		}
		if _, approved := outbound.EntryFor(entries, target); approved {
			return "", nil
		}
	}
	return at + "its administrator approved no such address (network.relay, network.direct).", nil
}

// shortened is an address's start, as a refusal names it.
func shortened(address string) string {
	if runes := []rune(address); len(runes) > 60 {
		return string(runes[:60]) + "…"
	}
	return address
}

func (caller appOutside) pluginEntries(app core.App) ([]outbound.Entry, error) {
	install, err := loadAppInstall(app, caller.key.AppInstallID)
	if err != nil {
		return nil, err
	}
	_, manifest, err := loadAppPackage(app, install.PackageHash)
	if err != nil {
		return nil, err
	}
	entries := appRelayEntries(manifest)
	settings, err := loadAppPlatformSettings(app)
	if err != nil {
		return nil, err
	}
	if !settings.StrictNetwork && !appTenancyStrict(app, caller.key.TenancyKey) {
		for _, direct := range manifest.Network.Direct {
			entries = append(entries, outbound.Entry{URL: direct.URL})
		}
	}
	return entries, nil
}

// appKept are the needs of an app's writing it may not have go outside, each
// with why.
type appKept struct {
	needs []appOutsideNeed
	why   []string
}

func (kept *appKept) add(need appOutsideNeed, why string) {
	kept.needs, kept.why = append(kept.needs, need), append(kept.why, why)
}

// has says whether any of the needs is kept in.
func (kept appKept) has(needs []appOutsideNeed) bool {
	return slices.ContainsFunc(needs, func(need appOutsideNeed) bool { return slices.Contains(kept.needs, need) })
}

// refusal says why nothing of the change was made, and what the app does instead.
func (kept appKept) refusal() error {
	if len(kept.needs) == 0 {
		return nil
	}
	need, instead := kept.needs[0], "Put the file on the server and give its ID, or write the address as a link. "+
		"To have it read there, name the address in network.relay in a new version of the app."
	switch {
	case need.file != "":
		instead = "An HTML file an app puts in a page would run there and reach any address: put it in as a file block, for whoever opens it."
	case need.sends != "":
		instead = "A button an app makes sends nothing where the app may not itself: leave that step to a person."
	}
	return refusedFor(http.StatusForbidden, errorCodeUserKeyClosed, kept.why[0]+" "+instead)
}
