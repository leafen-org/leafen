//go:build !leafen_noapps

package app

import (
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A tenancy's two settings over its apps: strict mode, its apps connecting
// only through this server, and oversight, every app action approved by a
// person. An organization's are its own, set by its owner or IT admin in its
// settings' Apps (organization_apps.go); the server's administrator keeps
// those of the server's own workspaces outside any organization, and the
// server-wide strict switch. Each is a row a tenancy keeps or doesn't, so a
// setting made before the organizations held them stays as it was.

// setAppTenancyStrict puts a tenancy's apps under strict mode or takes them
// out, kept in its organization's audit log, and has the apps' open screens
// follow (app_platform_frame_ways.go).
func setAppTenancyStrict(app core.App, tenancy, actorID string, strict bool) error {
	err := app.RunInTransaction(func(tx core.App) error {
		action := "app_strict.disabled"
		if strict {
			action = "app_strict.enabled"
			if err := keepAppTenancySetting(tx, "leafen_app_strict_tenancies", tenancy, actorID); err != nil {
				return err
			}
		} else if _, err := tx.DB().NewQuery(`DELETE FROM {{leafen_app_strict_tenancies}} WHERE [[tenancy_key]] = {:tenancy}`).
			Bind(dbx.Params{"tenancy": tenancy}).Execute(); err != nil {
			return err
		}
		if organizationID := appTenancyOrganization(tenancy); organizationID != "" {
			return recordOrganizationAudit(tx, organizationID, actorID, action, "app_strict", organizationID)
		}
		return nil
	})
	if err == nil {
		appsChanged()
	}
	return err
}

// setAppTenancyOversight turns a tenancy's oversight on or off, kept in its
// organization's audit log; turning it on ends every hour allowed there.
func setAppTenancyOversight(app core.App, tenancy, actorID string, overseen bool) error {
	return app.RunInTransaction(func(tx core.App) error {
		action := "app_oversight.disabled"
		if overseen {
			action = "app_oversight.enabled"
			if err := keepAppTenancySetting(tx, "leafen_app_oversight", tenancy, actorID); err != nil {
				return err
			}
			if _, err := tx.DB().NewQuery(`DELETE FROM {{leafen_app_approval_allowances}} WHERE [[tenancy]] = {:tenancy}`).
				Bind(dbx.Params{"tenancy": tenancy}).Execute(); err != nil {
				return err
			}
		} else if _, err := tx.DB().NewQuery(`DELETE FROM {{leafen_app_oversight}} WHERE [[tenancy_key]] = {:tenancy}`).
			Bind(dbx.Params{"tenancy": tenancy}).Execute(); err != nil {
			return err
		}
		if organizationID := appTenancyOrganization(tenancy); organizationID != "" {
			return recordOrganizationAudit(tx, organizationID, actorID, action, "app_oversight", organizationID)
		}
		return nil
	})
}

// keepAppTenancySetting keeps a tenancy's row in a setting's table, who set
// it and when.
func keepAppTenancySetting(tx core.App, table, tenancy, actorID string) error {
	_, err := tx.DB().NewQuery(`INSERT INTO {{` + table + `}} ([[tenancy_key]], [[updated_by]], [[updated_at]])
		VALUES ({:tenancy}, {:user}, {:now}) ON CONFLICT ([[tenancy_key]]) DO UPDATE SET [[updated_by]] = excluded.[[updated_by]], [[updated_at]] = excluded.[[updated_at]]`).
		Bind(dbx.Params{"tenancy": tenancy, "user": actorID, "now": time.Now().UnixMilli()}).Execute()
	return err
}

// appServerTenancyRefusal is what the server's administrator setting a
// tenancy's app settings is refused: an organization's here, which is its own
// (PUT /organizations/{organizationId}/apps/settings), or a key that is no
// tenancy here, told the keys the server has; also says what else holds,
// where given. "server" is named as this route's key only while workspaces
// outside any organization are left, and an organization's route only for
// one the server has.
func appServerTenancyRefusal(app core.App, tenancy, also string) error {
	tenancies, err := appTenancies(app)
	if err != nil {
		return err
	}
	held, outside := false, false
	for _, each := range tenancies {
		held = held || each.Key == tenancy
		outside = outside || each.Key == appTenancyServer
	}
	if organizationID := appTenancyOrganization(tenancy); organizationID != "" && held {
		reason := "an organization's app settings are its own: its owner or IT admin sets them with PUT /organizations/" +
			organizationID + "/apps/settings; this sets those of the server's workspaces outside any organization"
		if outside {
			reason += " (tenancyKey " + strconv.Quote(appTenancyServer) + ")"
		} else {
			reason += ", and every workspace here is in one"
		}
		if also != "" {
			reason += "; " + also
		}
		return refuse(errAppInputInvalid, "%s", reason)
	}
	if refused := appTenancyRefusal("tenancyKey", tenancy, tenancies); refused != nil {
		if also == "" {
			return refused
		}
		return refuse(errAppInputInvalid, "%s; %s", refusalReason(refused), also)
	}
	return nil
}

// appTenancySettings reads a tenancy's two app settings.
func appTenancySettings(app core.App, tenancy string) (strict, overseen bool, err error) {
	strict, err = appTenancyStrictRead(app, tenancy)
	if err == nil {
		overseen = appOverseen(app, tenancy)
	}
	return strict, overseen, err
}
