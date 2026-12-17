package v3

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/directory"
)

// Apps installed on the server that open and make files in the drive, as
// Google's Drive UI integration has them: an app names the kinds of file it
// opens and those it makes, the drive offers it under Open with and New ›
// More to the people who may use it, and opens it at its address with
// Google's state ({"ids":[…],"action":"open"} or {"action":"create",
// "folderId":…}). The app then reads and writes the files as its person,
// with what they let it (account.Apps). The server's administrator installs
// apps and says who may use them; the drive's administrator says, by unit,
// which of them reach the drive at all (appAccess, as Google's API controls
// for Drive: trusted, limited or blocked, and Drive open to limited apps or
// to trusted ones alone).

// InstalledAppsPath is where the admin console reads the apps installed on
// the server that use the drive.
const InstalledAppsPath = "/drive/admin/leafen/v1/apps"

// InstalledApp is an app installed on the server that uses the drive, as the
// server hands it to the drive (UseInstalledApps).
type InstalledApp struct {
	// ID is the app as its requests carry it (account.App.ID).
	ID string
	// Name and Description are in the person's language; Icon is an address.
	Slug, Name, Description, Icon string
	// Open is where the app opens files, "" for one that opens none.
	Open                                           string
	PrimaryMimeTypes, SecondaryMimeTypes           []string
	PrimaryFileExtensions, SecondaryFileExtensions []string
	// Makes are the kinds of file it makes, under New › More.
	Makes []AppMake
	// SharedDrives says it opens files in shared drives too.
	SharedDrives bool
	// May is what it asks to do in the drive: read, or change too.
	May account.AppMay
	// Allowed is whether the person let it use the drive.
	Allowed bool
}

// AppMake is a kind of file an app makes.
type AppMake struct{ Key, Name, MimeType, FileExtension string }

// UseInstalledApps hands the drive the apps installed on the server that use
// it: for a person, those they may use that open or make files; with all,
// every one that does or asks to use the drive, for its administrator, named
// in that person's language.
func (api *API) UseInstalledApps(list func(ctx context.Context, userID string, all bool) ([]InstalledApp, error)) {
	api.installedApps = list
}

// What an organizational unit lets an app do in the drive.
const (
	appTrusted = "TRUSTED"
	appLimited = "LIMITED"
	appBlocked = "BLOCKED"
)

// appStanding is an app's standing in a unit's app access.
func appStanding(values directory.Values, appID string) string {
	switch {
	case slices.Contains(values.List("blockedApps"), appID):
		return appBlocked
	case slices.Contains(values.List("trustedApps"), appID):
		return appTrusted
	}
	return appLimited
}

// appReaches says whether a unit's app access lets an app reach the drive.
func appReaches(values directory.Values, appID string) bool {
	switch appStanding(values, appID) {
	case appTrusted:
		return true
	case appLimited:
		return values.Word("driveAccess") != "RESTRICTED"
	}
	return false
}

// appAllows refuses an app's request where the person's unit keeps the app
// from the drive.
func (api *API) appAllows(ctx context.Context, userID, appID string) error {
	values, err := api.directory.SettingFor(ctx, userID, appAccess)
	if err != nil {
		return err
	}
	if !appReaches(values, appID) {
		return forbidden("domainPolicy", "The domain administrators have blocked this app's access to Drive.")
	}
	return nil
}

// installedFor is the installed apps a person may use that their unit lets
// reach the drive, those they let use it or not.
func (api *API) installedFor(ctx context.Context, userID string) ([]InstalledApp, error) {
	if api.installedApps == nil {
		return nil, nil
	}
	all, err := api.installedApps(ctx, userID, false)
	if err != nil || len(all) == 0 {
		return nil, err
	}
	values, err := api.directory.SettingFor(ctx, userID, appAccess)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(app InstalledApp) bool { return !appReaches(values, app.ID) }), nil
}

// defaultAppsOf is the apps a person uses by default.
func (api *API) defaultAppsOf(ctx context.Context, q querier, userID string) ([]string, error) {
	ids, err := idsOf(ctx, q, `SELECT app_id FROM default_apps WHERE user_id = ? ORDER BY app_id`, userID)
	if ids == nil {
		ids = []string{}
	}
	return ids, err
}

// setDefaultApps keeps the apps a person uses by default: those of the given
// they may use.
func (api *API) setDefaultApps(ctx context.Context, userID string, wanted []string) error {
	apps, err := api.installedFor(ctx, userID)
	if err != nil {
		return err
	}
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM default_apps WHERE user_id = ?`, userID); err != nil {
		return err
	}
	for _, app := range apps {
		if app.Allowed && app.Open != "" && slices.Contains(wanted, app.ID) {
			if _, err := tx.ExecContext(ctx, `INSERT INTO default_apps (user_id, app_id) VALUES (?, ?)`, userID, app.ID); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// installedResource is an installed app as Google's apps resource.
func installedResource(origin, userID string, app InstalledApp, byDefault bool) map[string]any {
	user, _ := json.Marshal(userID)
	state := func(before, placeholder, after string) string {
		return origin + app.Open + "?state=" + url.QueryEscape(before) + placeholder + url.QueryEscape(after)
	}
	resource := map[string]any{"kind": "drive#app", "id": app.ID, "name": app.Name, "installed": true, "authorized": app.Allowed,
		"hasDriveWideScope": app.Allowed, "supportsCreate": len(app.Makes) > 0, "supportsImport": false, "supportsMultiOpen": false,
		"supportsOfflineCreate": false, "useByDefault": byDefault, "productUrl": origin + "/a/" + app.Slug + "/",
		"primaryMimeTypes": texts(app.PrimaryMimeTypes), "secondaryMimeTypes": texts(app.SecondaryMimeTypes),
		"primaryFileExtensions": texts(app.PrimaryFileExtensions), "secondaryFileExtensions": texts(app.SecondaryFileExtensions),
		"icons": []any{}}
	if app.Description != "" {
		resource["shortDescription"] = app.Description
	}
	if app.Icon != "" {
		resource["icons"] = []any{map[string]any{"category": "application", "iconUrl": origin + app.Icon, "size": 128}}
	}
	if app.Open != "" {
		resource["openUrlTemplate"] = state(`{"ids":["`, "{ids}", `"],"action":"open","userId":`+string(user)+`}`)
	}
	if len(app.Makes) > 0 {
		resource["objectType"] = app.Makes[0].Name
		resource["createInFolderTemplate"] = state(`{"action":"create","folderId":"`, "{folderId}", `","userId":`+string(user)+`}`)
		resource["createUrl"] = origin + app.Open + "?state=" + url.QueryEscape(`{"action":"create","userId":`+string(user)+`}`)
		makes := make([]any, 0, len(app.Makes))
		for _, make := range app.Makes {
			makes = append(makes, map[string]any{"key": make.Key, "name": make.Name, "mimeType": make.MimeType, "fileExtension": make.FileExtension})
		}
		// Which kinds it makes, for New › More: Google's resource has one.
		resource["leafenMakes"] = makes
	}
	if app.SharedDrives {
		resource["leafenSharedDrives"] = true
	}
	return resource
}

// listInstalledForAdmin answers the console the apps installed on the server
// that use the drive, whatever any unit lets them.
func (api *API) listInstalledForAdmin(response http.ResponseWriter, request *http.Request, person member) {
	items := []any{}
	if api.installedApps != nil {
		all, err := api.installedApps(request.Context(), person.UserID, true)
		if err != nil {
			writeBackendError(response)
			return
		}
		for _, app := range all {
			one := map[string]any{"id": app.ID, "name": app.Name, "may": string(app.May), "opensFiles": app.Open != ""}
			if app.Icon != "" {
				one["iconUrl"] = person.origin + app.Icon
			}
			items = append(items, one)
		}
	}
	writeJSON(response, http.StatusOK, map[string]any{"kind": "leafen#driveApps", "apps": items})
}
