//go:build !leafen_noapps

package app

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An organization's apps, in its settings' Apps: every app installed on the
// server, whether the organization's people may use it there, and who has
// used it, and the organization's two settings over its apps — strict mode
// and oversight (app_platform_tenancy_settings.go). Its owner or IT admin
// turns an app on or off for the organization, or names the people and
// groups who may use it, and sets the two; its other admins read them.
// The app itself is the server's — its administrator installs, updates and
// removes it — and each organization's choice is its own
// (app_platform_grants_store.go): turned off, what the app made in the
// organization stays for when it is turned on again, and so do those it was
// for.

// A build without the app platform has no such section (organization_apps_noapps.go).

// organizationAppUsedByShown is how many of the people who used an app the
// row names, by name; the count says the rest.
const organizationAppUsedByShown = 50

func registerOrganizationAppRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+organizationAppListPath, listOrganizationAppsRoute)
	event.Router.PUT(apiRoot+organizationAppGrantSetPath, setOrganizationAppGrantRoute)
	event.Router.GET(apiRoot+organizationAppPeoplePath, listOrganizationAppPeopleRoute)
	event.Router.GET(apiRoot+organizationAppGroupsPath, listOrganizationAppGroupsRoute)
	event.Router.PUT(apiRoot+organizationAppSettingsSetPath, setOrganizationAppSettingsRoute)
	registerOrganizationPlatformAppRoutes(event)
}

// organizationAppsRequest is the person asking about an organization's apps
// and the organization, once an admin role of theirs reads its settings;
// false once answered.
func organizationAppsRequest(event *core.RequestEvent) (string, organizationAuthorization, bool) {
	user, ok := authenticatedUser(event)
	if !ok {
		_ = apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
		return "", organizationAuthorization{}, false
	}
	organizationID := strings.TrimSpace(event.Request.PathValue("organizationId"))
	authorization, err := authorizeOrganization(event.App, user.Id, organizationID, permissionOrganizationAdmin)
	if err != nil {
		_ = organizationSettingsError(event, err, "apps")
		return "", organizationAuthorization{}, false
	}
	return user.Id, authorization, true
}

func listOrganizationAppsRoute(event *core.RequestEvent) error {
	_, authorization, ok := organizationAppsRequest(event)
	if !ok {
		return nil
	}
	installs, err := loadAppInstalls(event.App, "[[removed_at]] = 0", dbx.Params{})
	if err != nil {
		return appPlatformFailure(event, err)
	}
	list := organizationAppListWire{CanManage: authorization.allows(permissionOrganizationIntegrationsAdmin), Apps: []organizationAppWire{}}
	if list.Settings.Strict, list.Settings.Overseen, err = appTenancySettings(event.App, "org:"+authorization.OrganizationID); err != nil {
		return appPlatformFailure(event, err)
	}
	for _, install := range installs {
		row, err := organizationAppRow(event.App, authorization.OrganizationID, install)
		if err != nil {
			return appPlatformFailure(event, err)
		}
		list.Apps = append(list.Apps, row)
	}
	return event.JSON(http.StatusOK, list)
}

// organizationAppRow is an installed app as the organization sees it: on
// by its own choice, or by the install's default while it never chose, and
// for whom — for whom it is on again, while it is off.
func organizationAppRow(app core.App, organizationID string, install storedAppInstall) (organizationAppWire, error) {
	_, manifest, err := loadAppPackage(app, install.PackageHash)
	if err != nil {
		return organizationAppWire{}, err
	}
	tenancy := "org:" + organizationID
	row := organizationAppWire{
		InstallID: install.ID, Slug: install.Slug, Name: manifest.Name, Description: appTextOrEmpty(manifest.Description),
		IconURL: appIconURL(app, install, manifest), Status: install.Status, UsedBy: []appTenancyPersonWire{},
	}
	grants, err := loadAppGrants(app, install.ID)
	if err != nil {
		return organizationAppWire{}, err
	}
	for _, grant := range grants {
		if grant.TenancyKey == tenancy {
			chosen := organizationAppGrantWire{Everyone: grant.Everyone, UserIDs: grant.UserIDs, GroupIDs: grant.GroupIDs}
			if chosen.UserIDs == nil {
				chosen.UserIDs = []string{}
			}
			if chosen.GroupIDs == nil {
				chosen.GroupIDs = []string{}
			}
			row.Grant, row.On = &chosen, appGrantOn(grant)
		}
	}
	if row.Grant == nil {
		row.On, row.ByDefault = install.OpenByDefault, install.OpenByDefault
	}
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_app_connections}} [[link]]
		JOIN {{leafen_mcp_connections}} [[connection]] ON [[connection]].[[id]] = [[link]].[[connection_id]] AND [[connection]].[[revoked_at]] = 0
		WHERE [[link]].[[install_id]] = {:installId} AND [[link]].[[tenancy_key]] = {:tenancy}`).
		Bind(dbx.Params{"installId": install.ID, "tenancy": tenancy}).Row(&row.Users); err != nil {
		return organizationAppWire{}, err
	}
	err = app.DB().NewQuery(`SELECT [[person]].[[id]] AS [[user_id]], COALESCE([[person]].[[name]], '') AS [[name]], COALESCE([[person]].[[email]], '') AS [[email]]
		FROM {{leafen_app_connections}} [[link]]
		JOIN {{leafen_mcp_connections}} [[connection]] ON [[connection]].[[id]] = [[link]].[[connection_id]] AND [[connection]].[[revoked_at]] = 0
		JOIN {{users}} [[person]] ON [[person]].[[id]] = [[link]].[[user_id]]
		WHERE [[link]].[[install_id]] = {:installId} AND [[link]].[[tenancy_key]] = {:tenancy}
		ORDER BY lower([[person]].[[name]]), lower([[person]].[[email]]), [[person]].[[id]] LIMIT {:limit}`).
		Bind(dbx.Params{"installId": install.ID, "tenancy": tenancy, "limit": organizationAppUsedByShown}).All(&row.UsedBy)
	return row, err
}

// setOrganizationAppGrantRoute sets who may use an app in the organization:
// everyone, or the people and groups named; or turns it off there and on
// again (on), its data and those it is for kept.
func setOrganizationAppGrantRoute(event *core.RequestEvent) error {
	actorID, authorization, ok := organizationAppsRequest(event)
	if !ok {
		return nil
	}
	if !authorization.allows(permissionOrganizationIntegrationsAdmin) {
		return organizationSettingsError(event, permissionDenied(), "apps")
	}
	input := organizationAppGrantWire{}
	if err := json.NewDecoder(event.Request.Body).Decode(&input); err != nil {
		return apiError(event, http.StatusBadRequest, errorCodeAppPlatformInputInvalid,
			refusalMessage("Choose who may use the app.", bodyRefusalReason("choice of who may use the app", err)))
	}
	install, err := loadAppInstall(event.App, strings.TrimSpace(event.Request.PathValue("installId")))
	if err == nil && install.RemovedAt != 0 {
		err = errAppInstallNotFound
	}
	if err != nil {
		return appPlatformFailure(event, err)
	}
	grants := []appGrantWire{{TenancyKey: "org:" + authorization.OrganizationID, On: input.On, Everyone: input.Everyone,
		UserIDs: input.UserIDs, GroupIDs: input.GroupIDs}}
	if grants[0].UserIDs == nil {
		grants[0].UserIDs = []string{}
	}
	// A key's call asks its person once what it names reads (user_key_acting_ask.go).
	if userKeyAsksWhereItActs(event) {
		if err := appGrantsRefusal(event.App, install.ID, grants); err != nil {
			return appPlatformFailure(event, err)
		}
		if appGrantOn(grants[0]) {
			if refused, err := sayAppGoesTo(event, install.PackageHash, outsideSaysAppOpen); refused {
				return err
			} else if err != nil {
				return appPlatformFailure(event, err)
			}
		}
		if asked, err := askBeforeActing(event); asked {
			return err
		}
	}
	before, err := organizationAppRow(event.App, authorization.OrganizationID, install)
	if err != nil {
		return appPlatformFailure(event, err)
	}
	// The people let back in join the app's teamspaces again.
	giveTurnsBack(event.Request)
	if err := setAppGrants(event.App, install.ID, grants, actorID); err != nil {
		return appPlatformFailure(event, err)
	}
	_, manifest, err := loadAppPackage(event.App, install.PackageHash)
	if err != nil {
		return appPlatformFailure(event, err)
	}
	row, err := organizationAppRow(event.App, authorization.OrganizationID, install)
	if err != nil {
		return appPlatformFailure(event, err)
	}
	metadata := organizationAppAccessChange(before, row)
	// Its name in each language the app gives, which the log shows in the screen's language; "name" for the CSV and older lines.
	metadata["name"], metadata["names"] = appDisplayName(manifest), manifest.Name
	if err := insertOrganizationAuditEvent(event.App, organizationAuditEvent{
		OrganizationID: authorization.OrganizationID, ActorID: actorID, Action: organizationAppAccessAuditAction,
		TargetType: "app", TargetID: install.ID, Metadata: metadata,
	}); err != nil {
		return appPlatformFailure(event, err)
	}
	return event.JSON(http.StatusOK, row)
}

// setOrganizationAppSettingsRoute sets the organization's strict mode or
// oversight over its apps, either or both, for its owner or IT admin; each
// change is kept in its audit log.
func setOrganizationAppSettingsRoute(event *core.RequestEvent) error {
	actorID, authorization, ok := organizationAppsRequest(event)
	if !ok {
		return nil
	}
	if !authorization.allows(permissionOrganizationIntegrationsAdmin) {
		return organizationSettingsError(event, permissionDenied(), "apps")
	}
	input := organizationAppSettingsInput{}
	if err := json.NewDecoder(event.Request.Body).Decode(&input); err != nil || (input.Strict == nil && input.Overseen == nil) {
		reason := "give strict, overseen or both"
		if err != nil {
			reason = bodyRefusalReason("organization's app settings", err)
		}
		return apiError(event, http.StatusBadRequest, errorCodeAppPlatformInputInvalid, refusalMessage("Choose the organization's app settings.", reason))
	}
	// A key's call asks its person once the setting reads (user_key_acting_ask.go).
	if asked, err := askBeforeActing(event); asked {
		return err
	}
	tenancy := "org:" + authorization.OrganizationID
	if input.Strict != nil {
		if err := setAppTenancyStrict(event.App, tenancy, actorID, *input.Strict); err != nil {
			return appPlatformFailure(event, err)
		}
	}
	if input.Overseen != nil {
		if err := setAppTenancyOversight(event.App, tenancy, actorID, *input.Overseen); err != nil {
			return appPlatformFailure(event, err)
		}
	}
	answer := organizationAppSettingsWire{}
	var err error
	if answer.Strict, answer.Overseen, err = appTenancySettings(event.App, tenancy); err != nil {
		return appPlatformFailure(event, err)
	}
	return event.JSON(http.StatusOK, answer)
}

func listOrganizationAppPeopleRoute(event *core.RequestEvent) error {
	_, authorization, ok := organizationAppsRequest(event)
	if !ok {
		return nil
	}
	answer, err := appTenancyPeople(event.App, authorization.OrganizationID, event.Request.URL.Query().Get("q"), event.Request.URL.Query().Get("locale"))
	if err != nil {
		return appPlatformFailure(event, err)
	}
	return event.JSON(http.StatusOK, answer)
}

func listOrganizationAppGroupsRoute(event *core.RequestEvent) error {
	readerID, authorization, ok := organizationAppsRequest(event)
	if !ok {
		return nil
	}
	groups, next, err := appGrantGroupWindow(event.App, "org:"+authorization.OrganizationID, readerID, event.Request.URL.Query().Get("cursor"))
	if errors.Is(err, errAppGroupCursorInvalid) {
		return apiError(event, http.StatusBadRequest, errorCodeAppPlatformInputInvalid, "Start the list again.")
	}
	if err != nil {
		return appPlatformFailure(event, err)
	}
	return event.JSON(http.StatusOK, appGroupListWire{Groups: groups, NextCursor: next})
}

// appTenancyPeople finds the people of an organization — "" for the
// server's own workspaces outside any — by name or email, 100 at a time:
// the owners and members of its ordinary workspaces, never its guests, who
// may be chosen to use an app. They come by name in the order a reader of
// locale reads names (peopleNameOrder), the first 100 of all who answer.
func appTenancyPeople(app core.App, organizationID, text, locale string) (appTenancyPeopleWire, error) {
	search := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(strings.ToLower(strings.TrimSpace(text))) + "%"
	rows := []appTenancyPersonWire{}
	query := strings.ReplaceAll(`SELECT u.[[id]] AS [[user_id]], u.[[name]] AS [[name]], u.[[email]] AS [[email]] FROM {{users}} u
		WHERE EXISTS (SELECT 1 FROM {{leafen_workspaces}} w
			LEFT JOIN {{leafen_workspace_memberships}} m ON m.[[workspace_id]] = w.[[id]] AND m.[[user_id]] = u.[[id]] AND m.[[role]] = 'member'
			WHERE w.[[organization]] = {:organization} AND w.[[deletion_job_id]] = ''
				AND w.[[id]] NOT IN (SELECT [[workspace_id]] FROM {{leafen_app_workspaces}})
				AND (__OWNER__ = u.[[id]] OR m.[[user_id]] IS NOT NULL))
			AND (LOWER(u.[[name]]) LIKE {:search} ESCAPE '\' OR LOWER(u.[[email]]) LIKE {:search} ESCAPE '\')`,
		"__OWNER__", workspacePermissionOwnerSQL(app, "w"))
	if err := app.DB().NewQuery(query).Bind(dbx.Params{"organization": organizationID, "search": search}).All(&rows); err != nil {
		return appTenancyPeopleWire{}, err
	}
	if locale = strings.TrimSpace(locale); len(locale) > organizationSettingsLocaleBytes {
		locale = ""
	}
	names := newPeopleNameOrder(locale)
	places := make(map[string]organizationPersonPlace, len(rows))
	for _, row := range rows {
		places[row.UserID] = organizationPersonPlace{name: names.key(organizationPersonLabel(storedOrganizationPerson{
			UserID: row.UserID, DisplayName: row.Name, Email: row.Email}, true)), userID: row.UserID}
	}
	slices.SortFunc(rows, func(left, right appTenancyPersonWire) int {
		return compareOrganizationPersonPlaces(places[left.UserID], places[right.UserID])
	})
	answer := appTenancyPeopleWire{People: rows, More: len(rows) > 100}
	if answer.More {
		answer.People = rows[:100]
	}
	return answer, nil
}
