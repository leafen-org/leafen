package app

import (
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A tenancy's choice of who may use an app outlives the app being off there:
// turned on again it is for whom it was, and everyone in the tenancy is let
// in only where someone says everyone (app_platform_grants_store.go).
//
// Choices made before the rows kept that are read from the app's record,
// where every change of its grants is (recordAppAudit): of a tenancy that has
// its app off, for whom it was on; of one that everyone uses, the people and
// groups chosen last, which leaving everyone out goes back to. A new install
// of an app that was here before takes up each tenancy's choice from there
// too, as its rows went with the install.

// appGrantOn is whether the app is on for the tenancy. A grant given without
// saying is on when it names anyone.
func appGrantOn(grant appGrantWire) bool {
	if grant.On != nil {
		return *grant.On
	}
	return grant.Everyone || appGrantNames(grant)
}

// appGrantNames is whether the choice names people or groups.
func appGrantNames(grant appGrantWire) bool { return len(grant.UserIDs) > 0 || len(grant.GroupIDs) > 0 }

// appGrantAfter is a tenancy's choice once what is asked is done. kept is its
// choice so far, nil for one that never chose. Asked for no one by name, the
// people and groups chosen before stay beside it: under everyone, or for when
// it is on again; on again, it is for them, and for everyone where none were
// chosen.
func appGrantAfter(kept *appGrantWire, asked appGrantWire) appGrantWire {
	on := appGrantOn(asked)
	after := appGrantWire{TenancyKey: asked.TenancyKey, On: &on, Everyone: asked.Everyone, UserIDs: asked.UserIDs, GroupIDs: asked.GroupIDs}
	if !appGrantNames(asked) && kept != nil {
		after.UserIDs, after.GroupIDs = kept.UserIDs, kept.GroupIDs
		after.Everyone = asked.Everyone || kept.Everyone
	}
	if !appGrantNames(after) {
		after.Everyone = on
	}
	return after
}

// appGrantReopens is whether what is asked would give everyone an app its
// tenancy has off with people chosen, not saying which of the two it means:
// on again as it was, or on for everyone.
func appGrantReopens(kept *appGrantWire, asked appGrantWire) bool {
	return asked.On == nil && asked.Everyone && kept != nil && !appGrantOn(*kept) && !kept.Everyone && appGrantNames(*kept)
}

// keptAppGrants are the tenancies' choices as they are kept, by tenancy key,
// those of groups deleted since among them: a choice of such a group alone
// is no one's, never everyone's.
func keptAppGrants(app core.App, installID string) (map[string]*appGrantWire, error) {
	rows := []struct {
		TenancyKey string `db:"tenancy_key"`
		Subject    string `db:"subject"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[tenancy_key]], [[subject]] FROM {{leafen_app_grants}} WHERE [[install_id]] = {:id}
		ORDER BY [[subject]]`).Bind(dbx.Params{"id": installID}).All(&rows); err != nil {
		return nil, err
	}
	grants, unnamed := map[string]*appGrantWire{}, false
	for _, row := range rows {
		grant := grants[row.TenancyKey]
		if grant == nil {
			on := true
			grant = &appGrantWire{TenancyKey: row.TenancyKey, On: &on, UserIDs: []string{}}
			grants[row.TenancyKey] = grant
		}
		putAppGrantSubject(grant, row.Subject)
	}
	for _, grant := range grants {
		unnamed = unnamed || !appGrantNames(*grant)
	}
	if !unnamed {
		return grants, nil
	}
	recorded, err := recordedAppGrants(app, installID)
	for key, grant := range grants {
		if before := recorded[key]; before != nil && !appGrantNames(*grant) && appGrantNames(*before) {
			grant.UserIDs, grant.GroupIDs = before.UserIDs, before.GroupIDs
			grant.Everyone = grant.Everyone || before.Everyone
		}
	}
	return grants, err
}

// recordedAppGrants are the tenancies' last choices as an app's record has
// them, by tenancy key: on or off as the last one left it, for whom the last
// one that was on let in, with the people and groups named last.
func recordedAppGrants(app core.App, installID string) (map[string]*appGrantWire, error) {
	records := []string{}
	if err := app.DB().NewQuery(`SELECT [[detail_json]] FROM {{leafen_app_audit_events}}
		WHERE [[install_id]] = {:id} AND [[action]] = 'grants' ORDER BY [[id]] DESC`).
		Bind(dbx.Params{"id": installID}).Column(&records); err != nil {
		return nil, err
	}
	grants, settled := map[string]*appGrantWire{}, map[string]bool{}
	for _, record := range records {
		detail := struct {
			Grants []appGrantWire `json:"grants"`
		}{}
		if err := json.Unmarshal([]byte(record), &detail); err != nil {
			return nil, err
		}
		// Of a change that names a tenancy twice, the last holds.
		for _, each := range slices.Backward(detail.Grants) {
			grant, on := grants[each.TenancyKey], appGrantOn(each)
			if grant == nil {
				grant = &appGrantWire{TenancyKey: each.TenancyKey, On: &on, UserIDs: []string{}}
				grants[each.TenancyKey] = grant
			}
			if !settled[each.TenancyKey] && (each.Everyone || appGrantNames(each)) {
				grant.Everyone, settled[each.TenancyKey] = each.Everyone, true
			}
			if !appGrantNames(*grant) && appGrantNames(each) {
				grant.UserIDs, grant.GroupIDs = each.UserIDs, each.GroupIDs
			}
		}
	}
	return grants, nil
}

// appGrantsBefore are the choices the tenancies made for an app the last time
// it was here, under another install than installID, those of tenancies gone
// since left out.
func appGrantsBefore(app core.App, appID, installID string) ([]appGrantWire, error) {
	var before string
	if was, err := queryRow(app.DB().NewQuery(`SELECT [[install_id]] FROM {{leafen_app_audit_events}}
		WHERE [[app_id]] = {:app} AND [[install_id]] != {:install} ORDER BY [[id]] DESC LIMIT 1`).
		Bind(dbx.Params{"app": appID, "install": installID}), &before); err != nil || !was {
		return nil, err
	}
	recorded, err := recordedAppGrants(app, before)
	if err != nil || len(recorded) == 0 {
		return nil, err
	}
	tenancies, err := appTenancies(app)
	if err != nil {
		return nil, err
	}
	grants := []appGrantWire{}
	for _, tenancy := range tenancies {
		if grant := recorded[tenancy.Key]; grant != nil {
			grants = append(grants, *grant)
		}
	}
	return grants, nil
}

// takeUpAppGrants gives a new install those choices: installing an app again
// opens it to no one an organization left out.
func takeUpAppGrants(app core.App, install storedAppInstall, now int64) error {
	grants, err := appGrantsBefore(app, install.AppID, install.ID)
	if err != nil || len(grants) == 0 {
		return err
	}
	for _, grant := range grants {
		if err := putAppGrant(app, install.ID, grant, install.InstalledBy, now); err != nil {
			return err
		}
	}
	return recordAppAudit(app, install, "grants", install.InstalledBy, map[string]any{"grants": grants})
}

// appGrantsNarrowBefore is in how many tenancies installing an app that was
// here before leaves some of the people out, as they had it.
func appGrantsNarrowBefore(app core.App, appID string) (int, error) {
	grants, err := appGrantsBefore(app, appID, "")
	return len(slices.DeleteFunc(grants, func(grant appGrantWire) bool { return appGrantOn(grant) && grant.Everyone })), err
}
