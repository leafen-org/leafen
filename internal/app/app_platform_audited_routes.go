//go:build !leafen_noapps

package app

import (
	"cmp"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// The server audit log's lines of what an administrator sets that no plugin's
// own record has whole (app_platform_audited.go): who may use a plugin in each
// organization, the switches over every app, and the catalogs the server trusts.

// pluginGrants are whom a plugin is given to in each organization, by its key.
func pluginGrants(app core.App, installID string) map[string][]string {
	rows := []struct {
		Tenancy string `db:"tenancy_key"`
		Subject string `db:"subject"`
	}{}
	// dropped read: unread, the line says who may use it now alone
	_ = app.DB().NewQuery(`SELECT [[tenancy_key]], [[subject]] FROM {{leafen_app_grants}} WHERE [[install_id]] = {:install} ORDER BY [[subject]]`).
		Bind(dbx.Params{"install": installID}).All(&rows)
	grants := map[string][]string{}
	for _, row := range rows {
		grants[row.Tenancy] = append(grants[row.Tenancy], row.Subject)
	}
	return grants
}

// notePluginGrants keeps a line for each organization in which who may use a
// plugin changed: how many people and groups, never who.
func notePluginGrants(event *core.RequestEvent, install storedAppInstall, before map[string][]string, actorID string) {
	after, names := pluginGrants(event.App, install.ID), appTenancyNames(event.App)
	said := func(subjects []string) string {
		groups := 0
		for _, subject := range subjects {
			if strings.HasPrefix(subject, appGrantGroupPrefix) {
				groups++
			}
		}
		switch {
		case slices.Contains(subjects, appGrantClosedSubject), len(subjects) == 0 && !install.OpenByDefault:
			return "off"
		case slices.Contains(subjects, "*"), len(subjects) == 0:
			return "everyone"
		}
		return account.CountedPeople(len(subjects)-groups, groups)
	}
	changed := false
	for _, tenancy := range slices.Sorted(maps.Keys(names)) {
		from, to := said(before[tenancy]), said(after[tenancy])
		// Whom it is on for again, or who else is under everyone, changes no one's use of it.
		if slices.Equal(before[tenancy], after[tenancy]) || from == to && (from == "off" || from == "everyone") {
			continue
		}
		changed = true
		notePlugin(event.App, install, actorID, account.Administered{What: account.AppAudience, Organization: appTenancyOrganization(tenancy),
			From: from, To: to})
	}
	if !changed {
		administratorRequestChangedNothing(event)
	}
}

// notePluginSettings keeps the lines of the switches over every app, or says
// that the save changed none.
func notePluginSettings(event *core.RequestEvent, before, now appPlatformSettingsWire, actorID string) {
	changed := false
	for _, each := range []account.Administered{
		{What: account.AppsThroughServer, From: onOffWord(before.StrictNetwork), To: onOffWord(now.StrictNetwork)},
		{What: account.AppsUnsigned, From: onOffWord(!before.UnsignedAppsOff), To: onOffWord(!now.UnsignedAppsOff)},
		{What: account.AppsSelfUpdate, From: onOffWord(!before.AutoUpdateOff), To: onOffWord(!now.AutoUpdateOff)},
		{What: account.AppsHomeScreen, From: onOffWord(!before.HomeScreenAppsOff), To: onOffWord(!now.HomeScreenAppsOff)},
		{What: account.AppsPackageLimit, From: packageLimitSaid(int64(before.MaxPackageBytes)), To: packageLimitSaid(int64(now.MaxPackageBytes))},
	} {
		if each.From == each.To {
			continue
		}
		changed = true
		noteForEveryApp(event, each, actorID)
	}
	if !changed {
		administratorRequestChangedNothing(event)
	}
}

func packageLimitSaid(bytes int64) string {
	return strconv.FormatInt(cmp.Or(bytes, appPackageMaxBytes)>>20, 10) + " MB"
}

func noteForEveryApp(event *core.RequestEvent, line account.Administered, actorID string) {
	line.By = actorID
	if err := recordAdministered(event.App, line, serverAuditAgent(event.App)); err != nil {
		event.App.Logger().Warn("leafen server audit: a setting of the apps kept no line", "what", line.What, "error", err)
	}
}

// trustedCatalogs are the catalogs the server trusts, by id, with their names.
func trustedCatalogs(app core.App) map[string]string {
	rows := []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
	}{}
	// dropped read: unread, no change of them is said
	_ = app.DB().NewQuery(`SELECT [[id]], [[name]] FROM {{leafen_app_catalogs}}`).All(&rows)
	names := map[string]string{}
	for _, row := range rows {
		names[row.ID] = cmp.Or(serverAuditName(row.Name), row.ID)
	}
	return names
}

// noteCatalogs keeps the line of a catalog the server trusts now, or no
// more, and says of what changed neither — a list read again, new versions
// looked for — that it changed nothing.
func noteCatalogs(event *core.RequestEvent, before map[string]string, actorID string) {
	if event.Request.Method == http.MethodGet {
		return
	}
	after, changed := trustedCatalogs(event.App), false
	for _, id := range slices.Sorted(maps.Keys(before)) {
		if _, still := after[id]; !still {
			changed = true
			noteForEveryApp(event, account.Administered{What: account.AppsCatalog, From: before[id]}, actorID)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(after)) {
		if _, had := before[id]; !had {
			changed = true
			noteForEveryApp(event, account.Administered{What: account.AppsCatalog, To: after[id]}, actorID)
		}
	}
	if !changed {
		administratorRequestChangedNothing(event)
	}
}
