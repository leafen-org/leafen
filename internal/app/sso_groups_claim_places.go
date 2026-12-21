package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A signed-in person's places on their connection's claimed groups, matched
// to what the sign-in said (sso_groups_claim.go).

// placeClaimedGroups makes the person's claimed groups those named, in the
// sign-in's transaction: each of the groups found or made, their place on it
// given or kept for longer, and their places on the connection's other
// claimed groups taken away. What changed is kept in each group's record, and
// once in the server's audit log for the person; the organizations they are in
// hear of it only then.
func placeClaimedGroups(app core.App, settings ssoGroupsClaimSettings, userID string, names []string, now time.Time) error {
	at := now.UTC().UnixMilli()
	groups, err := claimedGroupsNamed(app, settings, names, at)
	if err != nil {
		return err
	}
	held := []struct {
		GroupID string `db:"group_id"`
		Name    string `db:"display_name"`
		Now     int    `db:"now"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[member]].[[group_id]], [[group]].[[display_name]], ` + companyGroupMemberKeptSQL("[[member]]") + ` AS [[now]]
		FROM {{leafen_company_group_members}} [[member]]
		JOIN {{leafen_company_groups}} [[group]] ON [[group]].[[id]] = [[member]].[[group_id]] AND [[member]].[[generation]] = [[group]].[[active_generation]]
		WHERE [[member]].[[user_id]] = {:user} AND [[group]].[[connection_id]] = {:connection} AND [[group]].[[source]] = 'claim' AND [[group]].[[deleted_at]] = 0`).
		Bind(dbx.Params{"user": userID, "connection": settings.ConnectionID}).All(&held); err != nil {
		return err
	}
	here := map[string]bool{}
	named, came, went := map[string]bool{}, []string{}, []string{}
	line := companyGroupChange{ConnectionID: settings.ConnectionID, Change: companyGroupLeft, Source: companyGroupChangeByExpiry}
	for _, place := range held {
		here[place.GroupID] = place.Now == 1
		if place.Now == 1 {
			continue
		}
		// One that ran out before the sweep came to it left by that, whatever this sign-in says.
		line.GroupID = place.GroupID
		if err := recordCompanyGroupPeople(app, line, []string{userID}, at); err != nil {
			return err
		}
	}
	line.Change, line.Source = companyGroupJoined, companyGroupChangeByClaim
	for _, group := range groups {
		named[group.ID] = true
		// A place that ran out is given anew, from now.
		if _, err := app.DB().NewQuery(`INSERT INTO {{leafen_company_group_members}} ([[group_id]], [[generation]], [[user_id]], [[created_at]], [[expires_at]])
			VALUES ({:group}, {:generation}, {:user}, {:at}, {:until})
			ON CONFLICT ([[group_id]], [[generation]], [[user_id]]) DO UPDATE SET [[expires_at]] = excluded.[[expires_at]],
				[[created_at]] = CASE WHEN {:here} THEN [[created_at]] ELSE excluded.[[created_at]] END`).Bind(dbx.Params{
			"here":  here[group.ID],
			"group": group.ID, "generation": group.Generation, "user": userID, "at": at, "until": settings.until(now),
		}).Execute(); err != nil {
			return err
		}
		if !here[group.ID] {
			came = append(came, group.ID)
			line.GroupID = group.ID
			if err := recordCompanyGroupPeople(app, line, []string{userID}, at); err != nil {
				return err
			}
		}
	}
	line.Change = companyGroupLeft
	for _, place := range held {
		if named[place.GroupID] {
			continue
		}
		if _, err := app.DB().Delete(companyGroupMembersTable, dbx.HashExp{"group_id": place.GroupID, "user_id": userID}).Execute(); err != nil {
			return err
		}
		if place.Now == 0 {
			continue
		}
		went = append(went, place.GroupID)
		line.GroupID = place.GroupID
		if err := recordCompanyGroupPeople(app, line, []string{userID}, at); err != nil {
			return err
		}
	}
	synced := append([]string{}, went...)
	for id := range named {
		synced = append(synced, id)
	}
	moved := append(append([]string{}, came...), went...)
	if err := companyGroupsSynced(app, synced, moved, at); err != nil {
		return err
	}
	if len(moved) == 0 {
		return nil
	}
	if err := insertServerAuditLine(app, "", "sso.claim.groups", settings.ConnectionID,
		fmt.Sprintf("user:%s (+%d -%d)", userID, len(came), len(went))); err != nil {
		return err
	}
	return companyPeopleChanged(app, []string{userID}, moved, at)
}

// companyGroupsSynced keeps that the groups' source matched them now, and for
// those whose list changed, that it did.
func companyGroupsSynced(app core.App, synced, changed []string, at int64) error {
	for _, each := range []struct {
		ids []string
		set string
	}{{synced, `[[synced_at]] = max([[synced_at]], {:at})`}, {changed, `[[updated_at]] = max([[updated_at]] + 1, {:at})`}} {
		if len(each.ids) == 0 {
			continue
		}
		ids, _ := json.Marshal(each.ids)
		if _, err := app.DB().NewQuery(`UPDATE {{leafen_company_groups}} SET ` + each.set + ` WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))`).
			Bind(dbx.Params{"ids": string(ids), "at": at}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// claimedGroupsNamed is the connection's group for each name a sign-in gave:
// the claimed one of that name or ID, whatever it is called now; else one the
// directory had sent by it, which the claim takes over with the directory
// off; else one made now. A name a group made by hand has, or another claimed
// group was given, is left to it and said.
func claimedGroupsNamed(app core.App, settings ssoGroupsClaimSettings, names []string, at int64) ([]claimedGroup, error) {
	groups := []claimedGroup{}
	if len(names) == 0 {
		return groups, nil
	}
	given, _ := json.Marshal(names)
	known := []claimedGroup{}
	if err := app.DB().NewQuery(`SELECT [[group]].[[id]], [[group]].[[source]], [[group]].[[display_name]], [[group]].[[external_id]], [[group]].[[active_generation]],
			EXISTS (SELECT 1 FROM {{leafen_scim_operations}} [[operation]] WHERE [[operation]].[[connection_id]] = [[group]].[[connection_id]]
				AND [[operation]].[[resource_id]] = [[group]].[[id]] AND [[operation]].[[status]] = 'pending') AS [[busy]]
		FROM {{leafen_company_groups}} [[group]]
		WHERE [[group]].[[connection_id]] = {:connection} AND [[group]].[[deleted_at]] = 0
			AND ([[group]].[[external_id]] IN (SELECT [[value]] FROM json_each({:names})) OR [[group]].[[display_name]] IN (SELECT [[value]] FROM json_each({:names})))
		ORDER BY [[group]].[[id]]`).Bind(dbx.Params{"connection": settings.ConnectionID, "names": string(given)}).All(&known); err != nil {
		return nil, err
	}
	find := func(is func(claimedGroup) bool) (claimedGroup, bool) {
		for _, group := range known {
			if is(group) {
				return group, true
			}
		}
		return claimedGroup{}, false
	}
	for _, name := range names {
		if group, found := find(func(group claimedGroup) bool {
			return group.Source == companyGroupSourceClaim && group.ExternalID == name
		}); found {
			groups = append(groups, group)
			continue
		}
		if group, found := find(func(group claimedGroup) bool {
			return group.Source == companyGroupSourceSCIM && group.Busy == 0 && (group.ExternalID == name || group.Name == name)
		}); found {
			group, err := claimSCIMGroup(app, settings.ConnectionID, group, name, at)
			if err != nil {
				return nil, err
			}
			groups = append(groups, group)
			continue
		}
		if _, taken := find(func(group claimedGroup) bool { return group.Name == name }); taken {
			if err := noteDirectoryProblem(app, settings.ConnectionID, ssoDirectorySourceClaim,
				ssoDirectoryProblem{Code: ssoProblemClaimNameTaken, Operation: settings.Claim, Detail: name}, at); err != nil {
				return nil, err
			}
			continue
		}
		group := claimedGroup{ID: core.GenerateDefaultRandomId(), Source: companyGroupSourceClaim, Name: name, ExternalID: name, Generation: 1}
		if _, err := app.DB().Insert(companyGroupsTable, dbx.Params{
			"id": group.ID, "connection_id": settings.ConnectionID, "source": group.Source, "display_name": name,
			"normalized_name": normalizedCompanyGroupName(name), "external_id": name, "active_generation": group.Generation,
			"current_payload_hash": "", "deleted_at": 0, "created_by": "", "created_at": at, "updated_at": at, "synced_at": at,
		}).Execute(); err != nil {
			return nil, err
		}
		if err := recordCompanyGroupChange(app, companyGroupChange{GroupID: group.ID, ConnectionID: settings.ConnectionID,
			Change: companyGroupMade, Source: companyGroupChangeByClaim, Detail: name}, at); err != nil {
			return nil, err
		}
		groups = append(groups, group)
	}
	return groups, nil
}

// claimSCIMGroup makes a group a connection's directory had sent the claim's,
// with the directory off: the same group goes on, with what was shared with
// it, its people given the claim's time from now (the sweep of places,
// company_group_expiry.go in the organization module), and found by the value
// the claim names it by.
func claimSCIMGroup(app core.App, connectionID string, group claimedGroup, name string, at int64) (claimedGroup, error) {
	if _, err := app.DB().NewQuery(`UPDATE {{leafen_company_groups}}
		SET [[source]] = 'claim', [[external_id]] = {:name}, [[current_payload_hash]] = '', [[updated_at]] = max([[updated_at]] + 1, {:at})
		WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": group.ID, "name": name, "at": at}).Execute(); err != nil {
		return group, err
	}
	if err := syncSCIMGroupListAccessInTransaction(context.Background(), app, connectionID, group.ID, group.ExternalID, "", true); err != nil {
		return group, err
	}
	group.Source, group.ExternalID = companyGroupSourceClaim, name
	return group, recordCompanyGroupChange(app, companyGroupChange{GroupID: group.ID, ConnectionID: connectionID,
		Change: companyGroupTakenOver, Source: companyGroupChangeByClaim}, at)
}

// normalizedCompanyGroupName is the name the lists are ordered by.
func normalizedCompanyGroupName(value string) string {
	return strings.ToLower(strings.Join(strings.Fields(value), " "))
}

// ssoGroupsClaimOf is how a connection's claim is set and how it stands: in
// use where it is on and the directory isn't, when a sign-in last said its
// groups, how many groups it fills, and what of late couldn't be taken.
func ssoGroupsClaimOf(app core.App, connectionID string) (ssoGroupsClaimResponse, error) {
	settings, err := readSSOGroupsClaimSettings(app, connectionID)
	if err != nil {
		return ssoGroupsClaimResponse{}, err
	}
	response := ssoGroupsClaimResponse{Enabled: settings.Enabled == 1, InUse: settings.inUse(), Claim: settings.Claim, Prefix: settings.Prefix,
		ValidDays: settings.ValidDays, Revision: settings.Revision}
	if response.LastReceivedAt, err = directoryReceivedAt(app, connectionID, ssoDirectorySourceClaim); err != nil {
		return response, err
	}
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_company_groups}} WHERE [[connection_id]] = {:connection} AND [[source]] = 'claim' AND [[deleted_at]] = 0`).
		Bind(dbx.Params{"connection": connectionID}).Row(&response.Groups); err != nil {
		return response, err
	}
	response.Problems, err = recentDirectoryProblems(app, connectionID, ssoDirectorySourceClaim, time.Now())
	return response, err
}
