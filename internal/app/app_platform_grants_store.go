package app

import (
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Who may use an installed app in each tenancy — an organization, or the
// server's workspaces outside any. A tenancy's choice is its rows: everyone
// ("*"), people, groups, or none chosen (appGrantClosedSubject), its app
// turned off there. A tenancy that never chose follows the install: an app
// installed open by default (every install since apps opened to every
// organization at first) may be used by all its people — owners and members
// of its ordinary workspaces, never its guests — until it chooses otherwise;
// an app installed before keeps the choices made for it, closed where none
// was, so an upgrade opens it to no one new (schema migration
// native_app_install_open_by_default).

// appGrantClosedSubject is a tenancy's row saying no one there may use the
// app: its choice to have it off, kept apart from never having chosen.
const appGrantClosedSubject = "-"

// appGranted reports whether the person may use the app in the tenancy:
// its choice names everyone, the person or a group they are in now; or it
// never chose and the app is open by default.
func appGranted(app core.App, installID, tenancyKey, userID string) (bool, error) {
	subjects, err := appGrantSubjects(app, tenancyKey, userID)
	if err != nil {
		return false, err
	}
	var covered, chosen int
	var openByDefault bool
	err = app.DB().NewQuery(`SELECT
			(SELECT COUNT(*) FROM {{leafen_app_grants}} WHERE [[install_id]] = {:installId}
				AND [[tenancy_key]] = {:tenancy} AND [[subject]] IN (SELECT [[value]] FROM json_each({:subjects}))),
			(SELECT COUNT(*) FROM {{leafen_app_grants}} WHERE [[install_id]] = {:installId} AND [[tenancy_key]] = {:tenancy}),
			COALESCE((SELECT [[open_by_default]] FROM {{leafen_app_installs}} WHERE [[id]] = {:installId}), 0)`).
		Bind(dbx.Params{"installId": installID, "tenancy": tenancyKey, "subjects": subjects}).Row(&covered, &chosen, &openByDefault)
	return covered > 0 || (chosen == 0 && openByDefault), err
}

// setAppGrants replaces who may use the app in the tenancies named; a
// tenancy left out keeps its grants.
func setAppGrants(app core.App, installID string, grants []appGrantWire, actorID string) error {
	if err := appGrantsRefusal(app, installID, grants); err != nil {
		return err
	}
	if err := app.RunInTransaction(func(tx core.App) error {
		install, err := loadAppInstall(tx, installID)
		if err != nil {
			return err
		}
		now := time.Now().UnixMilli()
		for _, grant := range grants {
			if _, err := tx.DB().Delete(appGrantsTable, dbx.HashExp{"install_id": installID, "tenancy_key": grant.TenancyKey}).Execute(); err != nil {
				return err
			}
			subjects := map[string]bool{}
			if grant.Everyone {
				subjects["*"] = true
			}
			for _, userID := range grant.UserIDs {
				if userID = strings.TrimSpace(userID); userID != "" && userID != "*" && !strings.HasPrefix(userID, appGrantGroupPrefix) {
					subjects[userID] = true
				}
			}
			for _, groupID := range grant.GroupIDs {
				subjects[appGrantGroupPrefix+strings.TrimSpace(groupID)] = true
			}
			// No one chosen is the tenancy's choice to have it closed, which keeps an app open by default closed there.
			if len(subjects) == 0 {
				subjects[appGrantClosedSubject] = true
			}
			for subject := range subjects {
				if _, err := tx.DB().Insert(appGrantsTable, dbx.Params{
					"install_id": installID, "tenancy_key": grant.TenancyKey, "subject": subject, "created_by": actorID, "created": now,
				}).Execute(); err != nil {
					return err
				}
			}
		}
		return recordAppAudit(tx, install, "grants", actorID, map[string]any{"grants": grants})
	}); err != nil {
		return err
	}
	defer appsChanged()
	for _, cleanup := range appGrantCleanups {
		cleanup(installID)
	}
	return syncAppWorkspaceMembers(app, installID)
}

// appGrantsRefusal is what setting who may use an app refuses, read before
// it is set: an app that isn't installed, a tenancy that isn't the server's
// or one of its organizations, a group that isn't the tenancy's.
func appGrantsRefusal(app core.App, installID string, grants []appGrantWire) error {
	if _, err := loadAppInstall(app, installID); err != nil {
		return err
	}
	tenancies, err := appTenancies(app)
	if err != nil {
		return err
	}
	for position, grant := range grants {
		if refused := appTenancyRefusal(fmt.Sprintf("grants[%d].tenancyKey", position), grant.TenancyKey, tenancies); refused != nil {
			return refused
		}
		if valid, err := validAppGrantGroups(app, grant.TenancyKey, grant.GroupIDs); err != nil {
			return err
		} else if !valid && appTenancyOrganization(grant.TenancyKey) == "" {
			return refuse(errAppInputInvalid, "grants[%d].groupIds goes only with an organization: the server's own people have no groups", position)
		} else if !valid {
			return refuse(errAppInputInvalid, "grants[%d].groupIds names a group that isn't one of the organization's", position)
		}
	}
	return nil
}

func loadAppGrants(app core.App, installID string) ([]appGrantWire, error) {
	rows := []struct {
		TenancyKey string `db:"tenancy_key"`
		Subject    string `db:"subject"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[tenancy_key]], [[subject]] FROM {{leafen_app_grants}} WHERE [[install_id]] = {:id}
		ORDER BY [[tenancy_key]], [[subject]]`).Bind(dbx.Params{"id": installID}).All(&rows); err != nil {
		return nil, err
	}
	byTenancy := map[string]*appGrantWire{}
	keys := []string{}
	for _, row := range rows {
		grant := byTenancy[row.TenancyKey]
		if grant == nil {
			grant = &appGrantWire{TenancyKey: row.TenancyKey, UserIDs: []string{}}
			byTenancy[row.TenancyKey] = grant
			keys = append(keys, row.TenancyKey)
		}
		if row.Subject == appGrantClosedSubject {
			continue
		} else if row.Subject == "*" {
			grant.Everyone = true
		} else if group, isGroup := strings.CutPrefix(row.Subject, appGrantGroupPrefix); isGroup {
			grant.GroupIDs = append(grant.GroupIDs, group)
		} else {
			grant.UserIDs = append(grant.UserIDs, row.Subject)
		}
	}
	grants := make([]appGrantWire, 0, len(keys))
	for _, key := range keys {
		grants = append(grants, *byTenancy[key])
	}
	return grants, nil
}
