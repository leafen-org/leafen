//go:build !leafen_noapps

package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// The administrator's catalogs (docs/app-platform.md 16): browse every
// trusted catalog's apps, trust another catalog by its address and list key
// or by a closed network's bundle file, read one again, stop trusting one,
// and fetch an app's package for the usual review before installing it.

func registerAppCatalogRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+appPlatformCatalogsListPath, appCatalogRoute(func(*core.RequestEvent, string) error { return nil }))
	event.Router.POST(apiRoot+appPlatformCatalogAddPath, appCatalogRoute(func(event *core.RequestEvent, actorID string) error {
		input := appCatalogInput{}
		if err := json.NewDecoder(io.LimitReader(event.Request.Body, 16<<10)).Decode(&input); err != nil {
			return bodyRefusal(errAppInputInvalid, "catalog", err)
		}
		if err := goesOutside(event.App, goesToWeb(addressAsAsked(input.URL))); err != nil {
			return err
		}
		// The list answers in its own time; kept after it is the one list.
		giveTurnsBack(event.Request)
		return addAppCatalog(event.App, input, actorID, time.Now())
	})).Bind(requestBodyLimit(16 << 10))
	event.Router.POST(apiRoot+appPlatformCatalogUploadPath, appCatalogRoute(func(event *core.RequestEvent, actorID string) error {
		// Read once into a spool, and from there (app_platform_catalog_bundle_receive.go).
		sent, err := receiveAppCatalogBundle(event)
		defer sent.remove()
		if err != nil {
			return err
		}
		bundle, err := os.Open(sent.path)
		if err != nil {
			return err
		}
		defer bundle.Close()
		return importAppCatalogBundle(event.App, sent.name, sent.publicKey, actorID, bundle, sent.size, time.Now())
	})).Bind(requestBodyLimit(appCatalogBundleMaxBytes + 1<<20))
	event.Router.POST(apiRoot+appPlatformCatalogRefreshPath, appCatalogRoute(func(event *core.RequestEvent, _ string) error {
		catalog, err := loadAppCatalog(event.App, event.Request.PathValue("catalogId"))
		if errors.Is(err, sql.ErrNoRows) {
			return errAppCatalogMissing
		}
		if err != nil {
			return err
		}
		// The list answers in its own time; kept after it is the one list.
		giveTurnsBack(event.Request)
		if err := refreshAppCatalog(event.App, catalog, time.Now()); err != nil {
			return err
		}
		if catalog.ID == appOfficialCatalogID {
			defer lookForAppUpdates()
		}
		return applyAppCatalogRevocations(event.App, time.Now())
	}))
	event.Router.POST(apiRoot+appPlatformUpdatesCheckPath, appCatalogRoute(func(event *core.RequestEvent, _ string) error {
		giveTurnsBack(event.Request)
		return checkAppUpdates(event.Request.Context(), event.App, time.Now())
	}))
	event.Router.DELETE(apiRoot+appPlatformCatalogRemovePath, appCatalogRoute(func(event *core.RequestEvent, _ string) error {
		return removeAppCatalog(event.App, event.Request.PathValue("catalogId"))
	}))
	event.Router.POST(apiRoot+appPlatformCatalogAppFetchPath, func(event *core.RequestEvent) error {
		if !authorizeAdministratorRequest(event) {
			return nil
		}
		user, _ := authenticatedUser(event)
		// A package may come for as long as it keeps coming; kept after it is the one package.
		giveTurnsBack(event.Request)
		hash, err := fetchAppCatalogPackage(event.Request.Context(), event.App, event.Request.PathValue("catalogId"), event.Request.PathValue("appId"), user.Id)
		if err != nil {
			return appCatalogFailure(event, err)
		}
		newer, err := catalogPluginNewer(event.App, event.Request.PathValue("catalogId"), event.Request.PathValue("appId"))
		if err != nil {
			return appPlatformFailure(event, err)
		}
		return respondAppPackageReview(event, hash, newer)
	})
	event.Router.GET(apiRoot+appPlatformCatalogScreenshotPath, serveAppCatalogScreenshot)
	// A page plugin from a GitHub release, for the same review; an app on the
	// app platform's release goes to the platform (app_platform_github.go).
	event.Router.POST(apiRoot+appPlatformGitHubFetchPath, func(event *core.RequestEvent) error {
		if !authorizeAdministratorRequest(event) {
			return nil
		}
		user, _ := authenticatedUser(event)
		input := struct {
			Address string `json:"address"`
		}{}
		if err := json.NewDecoder(io.LimitReader(event.Request.Body, 4<<10)).Decode(&input); err != nil || strings.TrimSpace(input.Address) == "" {
			return apiError(event, http.StatusBadRequest, errorCodeAppPlatformInputInvalid,
				`Name the release as {"address": "owner/name"}, or its address on GitHub.`)
		}
		if held, err := heldBeforeOutside(event, goesToWeb(strings.TrimSpace(input.Address))); held {
			return err
		}
		// A package may come for as long as it keeps coming; kept after it is the one package.
		giveTurnsBack(event.Request)
		hash, err := fetchAppGitHubPagePlugin(event.Request.Context(), event.App, input.Address, user.Id)
		if errors.Is(err, account.ErrOtherKind) {
			return apiError(event, http.StatusConflict, errorCodeAppGitHubOtherKind,
				"The release holds an app on the app platform, not a page plugin: install it as an app (POST /a/_platform/api/apps/from-github).")
		}
		var refusal appGitHubRefusal
		if errors.As(err, &refusal) {
			status := http.StatusBadRequest
			if errors.Is(err, errAppCatalogUnreachable) {
				status = http.StatusBadGateway
			}
			return apiError(event, status, refusal.code, appGitHubSaid(err).Error())
		}
		if errors.Is(err, errAppInputInvalid) {
			return apiError(event, http.StatusBadRequest, errorCodeAppPlatformInputInvalid, refusalMessage("The release can't be installed.", refusalReason(err)))
		}
		if err != nil {
			return appCatalogFailure(event, err)
		}
		return respondAppPackageReview(event, hash, nil)
	}).Bind(requestBodyLimit(4 << 10))
}

// appCatalogRoute runs an administrator's change and answers with the
// catalogs as they now are.
func appCatalogRoute(change func(*core.RequestEvent, string) error) func(*core.RequestEvent) error {
	return func(event *core.RequestEvent) error {
		if !authorizeAdministratorRequest(event) {
			return nil
		}
		// "kind=service-app" keeps to the apps and games people open (the
		// market), "kind=page-plugin" to the pages' plugins (an organization's
		// settings); none lists both, as the one list holds both.
		kind := event.Request.URL.Query().Get("kind")
		if kind != "" && kind != appCatalogKindServiceApp && kind != appCatalogKindPagePlugin {
			return appCatalogFailure(event, errAppCatalogKindUnknown)
		}
		user, _ := authenticatedUser(event)
		before := trustedCatalogs(event.App)
		if err := change(event, user.Id); err != nil {
			return appCatalogFailure(event, err)
		}
		noteCatalogs(event, before, user.Id)
		browse, err := browseAppCatalogsOfKind(event.App, kind)
		if err != nil {
			return appPlatformFailure(event, err)
		}
		return event.JSON(http.StatusOK, browse)
	}
}

func appCatalogFailure(event *core.RequestEvent, err error) error {
	message := func(prefix string) string {
		text := err.Error()
		if index := strings.Index(text, ": "); index >= 0 {
			return prefix + " " + text[index+2:]
		}
		return prefix
	}
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return apiError(event, http.StatusNotFound, errorCodeAppPlatformInputInvalid, "No such catalog or app.")
	case errors.Is(err, errAppRevoked):
		return apiError(event, http.StatusConflict, errorCodeAppRevoked, "That version was revoked by its catalog.")
	case errors.Is(err, errAppUpdatesOutwardOff):
		return apiError(event, http.StatusForbidden, errorCodeOutwardConnectionsOff,
			"This server's outside connections are off, so it reads no list of apps. An administrator turns them on in Server admin → Access from outside.")
	case errors.Is(err, errAppCatalogAddressRefused):
		// Said as what the address must be, not as one that didn't answer.
		return apiError(event, http.StatusBadRequest, errorCodeAppCatalogAddressRefused,
			"Catalogs and their packages are read only from an https address, or from http on this machine.")
	case errors.Is(err, errAppCatalogUnreachable):
		return apiError(event, http.StatusBadGateway, errorCodeAppCatalogUnreachable, message("The catalog couldn't be read:"))
	case errors.Is(err, errAppCatalogInvalid):
		return apiError(event, http.StatusBadRequest, errorCodeAppCatalogInvalid, refusalMessage("The catalog or its signature isn't valid.", refusalReason(err)))
	case errors.Is(err, errAppInputInvalid):
		return apiError(event, http.StatusBadRequest, errorCodeAppPlatformInputInvalid,
			refusalMessage("Name the catalog, its address and its list key.", refusalReason(err)))
	}
	return appPlatformFailure(event, err)
}

// A catalog the server doesn't trust, and an app a catalog doesn't list,
// each said as itself (2026-11-26: "No such catalog or app." named the
// catalog as the target for an app its catalog didn't list).
var (
	errAppCatalogMissing = refusedFor(http.StatusNotFound, errorCodeAppCatalogNotFound, "Check catalogId: no catalog this server "+
		"trusts has that ID. GET /admin/apps/catalogs lists them.")
	errAppCatalogAppMissing = refusedFor(http.StatusNotFound, errorCodeAppInstallNotFound, "Check appId: that catalog lists no app "+
		"with that ID. GET /admin/apps/catalogs lists each catalog's apps.")
	errAppCatalogAppOnPlatform = refusedFor(http.StatusConflict, errorCodeAppCatalogOtherKind, "That is an app on the app platform, not a page "+
		"plugin. An agent installs it, or its new version, with the tool platform-admin-install-app and app set to its ID, asking the "+
		"administrator first; over the API it is POST /a/_platform/api/apps/from-catalog.")
	errAppCatalogKindUnknown = refusedFor(http.StatusBadRequest, errorCodeAppPlatformInputInvalid, "Check kind: service-app lists the "+
		"apps and games, page-plugin the pages' plugins; leave it out for both.", apiErrorField{Name: "kind", Problem: "neither service-app nor page-plugin"})
)

// removeAppCatalog stops trusting a catalog: its packages stay installed;
// only its index and bundled files go. A catalog the server doesn't trust is
// refused as not found, and Leafen's own — the official catalog, which the
// server puts back, and the built-in apps — as staying, never answered as
// removed (2026-11-26: an unknown ID answered 200 with the catalogs, and an
// agent said it had removed it; a mistyped ID left the catalog meant trusted).
func removeAppCatalog(app core.App, id string) error {
	if id == appBuiltinCatalogID || id == appOfficialCatalogID && appOfficialCatalogURL != "" {
		return refusedFor(http.StatusConflict, errorCodeAppPlatformInputInvalid, "Check catalogId: Leafen's official catalog and its "+
			"built-in apps stay on every server, the official one put back when it is read again. To keep an app off, leave it "+
			"uninstalled, or uninstall it with DELETE /admin/apps/installs/{installId}.", apiErrorField{Name: "catalogId", Problem: "Leafen's own"})
	}
	result, err := app.DB().Delete(appCatalogsTable, dbx.HashExp{"id": id}).Execute()
	if err != nil {
		return err
	}
	if removed, err := result.RowsAffected(); err != nil || removed == 0 {
		if err == nil {
			err = errAppCatalogMissing
		}
		return err
	}
	return nil
}
