package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A restricted member works with the people they share a place with,
// sharing and @mentioning only the members of the same teamspaces and pages:
// the people of their teamspaces (themselves or through a group), whoever
// may open a page shared with them — by its own shares and those above it,
// by account or group, its teamspace's people, a share with
// the whole workspace — as a guest's pages reach (pagePeopleReachSQL), and
// the workspace's owner. Only the people on the same pages' own shares were
// counted before: those who opened a page shared with them through its
// teamspace, a page above it or a group were found by no "@"
// ("geen resultaten" for two who had the page open).

// restrictedVisiblePeopleSQL selects, as user_id, the people a restricted
// member ({:readerId}) sees in the workspace ({:workspaceId}), read alone:
// a read that keeps them binds them (restrictedPeopleKept).
func restrictedVisiblePeopleSQL() string {
	// The pages shared with the reader, by account or a group they are in.
	mine := `SELECT [[my_share]].[[page_id]] FROM {{leafen_page_permissions}} [[my_share]]
		WHERE [[my_share]].[[workspace_id]] = {:workspaceId}
			AND (([[my_share]].[[principal_type]] = 'user' AND [[my_share]].[[principal_id]] = {:readerId})
				OR ([[my_share]].[[principal_type]] = 'group' AND [[my_share]].[[principal_id]] IN (
					` + workspaceGroupsOfSQL("{:workspaceId}", "{:readerId}") + `)))`
	return `
		SELECT [[workspace_owner]] AS [[user_id]] FROM {{leafen_workspaces}} WHERE [[id]] = {:workspaceId}
		UNION SELECT {:readerId}
		UNION SELECT [[peer]].[[principal_id]] FROM (` + teamspaceEffectiveMembersSQL() + `) [[peer]]
			WHERE [[peer]].[[teamspace_id]] IN (SELECT [[mine]].[[teamspace_id]] FROM (` + teamspaceEffectiveMembersSQL() + `) [[mine]]
				WHERE [[mine]].[[principal_id]] = {:readerId})
		UNION SELECT [[user_id]] FROM (` + pagePeopleReachUsersSQL(mine, "[[workspace]].[[workspace_owner]]") + `)`
}

// restrictedPeopleKept is the condition that keeps, of the people the
// expression names, those a restricted reader sees; "" for anyone else. The
// people are read first, alone, and bound to the read in params (which names
// its workspaceId and readerId) as their IDs: their reach is several
// recursive steps the database spells out afresh wherever a read names it,
// and a read naming it in more than one of its parts — the share window's
// members and colleagues — ran past the bound on one statement's tables
// ("VIEWs and/or subqueries nested too deep").
func restrictedPeopleKept(app core.App, params dbx.Params, restricted bool, person string) (string, error) {
	if !restricted {
		return "", nil
	}
	ids := []string{}
	err := app.DB().NewQuery(`SELECT DISTINCT [[user_id]] FROM (` + restrictedVisiblePeopleSQL() + `) WHERE [[user_id]] IS NOT NULL`).
		Bind(dbx.Params{"workspaceId": params["workspaceId"], "readerId": params["readerId"]}).Column(&ids)
	if err != nil {
		return "", err
	}
	visible, err := json.Marshal(ids)
	params["restrictedPeople"] = string(visible)
	return person + ` IN (SELECT [[value]] FROM json_each({:restrictedPeople}))`, err
}

// restrictedPeopleFilter narrows workspacePeopleSQL to the people a
// restricted reader sees (restrictedPeopleKept); nothing for anyone else.
func restrictedPeopleFilter(app core.App, params dbx.Params, restricted bool) (string, error) {
	kept, err := restrictedPeopleKept(app, params, restricted, "[[user]].[[id]]")
	if kept != "" {
		kept = ` AND ` + kept
	}
	return kept, err
}

// restrictedReaderSees is whether a restricted member shares a place with the person.
func restrictedReaderSees(app core.App, readerID, workspaceID, userID string) (bool, error) {
	var count int
	err := app.DB().NewQuery(`SELECT COUNT(*) FROM (` + restrictedVisiblePeopleSQL() + `) [[visible]] WHERE [[visible]].[[user_id]] = {:userId}`).
		Bind(dbx.Params{"readerId": readerID, "workspaceId": workspaceID, "userId": userID}).Row(&count)
	return count > 0, err
}

// peopleEmailShown is the address a reader is shown for a person in the
// workspace's people outside the share window — the "@" menu and person
// pickers, the people directory, a person's card, the members and guests
// lists, and the people an import named with whom they may be matched to. A
// guest or a restricted member (narrow) is shown only their own: they see
// the names of the people they share a place with (the person who shared a
// page with them by name in "@", no address on the row), but no one else's
// address — the share window's
// narrowing carried to every list of people.
func peopleEmailShown(narrow bool, readerID, personID, email string) string {
	if narrow && personID != readerID {
		return ""
	}
	return email
}

// findsByAddress says whether what a reader types finds a person by their
// address, as well as by their name: only where the reader is shown it.
// Found by an address they aren't told, a person would be told by it, a
// letter at a time — an app given names alone spelled out everyone's
// (2026-12-30). othersShown is whether they are shown others'
// addresses; their own they always are.
func findsByAddress(othersShown bool, readerID, personID string) bool {
	return othersShown || readerID != "" && personID == readerID
}

// findsByAddressSQL is findsByAddress in a read, of the person the
// expression names; params takes whom it asks of.
func findsByAddressSQL(person string, params dbx.Params, othersShown bool, readerID string) string {
	params["othersShown"], params["shownOwn"] = othersShown, readerID
	return `({:othersShown} OR ` + person + ` = {:shownOwn})`
}

// readerEmails says whose addresses a reader is shown among a workspace's
// people wherever it names them to an agent or an app — a mention, a
// comment's author, notion-get-users, the public API's users and people
// values — as their screen shows them (peopleEmailShown): everyone's while
// they are its owner or a full member, their own alone while they are a
// restricted member or only a guest of a page there; no one's when may is
// false (a token that may not read people's emails). Asked once, on the
// first person not the reader. A failure to tell shows no one else's and is
// kept in failed (nil keeps none).
func readerEmails(app core.App, may bool, readerID, workspaceID string, failed *error) func(userID string) bool {
	narrow, asked := false, false
	return func(userID string) bool {
		if !may || readerID == "" || userID == readerID {
			return may
		}
		if !asked {
			asked = true
			shown, err := othersEmailsShown(app, readerID, workspaceID)
			// dropped read: the narrower side — one not told shows no one else's address
			narrow = !shown
			if err != nil && failed != nil && *failed == nil {
				*failed = err
			}
		}
		return !narrow
	}
}

// othersEmailsShown says whether a reader is shown others' addresses among a
// workspace's people: its owner and full members, not a restricted member nor
// one who is only a guest of a page there.
func othersEmailsShown(app core.App, readerID, workspaceID string) (bool, error) {
	authorization, err := authorizeWorkspace(app, readerID, workspaceID, permissionWorkspaceRead)
	if isPermissionDenied(err) {
		return false, nil
	}
	return err == nil && !authorization.Restricted, err
}
