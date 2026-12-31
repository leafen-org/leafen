package app

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/countwords"
)

// Who may use an installed app in each tenancy — an organization, or the
// server's workspaces outside any. A tenancy's choice is its rows: everyone
// ("*"), people and groups, and, while it has its app turned off there, a row
// that says so (appGrantClosedSubject) beside those it is on for once it is
// turned on again (app_platform_grants_kept.go). A tenancy that never chose
// follows the install: an app installed open by default (every install since
// apps opened to every organization at first) may be used by all its people —
// owners and members of its ordinary workspaces, never its guests — until it
// chooses otherwise; an app installed before keeps the choices made for it,
// closed where none was, so an upgrade opens it to no one new (schema
// migration native_app_install_open_by_default).

// appGrantClosedSubject is a tenancy's row saying no one there may use the
// app now: its choice to have it off, kept apart from never having chosen.
const appGrantClosedSubject = "-"

// appGranted reports whether the person may use the app in the tenancy:
// it is on there and its choice names everyone, the person or a group they
// are in now; or it never chose and the app is open by default.
func appGranted(app core.App, installID, tenancyKey, userID string) (bool, error) {
	return appGrantCovers(app, installID, tenancyKey, userID, organizationMemberStatusActive)
}

// appGrantCovers is appGranted for the groups that hold them in a standing in
// the organization (appGroupSubjectsAs).
func appGrantCovers(app core.App, installID, tenancyKey, userID, status string) (bool, error) {
	subjects, err := appGrantSubjects(app, tenancyKey, userID, status)
	if err != nil {
		return false, err
	}
	var covered, chosen, closed int
	var openByDefault bool
	err = app.DB().NewQuery(`SELECT
			(SELECT COUNT(*) FROM {{leafen_app_grants}} WHERE [[install_id]] = {:installId}
				AND [[tenancy_key]] = {:tenancy} AND [[subject]] IN (SELECT [[value]] FROM json_each({:subjects}))),
			(SELECT COUNT(*) FROM {{leafen_app_grants}} WHERE [[install_id]] = {:installId} AND [[tenancy_key]] = {:tenancy}),
			(SELECT COUNT(*) FROM {{leafen_app_grants}} WHERE [[install_id]] = {:installId} AND [[tenancy_key]] = {:tenancy} AND [[subject]] = {:closed}),
			COALESCE((SELECT [[open_by_default]] FROM {{leafen_app_installs}} WHERE [[id]] = {:installId}), 0)`).
		Bind(dbx.Params{"installId": installID, "tenancy": tenancyKey, "subjects": subjects, "closed": appGrantClosedSubject}).
		Row(&covered, &chosen, &closed, &openByDefault)
	return closed == 0 && covered > 0 || chosen == 0 && openByDefault, err
}

// appOnIn reports whether the app is on in the tenancy, whoever may use it
// there: by its choice (appGrantOn), or, while it never chose, by the
// install's default.
func appOnIn(app core.App, installID, tenancyKey string) (bool, error) {
	subjects := []string{}
	if err := app.DB().NewQuery(`SELECT [[subject]] FROM {{leafen_app_grants}} WHERE [[install_id]] = {:install} AND [[tenancy_key]] = {:tenancy}`).
		Bind(dbx.Params{"install": installID, "tenancy": tenancyKey}).Column(&subjects); err != nil {
		return false, err
	}
	if len(subjects) == 0 {
		var openByDefault bool
		_, err := queryRow(app.DB().NewQuery(`SELECT [[open_by_default]] FROM {{leafen_app_installs}} WHERE [[id]] = {:install}`).
			Bind(dbx.Params{"install": installID}), &openByDefault)
		return openByDefault, err
	}
	on := true
	grant := appGrantWire{TenancyKey: tenancyKey, On: &on}
	for _, subject := range subjects {
		putAppGrantSubject(&grant, subject)
	}
	return appGrantOn(grant), nil
}

// setAppGrants sets who may use the app in the tenancies named (appGrantAfter);
// a tenancy left out keeps its grants. Where it turns the app off, what waited
// for it there is let go of, and what it runs there ends (appTurnOffCleanups).
func setAppGrants(app core.App, installID string, grants []appGrantWire, actorID string) error {
	turnedOff := []string{}
	if err := app.RunInTransaction(func(tx core.App) error {
		if err := appGrantsRefusal(tx, installID, grants); err != nil {
			return err
		}
		install, err := loadAppInstall(tx, installID)
		if err != nil {
			return err
		}
		set := make([]appGrantWire, 0, len(grants))
		for _, asked := range grants {
			kept, err := keptAppGrants(tx, installID)
			if err != nil {
				return err
			}
			grant := appGrantAfter(kept[asked.TenancyKey], asked)
			if err := putAppGrant(tx, installID, grant, actorID, time.Now().UnixMilli()); err != nil {
				return err
			}
			set = append(set, grant)
			if !appGrantOn(grant) {
				if err := letGoWaitingAppCalls(tx, installID, grant.TenancyKey); err != nil {
					return err
				}
				turnedOff = append(turnedOff, grant.TenancyKey)
			}
		}
		return recordAppAudit(tx, install, "grants", actorID, map[string]any{"grants": set})
	}); err != nil {
		return err
	}
	defer appsChanged()
	for _, tenancyKey := range turnedOff {
		for _, cleanup := range appTurnOffCleanups {
			cleanup(installID, tenancyKey)
		}
	}
	for _, cleanup := range appGrantCleanups {
		cleanup(installID)
	}
	return syncAppWorkspaceMembers(app, installID)
}

// putAppGrant keeps a tenancy's choice in the place of the one it had.
func putAppGrant(tx core.App, installID string, grant appGrantWire, actorID string, now int64) error {
	if _, err := tx.DB().Delete(appGrantsTable, dbx.HashExp{"install_id": installID, "tenancy_key": grant.TenancyKey}).Execute(); err != nil {
		return err
	}
	for _, subject := range appGrantSubjectsKept(grant) {
		if _, err := tx.DB().Insert(appGrantsTable, dbx.Params{
			"install_id": installID, "tenancy_key": grant.TenancyKey, "subject": subject, "created_by": actorID, "created": now,
		}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// appGrantSubjectsKept are the rows of a choice, and putAppGrantSubject reads
// one back. No row at all would be never having chosen, which an app open by
// default is open to, so a choice of no one has the row of one turned off.
func appGrantSubjectsKept(grant appGrantWire) []string {
	subjects := []string{}
	if grant.Everyone {
		subjects = append(subjects, "*")
	}
	for _, userID := range grant.UserIDs {
		if userID = strings.TrimSpace(userID); userID != "" && userID != "*" && userID != appGrantClosedSubject && !strings.HasPrefix(userID, appGrantGroupPrefix) {
			subjects = append(subjects, userID)
		}
	}
	for _, groupID := range grant.GroupIDs {
		subjects = append(subjects, appGrantGroupPrefix+strings.TrimSpace(groupID))
	}
	if len(subjects) == 0 || !appGrantOn(grant) {
		subjects = append(subjects, appGrantClosedSubject)
	}
	slices.Sort(subjects)
	return slices.Compact(subjects)
}

func putAppGrantSubject(grant *appGrantWire, subject string) {
	if subject == appGrantClosedSubject {
		off := false
		grant.On = &off
	} else if subject == "*" {
		grant.Everyone = true
	} else if group, isGroup := strings.CutPrefix(subject, appGrantGroupPrefix); isGroup {
		grant.GroupIDs = append(grant.GroupIDs, group)
	} else {
		grant.UserIDs = append(grant.UserIDs, subject)
	}
}

// appGrantsRefusal is what setting who may use an app refuses, read before
// it is set: an app that isn't installed, a tenancy that isn't the server's
// or one of its organizations, a group that isn't the tenancy's — but one its
// choice has already, which may be gone since — and everyone where the app is
// off with people chosen, which may mean either (appGrantReopens).
func appGrantsRefusal(app core.App, installID string, grants []appGrantWire) error {
	if _, err := loadAppInstall(app, installID); err != nil {
		return err
	}
	tenancies, err := appTenancies(app)
	if err != nil {
		return err
	}
	kept, err := keptAppGrants(app, installID)
	if err != nil {
		return err
	}
	for position, grant := range grants {
		if refused := appTenancyRefusal(fmt.Sprintf("grants[%d].tenancyKey", position), grant.TenancyKey, tenancies); refused != nil {
			return refused
		}
		before, groups := kept[grant.TenancyKey], grant.GroupIDs
		if before != nil {
			groups = slices.DeleteFunc(slices.Clone(groups), func(id string) bool { return slices.Contains(before.GroupIDs, strings.TrimSpace(id)) })
		}
		if valid, err := validAppGrantGroups(app, grant.TenancyKey, groups); err != nil {
			return err
		} else if !valid && appTenancyOrganization(grant.TenancyKey) == "" {
			return refuse(errAppInputInvalid, "grants[%d].groupIds goes only with an organization: the server's own people have no groups", position)
		} else if !valid {
			return refuse(errAppInputInvalid, "grants[%d].groupIds names a group that isn't one of the organization's", position)
		}
		if appGrantReopens(before, grant) {
			return refuse(errAppInputInvalid, `the app is off there and was on for %s: "on": true turns it on for them again, `+
				`and "on": true with "everyone": true gives it to everyone`, appGrantNamesSaid(*before))
		}
	}
	return nil
}

// appGrantNamesSaid is how many people and groups a choice names.
func appGrantNamesSaid(grant appGrantWire) string {
	people, groups := len(grant.UserIDs), len(grant.GroupIDs)
	said := []string{}
	if people > 0 {
		said = append(said, countwords.Of(people, "chosen person", "chosen people"))
	}
	if groups > 0 {
		said = append(said, countwords.Of(groups, "chosen group", "chosen groups"))
	}
	return strings.Join(said, " and ")
}

// loadAppGrants are the tenancies' choices as they are shown: whether the
// app is on there and for whom — for whom it is on again, while it is off —
// without the groups deleted since.
func loadAppGrants(app core.App, installID string) ([]appGrantWire, error) {
	kept, err := keptAppGrants(app, installID)
	if err != nil {
		return nil, err
	}
	named := []string{}
	for _, grant := range kept {
		named = append(named, grant.GroupIDs...)
	}
	there, err := appGroupsThere(app, named)
	if err != nil {
		return nil, err
	}
	grants := make([]appGrantWire, 0, len(kept))
	for _, key := range slices.Sorted(maps.Keys(kept)) {
		grant := *kept[key]
		grant.GroupIDs = slices.DeleteFunc(slices.Clone(grant.GroupIDs), func(id string) bool { return !there[id] })
		grants = append(grants, grant)
	}
	return grants, nil
}
