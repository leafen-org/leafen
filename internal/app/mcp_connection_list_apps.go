package app

import (
	"context"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
)

// The installed apps a person let work as them are connections of theirs
// (person_apps.go), so the person's list of connections names them too: in
// its own part (apps), on the first page, apart from the agents and tokens
// that count toward the connection limit and that the screens waiting for an
// agent read — each app once, by its name in the language they read Leafen in
// now, what it may do in each service and when they let it and it last worked. Its connection's id takes it back as
// any of theirs is (DELETE /mcp/connections/{id}); the app asks again as they
// open it next. A page plugin's install, which an organization grants and
// manages, is no connection of the person's and isn't listed.

// storedMCPConnectionListApp is an app's connection as it is kept.
type storedMCPConnectionListApp struct {
	ID         string `db:"id"`
	AppID      string `db:"app_install_id"`
	Name       string `db:"client_name"`
	Granted    string `db:"oauth_scope"`
	Created    int64  `db:"created"`
	LastUsedAt int64  `db:"last_used_at"`
}

// mcpConnectionListAppsOnFirst are the apps working as the person on the
// list's first page, none on the pages after it.
func mcpConnectionListAppsOnFirst(app core.App, ownerID string, cursor mcpConnectionListCursor) ([]mcpConnectionListApp, error) {
	if cursor.Version != 0 {
		return nil, nil
	}
	return loadMCPConnectionListApps(app, ownerID)
}

// loadMCPConnectionListApps reads the apps a person lets work as them now,
// the one most recently let first.
func loadMCPConnectionListApps(app core.App, ownerID string) ([]mcpConnectionListApp, error) {
	rows := []storedMCPConnectionListApp{}
	if err := app.DB().NewQuery(`
		SELECT [[id]], [[app_install_id]], [[client_name]], [[oauth_scope]], [[created]], [[last_used_at]]
		FROM {{leafen_mcp_connections}} INDEXED BY [[idx_leafen_mcp_connections_owner_created]]
		WHERE [[owner_id]] = {:ownerId} AND [[revoked_at]] = 0 AND [[app_install_id]] GLOB {:apps}
		ORDER BY [[created]] DESC, [[id]] DESC
	`).Bind(dbx.Params{"ownerId": ownerID, "apps": personAppPrefix + "*"}).All(&rows); err != nil {
		return nil, err
	}
	titles := personAppServiceTitles()
	apps := make([]mcpConnectionListApp, 0, len(rows))
	for _, row := range rows {
		listed := mcpConnectionListApp{ID: row.ID, AppID: row.AppID, Name: row.Name, Uses: personAppUsesListed(row.Granted, titles),
			AllowedAt: row.Created}
		if listed.Name == "" {
			listed.Name = strings.TrimPrefix(row.AppID, personAppPrefix)
		}
		if row.LastUsedAt > 0 {
			value := row.LastUsedAt
			listed.LastUsedAt = &value
		}
		apps = append(apps, listed)
	}
	return apps, nil
}

// personAppsNamedIn names the apps a person lets work as them in the
// language they read Leafen in now, by the services that install them
// (Service.AppNames): what their connection keeps is the app's name in the
// language of the moment they let it, which they may have changed since, or
// never chosen then. An app no service names keeps that name.
func personAppsNamedIn(ctx context.Context, userID string, apps []mcpConnectionListApp) []mcpConnectionListApp {
	if len(apps) == 0 {
		return apps
	}
	names := map[string]string{}
	for _, service := range servicesOn() {
		if service.AppNames != nil && serviceAnswers(ctx, service) {
			for id, name := range service.AppNames(ctx, userID) {
				names[personAppPrefix+id] = name
			}
		}
	}
	for position := range apps {
		if name := names[apps[position].AppID]; name != "" {
			apps[position].Name = name
		}
		for each := range apps[position].Uses {
			if name := names[personAppPrefix+apps[position].Uses[each].Service]; name != "" {
				apps[position].Uses[each].Title = name
			}
		}
	}
	return apps
}

// personAppServiceTitles are the titles of the pages, of the invitations an
// app sends in its person's name, and of each service an app may be let use, by the service's name, whether it answers now or not.
func personAppServiceTitles() map[string]string {
	titles := map[string]string{account.AppPages: "Pages", account.AppInvitations: "Invitations"}
	for _, service := range servicesOn() {
		if service.Apps != nil && titles[service.Name] == "" {
			titles[service.Name] = service.Title
		}
	}
	return titles
}

// personAppUsesListed is what an app may do, a service each: the pages
// first, the others by their names, as the app's own page lists them. What
// it runs of another app ("com.example.stock/levels") is that app's one
// line, by its id until its name is read (personAppsNamedIn).
func personAppUsesListed(granted string, titles map[string]string) []mcpConnectionListAppUse {
	uses, access := []mcpConnectionListAppUse{}, account.AppAccess{}
	for service, may := range account.ReadAppAccess(granted) {
		if other, _, another := strings.Cut(service, "/"); another {
			service = other
		}
		if access[service] != account.AppChanges {
			access[service] = may
		}
	}
	for service, may := range access {
		title := titles[service]
		if title == "" {
			title = service
		}
		uses = append(uses, mcpConnectionListAppUse{Service: service, Title: title, May: string(may)})
	}
	slices.SortFunc(uses, func(a, b mcpConnectionListAppUse) int {
		if first := a.Service == account.AppPages; first != (b.Service == account.AppPages) {
			if first {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Service, b.Service)
	})
	return uses
}
