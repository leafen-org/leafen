package app

import (
	"context"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/account"
)

// The organizations an app of the platform has a place in for a person
// (account.AppTables.Organizations): those the person is one of the own
// people of — an active member, an owner or an admin, never a guest — each
// with whether its owner or IT admin turned the app off in its pages
// (organization_platform_apps.go), where the app then makes no place and
// hears nothing.

// platformAppOrganizations are a person's organizations for an app, by name.
func platformAppOrganizations(ctx context.Context, app core.App, appID, userID string) ([]account.AppOrganization, error) {
	rows := []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
		Off  bool   `db:"off"`
	}{}
	err := queryAll(app.DB().NewQuery(`SELECT [[o]].[[id]] AS [[id]], [[o]].[[name]] AS [[name]],
		EXISTS (SELECT 1 FROM {{leafen_platform_apps_off}} [[f]] WHERE [[f]].[[tenancy_key]] = 'org:' || [[o]].[[id]] AND [[f]].[[app_id]] = {:app}) AS [[off]]
		FROM {{leafen_organization_memberships}} [[m]] JOIN {{leafen_organizations}} [[o]] ON [[o]].[[id]] = [[m]].[[organization]]
		WHERE [[m]].[[user]] = {:user} AND [[m]].[[status]] = {:active} AND [[m]].[[role]] <> {:guest}
		ORDER BY [[o]].[[name]], [[o]].[[id]]`).Bind(dbx.Params{"app": strings.TrimPrefix(appID, "app:"), "user": userID,
		"active": organizationMemberStatusActive, "guest": organizationRoleGuest}).WithContext(ctx), &rows)
	if err != nil {
		return nil, err
	}
	organizations := make([]account.AppOrganization, 0, len(rows))
	for _, row := range rows {
		organizations = append(organizations, account.AppOrganization{ID: row.ID, Name: row.Name, Off: row.Off})
	}
	return organizations, nil
}

// platformAppOff says an organization turned the app off in its pages.
func platformAppOff(ctx context.Context, app core.App, appID, organizationID string) (bool, error) {
	off := 0
	_, err := queryRow(app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_platform_apps_off}}
		WHERE [[tenancy_key]] = {:tenancy} AND [[app_id]] = {:app})`).Bind(dbx.Params{"tenancy": "org:" + strings.TrimSpace(organizationID),
		"app": strings.TrimPrefix(appID, "app:")}).WithContext(ctx), &off)
	return off == 1, err
}
