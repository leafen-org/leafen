package app

import (
	"strconv"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// What an administrator does to a page plugin, and the server by itself, in
// the server audit log: the lines an app on the app platform has
// (internal/platform/audited.go), by the same names, as both are managed on
// the one screen. Each is written where the plugin's own record is
// (recordAppAudit), in the change's transaction; one that can't be kept
// leaves the change as it is.

// onOffWord is a switch as a line says it.
func onOffWord(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// givenWords are a thing an administrator gives a plugin before and after:
// "changed" for another in the place of one there was.
func givenWords(before, now bool) (from, to string) {
	if before && now {
		return "on", "changed"
	}
	return onOffWord(before), onOffWord(now)
}

// pluginStates are a plugin's statuses as a line says them.
var pluginStates = map[string]string{"active": "running", "stopped": "paused", "emergency": "emergency", "revoked": "revoked"}

// pluginChange is the line of what a plugin's record has, false for what
// isn't the administrator's or the server's to do: a person's consent, their
// credentials, what an agent ran. detail's was is how it stood before.
func pluginChange(app core.App, install storedAppInstall, action string, detail map[string]any) (account.Administered, bool) {
	was, _ := detail["was"].(bool)
	text := func(key string) string { said, _ := detail[key].(string); return said }
	of := func(key string) []map[string]string {
		return []map[string]string{pluginThing(app, install, key, text(key))}
	}
	turned := func(what account.AppChange, named []map[string]string, now bool) (account.Administered, bool) {
		return account.Administered{What: what, Of: named, From: onOffWord(was), To: onOffWord(now)}, was != now
	}
	given := func(what account.AppChange, named []map[string]string, now bool) (account.Administered, bool) {
		from, to := givenWords(was, now)
		return account.Administered{What: what, Of: named, From: from, To: to}, was || now
	}
	enabled, _ := detail["enabled"].(bool)
	switch action {
	case "install":
		return account.Administered{What: account.AppInstalled, To: text("version")}, true
	case "update":
		return account.Administered{What: account.AppUpdated, From: pluginVersionBefore(app, install.ID), To: text("version")}, true
	case "revoked":
		return account.Administered{What: account.AppState, From: pluginStates[install.Status], To: "revoked"}, true
	case "trash":
		return account.Administered{What: account.AppRemoved}, true
	case "remove":
		if install.RemovedAt > 0 {
			return account.Administered{What: account.AppDataDeleted}, true
		}
		return account.Administered{What: account.AppRemoved}, true
	case "restore":
		return account.Administered{What: account.AppBroughtBack}, true
	case "guests":
		line, changed := turned(account.AppGuests, nil, enabled)
		links := map[string]string{"on": "links", "off": "off"}
		line.From, line.To = links[line.From], links[line.To]
		return line, changed
	case "guest-link-revoke":
		_, administrator := detail["administrator"]
		return account.Administered{What: account.AppGuestLinkRevoked}, administrator
	case "credential-policy":
		return turned(account.AppCredentials, nil, enabled)
	case "credential-revoke-all":
		count, _ := detail["count"].(int64)
		return account.Administered{What: account.AppCredentialsTakenBack, From: "0", To: strconv.FormatInt(count, 10)}, count > 0
	case "secret-set", "secret-clear":
		return given(account.AppSecret, of("name"), action == "secret-set")
	case "setting-set", "setting-clear":
		return given(account.AppSetting, of("key"), action == "setting-set")
	case "hook-secret":
		return given(account.AppHookSecret, of("hook"), true)
	case "hook-org-removed":
		return account.Administered{What: account.AppHookSecret, Of: of("hook"), From: "on", To: "off"}, true
	case "endpoint-public":
		open, _ := detail["open"].(bool)
		return turned(account.AppEndpoint, of("endpoint"), open)
	case "endpoint-limits":
		return account.Administered{What: account.AppEndpointLimits}, true
	case "oauth-return":
		return account.Administered{What: account.AppLoginReturn, Of: of("provider")}, true
	case "schedule":
		if was == enabled {
			return account.Administered{What: account.AppSchedule, Of: of("schedule"), To: "zone"}, detail["zoneWas"] != detail["timeZone"]
		}
		return turned(account.AppSchedule, of("schedule"), enabled)
	}
	return account.Administered{}, false
}

// pluginThing is what a plugin's maker calls a thing of its — what is said
// under kind in its record — by language, or the thing's key.
func pluginThing(app core.App, install storedAppInstall, kind, key string) map[string]string {
	// dropped read: names only; unread, the line has the key
	_, manifest, _ := loadAppPackage(app, install.PackageHash)
	names := map[string]string{}
	switch kind {
	case "key":
		for _, each := range manifest.Settings {
			if each.Key == key {
				names = each.Name
			}
		}
	case "hook":
		if hook, declared := appManifestHook(manifest, key); declared {
			names = hook.Name
		}
	case "endpoint":
		for _, each := range manifest.Endpoints {
			if each.Key == key {
				names = each.Name
			}
		}
	case "schedule":
		for _, each := range manifest.Schedules {
			if each.Key == key {
				names = each.Name
			}
		}
	}
	if len(names) > 0 {
		return names
	}
	return map[string]string{accountLanguageEn: key}
}

// notePluginChange keeps the line, if what was recorded of the plugin has one.
func notePluginChange(app core.App, install storedAppInstall, action, actorID string, detail map[string]any) {
	if line, has := pluginChange(app, install, action, detail); has {
		notePlugin(app, install, actorID, line)
	}
}

// notePlugin keeps a line about an installed plugin. actorID is an account,
// or anything else for the server itself.
func notePlugin(app core.App, install storedAppInstall, actorID string, line account.Administered) {
	if actorID != appTrashActor {
		line.By = actorID
	}
	// dropped read: names only; unread, the line names the plugin by its id
	_, manifest, _ := loadAppPackage(app, install.PackageHash)
	line.App = account.AdministeredApp{ID: install.AppID, Names: manifest.Name, Version: manifest.Version, Plugin: true}
	if err := recordAdministered(app, line, serverAuditAgent(app)); err != nil {
		app.Logger().Warn("leafen server audit: a change of a page plugin kept no line", "app", install.AppID, "what", line.What, "error", err)
	}
}

// appTrashActor is who a plugin's record says deleted it once its days in the trash were over.
const appTrashActor = "leafen-app-trash"

// notePluginState keeps the line of a plugin stopped or turned on again, read
// once all that goes with it is kept: why the server stopped it, if it did.
func notePluginState(app core.App, install storedAppInstall, was, actorID string) {
	reason := ""
	// dropped read: unread, the line says it was stopped and not why
	_ = app.DB().NewQuery(`SELECT [[paused_reason]] FROM {{leafen_app_installs}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": install.ID}).Row(&reason)
	line := account.Administered{What: account.AppState, From: pluginStates[was], To: pluginStates[install.Status]}
	if reason == appBudgetPausedReason && line.To == "paused" {
		line.To = "refused"
	}
	if line.From != line.To {
		notePlugin(app, install, actorID, line)
	}
}

// pluginVersionBefore is the version a plugin's record had last, "" for none.
func pluginVersionBefore(app core.App, installID string) string {
	version := ""
	// dropped read: the version before only; unread, the line names the new one
	_ = app.DB().NewQuery(`SELECT COALESCE([[detail_json]] ->> '$.version', '') FROM {{leafen_app_audit_events}}
		WHERE [[install_id]] = {:install} AND [[action]] IN ('install', 'update') ORDER BY [[id]] DESC LIMIT 1`).
		Bind(dbx.Params{"install": installID}).Row(&version)
	return version
}

// notePluginLogin keeps the line of a plugin's own outside login connected or
// disconnected; a person's own is theirs, and no one else's to read of.
func notePluginLogin(app core.App, install storedAppInstall, provider appManifestOAuth, was, now bool, actorID string) {
	if provider.Owner != appOAuthOwnerApp || !was && !now {
		return
	}
	line := account.Administered{What: account.AppLogin, Of: []map[string]string{{accountLanguageEn: provider.Key}}}
	line.From, line.To = givenWords(was, now)
	notePlugin(app, install, actorID, line)
}

// pluginHas says whether a table of the plugins' has a row, as it stood before a change.
func pluginHas(app core.App, table string, where dbx.HashExp) bool {
	var count int
	// dropped read: unread, the line says it was given where it may have been changed
	_ = app.DB().Select("COUNT(*)").From(table).Where(where).Row(&count)
	return count > 0
}
