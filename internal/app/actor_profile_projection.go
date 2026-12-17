package app

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

type storedCanonicalActorProfile struct {
	UserID      string `db:"user_id"`
	DisplayName string `db:"display_name"`
	Avatar      string `db:"avatar"`
	Revision    int    `db:"revision"`
}

// actorProfileWindow is how many people one query of
// readCanonicalActorProfiles names.
const actorProfileWindow = 200

// readCanonicalActorProfiles projects only the identities already present in
// one authorized response. The users record stays the sole writable
// authority; missing identities are omitted rather than replaced by a mirror.
// An app's own account is marked App: every screen naming who did something
// names it as a connection is — its name alone, never "〈name〉님", on a
// connection's face — as the page's history marks it "(앱)".
// A person a workspace keeps by name, with no account here — a Notion
// migration's person or integration matched to no member, a workspace move's
// person not paired — is named by the name kept for them, as their mentions
// and person values are (keptActorProfiles): in a page's history, on a
// reaction they made (2026-12-02: a moved reaction by someone not paired
// named no one).
func readCanonicalActorProfiles(app core.App, actorIDs []string) ([]commentActorProfile, error) {
	unique := make(map[string]struct{}, len(actorIDs))
	for _, actorID := range actorIDs {
		if actorID != "" {
			unique[actorID] = struct{}{}
		}
	}
	ordered := make([]string, 0, len(unique))
	for actorID := range unique {
		ordered = append(ordered, actorID)
	}
	sort.Strings(ordered)
	profiles := []commentActorProfile{}
	if len(ordered) == 0 {
		return profiles, nil
	}
	// A response names as many people as its lines hold — one permission
	// line of a page shared with hundreds names each of them — so they are
	// read a window at a time, each query of a bounded size, and a long
	// list is named whole rather than refused.
	known := make(map[string]bool, len(ordered))
	for start := 0; start < len(ordered); start += actorProfileWindow {
		window := ordered[start:min(start+actorProfileWindow, len(ordered))]
		params := dbx.Params{}
		placeholders := make([]string, len(window))
		for index, actorID := range window {
			key := fmt.Sprintf("actor%d", index)
			params[key], placeholders[index] = actorID, "{:"+key+"}"
		}
		rows := []storedCanonicalActorProfile{}
		if err := app.DB().NewQuery(`
			SELECT [[user]].[[id]] AS [[user_id]], [[user]].[[name]] AS [[display_name]],
				[[user]].[[profile_avatar]] AS [[avatar]], [[profile]].[[revision]]
			FROM {{users}} [[user]]
			JOIN {{leafen_account_profile_state}} [[profile]]
				ON [[profile]].[[user_id]]=[[user]].[[id]]
			WHERE [[user]].[[id]] IN (` + strings.Join(placeholders, ",") + `)
			ORDER BY [[user]].[[id]]
		`).Bind(params).All(&rows); err != nil {
			return nil, err
		}
		apps, err := integrationAccountUsers(app, window)
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			known[row.UserID] = true
			profiles = append(profiles, commentActorProfile{
				UserID: row.UserID, DisplayName: row.DisplayName,
				Avatar: row.Avatar, Revision: row.Revision, App: apps[row.UserID],
			})
		}
	}
	kept, err := keptActorProfiles(app, ordered, known)
	if err != nil {
		return nil, err
	}
	return append(profiles, kept...), nil
}

// keptActorProfiles names the people among actorIDs that no account is but a
// workspace keeps by name, an integration as an app is named. An ID names
// one person wherever it is kept: a Notion person's ID is theirs, a stand-in's
// the moved person's on their old server.
func keptActorProfiles(app core.App, actorIDs []string, known map[string]bool) ([]commentActorProfile, error) {
	wanted := []string{}
	for _, actorID := range actorIDs {
		if !known[actorID] && validImportedPeopleSourceID(actorID) {
			wanted = append(wanted, actorID)
		}
	}
	profiles := []commentActorProfile{}
	if len(wanted) == 0 {
		return profiles, nil
	}
	encoded, err := json.Marshal(wanted)
	if err != nil {
		return nil, err
	}
	moved := ""
	if tableKnown(app, "leafen_workspace_moved_people") {
		moved = ` UNION ALL SELECT [[person_id]], [[name]], '' FROM {{leafen_workspace_moved_people}}
			WHERE [[name]] != '' AND [[person_id]] IN (SELECT [[value]] FROM json_each({:ids}))`
	}
	rows := []struct {
		ID   string `db:"id"`
		Name string `db:"name"`
		Kind string `db:"kind"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[kept]].[[id]], MIN([[kept]].[[name]]) AS [[name]], MIN([[kept]].[[kind]]) AS [[kind]] FROM (
			SELECT [[source_id]] AS [[id]], [[display_name]] AS [[name]], [[kind]] FROM {{leafen_notion_imported_people}}
			WHERE [[display_name]] != '' AND [[source_id]] IN (SELECT [[value]] FROM json_each({:ids}))` + moved + `
		) [[kept]] GROUP BY [[kept]].[[id]] ORDER BY [[kept]].[[id]]
	`).Bind(dbx.Params{"ids": string(encoded)}).All(&rows); err != nil {
		return nil, err
	}
	for _, row := range rows {
		known[row.ID] = true
		profiles = append(profiles, commentActorProfile{UserID: row.ID, DisplayName: row.Name, App: row.Kind == notionMigrationPersonIntegration})
	}
	return profiles, nil
}
