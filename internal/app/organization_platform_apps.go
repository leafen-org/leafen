//go:build !leafen_noapps

package app

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An organization's apps of the platform layer (internal/platform) that show
// in pages, under its settings' page plugins ("페이지에 넣는 앱",
// OrganizationPlatformApps.tsx) and through its API: its owner or IT admin
// turns one off in the organization's pages, where its blocks, its panel and
// its menu lines then show only the block's name and why. Who on the server
// may use an app is the platform's; the organization keeps only which of them
// it turned off, by the app's id (organization_platform_apps_schema.go), and
// the pages leave those out as they put their list of apps together. Every
// member and guest of the organization reads the list, as their pages draw by
// it, its owner and IT admins with every app that shows in pages, those they
// don't use too; turned on again, the app shows as it did. A server whose platform
// doesn't answer has no such apps, and answers neither route.

func registerOrganizationPlatformAppRoutes(event *core.ServeEvent) {
	event.Router.GET(apiRoot+organizationPlatformAppListPath, listOrganizationPlatformAppsRoute)
	event.Router.PUT(apiRoot+organizationPlatformAppSetPath, setOrganizationPlatformAppRoute)
}

// platformAppsServiceName is the platform layer's name among the services
// (internal/platform.Name).
const platformAppsServiceName = "platform"

// refusedWithoutPlatform answers a request on a server whose platform doesn't
// answer: none of its apps is anywhere to be turned off; false where it does.
func refusedWithoutPlatform(event *core.RequestEvent) bool {
	if slices.Contains(answeringServices(event.Request.Context()), platformAppsServiceName) {
		return false
	}
	_ = apiError(event, http.StatusNotFound, errorCodeAppInstallNotFound, "This server has no apps installed at /a/.")
	return true
}

func listOrganizationPlatformAppsRoute(event *core.RequestEvent) error {
	if refusedWithoutPlatform(event) {
		return nil
	}
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	authorization, err := authorizeOrganization(event.App, user.Id, strings.TrimSpace(event.Request.PathValue("organizationId")),
		permissionOrganizationActive)
	if err != nil {
		return organizationSettingsError(event, err, "apps")
	}
	off, err := platformAppsOff(event.App, "org:"+authorization.OrganizationID)
	if err != nil {
		return appPlatformFailure(event, err)
	}
	answer := organizationPlatformAppListWire{CanManage: authorization.allows(permissionOrganizationIntegrationsAdmin), Off: off}
	// Its owner or IT admin turns an app off there whether they use it or
	// not, so they are given every one that shows in pages; the rest of its
	// people read those they may use from the platform, as their pages do.
	if answer.CanManage {
		answer.Apps = servicesPagesApps(event.Request.Context(), user.Id)
	}
	return event.JSON(http.StatusOK, answer)
}

// servicesPagesApps are every app the services that answer install and show
// in Leafen's pages (Service.PagesApps), named in the person's language.
func servicesPagesApps(ctx context.Context, userID string) []organizationPlatformAppListingWire {
	apps := []organizationPlatformAppListingWire{}
	for _, service := range servicesOn() {
		if service.PagesApps == nil || !serviceAnswers(ctx, service) {
			continue
		}
		for _, each := range service.PagesApps(ctx, userID, true) {
			apps = append(apps, organizationPlatformAppListingWire{ID: each.ID, Slug: each.Slug, Name: each.Name, Icon: each.Icon})
		}
	}
	return apps
}

// nameOfPagesApp is what the person knows an app by, for the audit log's line;
// its id where no app that shows in pages has it any more.
func nameOfPagesApp(ctx context.Context, userID, appID string) string {
	for _, app := range servicesPagesApps(ctx, userID) {
		if app.ID == appID && app.Name != "" {
			return app.Name
		}
	}
	return appID
}

// setOrganizationPlatformAppRoute turns one of the platform's apps on or off
// in the organization's pages, for its owner or IT admin, kept in its audit
// log as a change of who may use an app there.
func setOrganizationPlatformAppRoute(event *core.RequestEvent) error {
	if refusedWithoutPlatform(event) {
		return nil
	}
	actorID, authorization, ok := organizationAppsRequest(event)
	if !ok {
		return nil
	}
	if !authorization.allows(permissionOrganizationIntegrationsAdmin) {
		return organizationSettingsError(event, permissionDenied(), "apps")
	}
	appID := strings.TrimSpace(event.Request.PathValue("appId"))
	if len(appID) > 100 || !appIDPattern.MatchString(appID) {
		return apiError(event, http.StatusBadRequest, errorCodeAppPlatformInputInvalid,
			"appId is an app's id, as its manifest names it: dotted lowercase words, such as org.example.leave.")
	}
	input := organizationPlatformAppInput{}
	if err := json.NewDecoder(event.Request.Body).Decode(&input); err != nil || input.On == nil {
		reason := "give on: true or false"
		if err != nil {
			reason = bodyRefusalReason("app's switch", err)
		}
		return apiError(event, http.StatusBadRequest, errorCodeAppPlatformInputInvalid, refusalMessage("Turn the app on or off.", reason))
	}
	// A key's call asks its person once the switch reads (user_key_acting_ask.go).
	if asked, err := askBeforeActing(event); asked {
		return err
	}
	tenancy, on := "org:"+authorization.OrganizationID, *input.On
	name := nameOfPagesApp(event.Request.Context(), actorID, appID)
	err := event.App.RunInTransaction(func(tx core.App) error {
		wasOn := false
		if err := tx.DB().NewQuery(`SELECT NOT EXISTS (SELECT 1 FROM {{leafen_platform_apps_off}}
			WHERE [[tenancy_key]] = {:tenancy} AND [[app_id]] = {:app})`).
			Bind(dbx.Params{"tenancy": tenancy, "app": appID}).Row(&wasOn); err != nil {
			return err
		}
		query := `DELETE FROM {{leafen_platform_apps_off}} WHERE [[tenancy_key]] = {:tenancy} AND [[app_id]] = {:app}`
		if !on {
			query = `INSERT INTO {{leafen_platform_apps_off}} ([[tenancy_key]], [[app_id]], [[updated_by]], [[updated_at]])
				VALUES ({:tenancy}, {:app}, {:user}, {:now})
				ON CONFLICT ([[tenancy_key]], [[app_id]]) DO UPDATE SET [[updated_by]] = excluded.[[updated_by]], [[updated_at]] = excluded.[[updated_at]]`
		}
		if _, err := tx.DB().NewQuery(query).Bind(dbx.Params{"tenancy": tenancy, "app": appID, "user": actorID,
			"now": time.Now().UnixMilli()}).Execute(); err != nil {
			return err
		}
		return insertOrganizationAuditEvent(tx, organizationAuditEvent{
			OrganizationID: authorization.OrganizationID, ActorID: actorID, Action: organizationAppAccessAuditAction,
			TargetType: "app", TargetID: appID, Metadata: map[string]any{"name": name, "on": on, "from": wasOn, "to": on},
		})
	})
	if err != nil {
		return appPlatformFailure(event, err)
	}
	return event.JSON(http.StatusOK, organizationPlatformAppWire{AppID: appID, On: on})
}
