package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What each person of a workspace set for themselves on its pages goes with
// them when it moves to another Leafen server: which pages, database pages
// and databases they follow and how, the discussions whose replies they
// turned off, and their favorites — and the rest of what is theirs alone
// (workspace_move_own_more.go). The bundle holds the content alone, and of
// these no more than what the one moving it set, so a page's own maker heard
// of no comment on it there (2026-12-30). They go as lines of the file beside
// the bundle (workspace_move_access_lines.go), by the account of the person
// where they come from. A person paired with an account there has them on it
// at once. Anyone else's are kept with the workspace by the ID it names them
// by, and become the member's they are matched with later
// (mapImportedPeoplePairs); a workspace that moves on takes those along. A
// guest who isn't paired is known there by the address its pages are shared
// with (workspace_move_guests.go), and so are these: the account that proved
// it has them, or has them once it does (admitVerifiedEmailInvitations).
// What the person set there themselves stays as they set it.

const (
	workspaceMoveOwnFollow           = "follow"
	workspaceMoveOwnDatabaseFollow   = "databaseFollow"
	workspaceMoveOwnRepliesOff       = "repliesOff"
	workspaceMoveOwnFavorite         = "favorite"
	workspaceMoveOwnDatabaseFavorite = "databaseFavorite"

	// workspaceMoveOwnALine is how many places a line holds.
	workspaceMoveOwnALine = 500

	// movedOwnSettingsJobKind is the kind of the ended record that keeps a
	// line's for someone not matched with an account yet, its cursor the ID
	// the workspace names them by. It never runs.
	movedOwnSettingsJobKind = "moved-own-settings"
)

// workspaceMoveOwnSettings is what one person set on some places.
type workspaceMoveOwnSettings struct {
	Person string `json:"person"`
	// Address is the email the workspace's pages are shared with them by, if any.
	Address string                  `json:"address,omitempty"`
	Places  []workspaceMoveOwnPlace `json:"places"`
	// Requests are what they wait for an answer to (workspace_move_requests.go), on lines of their own.
	Requests []workspaceMoveRequest `json:"requests,omitempty"`
}

type workspaceMoveOwnPlace struct {
	Kind   string `db:"kind" json:"kind"`
	PageID string `db:"page_id" json:"pageId"`
	// ObjectID is the database, the form or the discussion on the page, where Kind is of one.
	ObjectID string `db:"object_id" json:"objectId,omitempty"`
	// Level is how they follow it, or what they set, as its table keeps it.
	Level string `db:"level" json:"level,omitempty"`
	// At is when it was set, in Unix milliseconds; of a discussion, where they read it to.
	At int64 `db:"at" json:"at"`
}

// workspaceMoveOwnKinds read each kind: whose there are, and one person's
// after a place, by that person's index.
var workspaceMoveOwnKinds = []workspaceMoveOwnKind{
	{workspaceMoveOwnFollow,
		`SELECT [[user_id]] FROM {{leafen_page_notification_preferences}} WHERE [[workspace_id]] = {:workspace}`,
		`SELECT [[page_id]], '' AS [[object_id]], [[level]], [[updated_at]] AS [[at]], [[page_id]] AS [[key]] FROM {{leafen_page_notification_preferences}}
			WHERE [[user_id]] = {:person} AND [[workspace_id]] = {:workspace} AND [[level]] != '` + pageNotificationRepliesAndMentions + `' AND [[page_id]] > {:after}`},
	{workspaceMoveOwnDatabaseFollow,
		`SELECT [[user_id]] FROM {{leafen_database_notification_preferences}} WHERE [[workspace_id]] = {:workspace}`,
		`SELECT [[page_id]], [[container_id]] AS [[object_id]], [[level]], [[updated_at]] AS [[at]], [[container_id]] AS [[key]] FROM {{leafen_database_notification_preferences}}
			WHERE [[user_id]] = {:person} AND [[workspace_id]] = {:workspace} AND [[container_id]] > {:after}`},
	{workspaceMoveOwnRepliesOff,
		`SELECT [[state]].[[user_id]] FROM {{leafen_comments}} [[comment]] JOIN {{leafen_comment_thread_states}} [[state]] ON [[state]].[[comment_id]] = [[comment]].[[id]]
			WHERE [[comment]].[[workspace_id]] = {:workspace} AND [[state]].[[replies_muted]] = 1`,
		`SELECT [[comment]].[[page_id]], [[comment]].[[id]] AS [[object_id]], '' AS [[level]],
				CAST(ROUND((julianday([[state]].[[updated_at]]) - 2440587.5) * 86400000) AS INTEGER) AS [[at]], [[comment]].[[id]] AS [[key]]
			FROM {{leafen_comments}} [[comment]] JOIN {{leafen_comment_thread_states}} [[state]] ON [[state]].[[comment_id]] = [[comment]].[[id]] AND [[state]].[[user_id]] = {:person}
			WHERE [[comment]].[[workspace_id]] = {:workspace} AND [[state]].[[replies_muted]] = 1 AND [[comment]].[[id]] > {:after}`},
	{workspaceMoveOwnFavorite,
		`SELECT [[principal_id]] FROM {{leafen_page_favorites}} WHERE [[workspace_id]] = {:workspace} AND [[favorite]] = 1`,
		`SELECT [[page_id]], '' AS [[object_id]], '' AS [[level]], [[updated]] AS [[at]], [[page_id]] AS [[key]] FROM {{leafen_page_favorites}}
			WHERE [[principal_id]] = {:person} AND [[workspace_id]] = {:workspace} AND [[favorite]] = 1 AND [[page_id]] > {:after}`},
	{workspaceMoveOwnDatabaseFavorite,
		`SELECT [[principal_id]] FROM {{leafen_database_favorites}} WHERE [[workspace_id]] = {:workspace} AND [[favorite]] = 1`,
		`SELECT [[page_id]], [[container_id]] AS [[object_id]], '' AS [[level]], [[updated]] AS [[at]], [[container_id]] AS [[key]] FROM {{leafen_database_favorites}}
			WHERE [[principal_id]] = {:person} AND [[workspace_id]] = {:workspace} AND [[favorite]] = 1 AND [[container_id]] > {:after}`},
}

// writeWorkspaceMoveOwnSettings reads them on the old server, a person at a
// time, and then what an earlier move brought here of people not matched yet.
func writeWorkspaceMoveOwnSettings(app core.App, workspaceID string, write func(workspaceMoveAccessLine) error) error {
	addresses, err := workspaceMoveShareAddresses(app, workspaceID)
	if err != nil {
		return err
	}
	for _, kind := range slices.Concat(workspaceMoveOwnKinds, workspaceMoveOwnMoreKinds()) {
		people := []string{}
		if err := app.DB().NewQuery(`SELECT DISTINCT * FROM (` + kind.people + `) ORDER BY 1`).
			Bind(dbx.Params{"workspace": workspaceID}).Column(&people); err != nil {
			return err
		}
		for _, person := range people {
			line := &workspaceMoveOwnSettings{Person: person, Address: addresses[person]}
			flush := func() error {
				if len(line.Places) == 0 {
					return nil
				}
				err := write(workspaceMoveAccessLine{OwnSettings: line})
				line = &workspaceMoveOwnSettings{Person: person, Address: addresses[person]}
				return err
			}
			if err := eachWorkspaceMoveAccessWindow(app, kind.places+` ORDER BY [[key]] LIMIT {:limit}`,
				dbx.Params{"workspace": workspaceID, "person": person, "limit": workspaceMoveAccessReadBatch},
				func(row *workspaceMoveAccessRow[workspaceMoveOwnPlace]) error {
					row.Row.Kind = kind.kind
					line.Places = append(line.Places, row.Row)
					if len(line.Places) < workspaceMoveOwnALine {
						return nil
					}
					return flush()
				}); err != nil {
				return err
			}
			if err := flush(); err != nil {
				return err
			}
		}
	}
	kept, err := keptMovedOwnSettings(app, workspaceID)
	if err != nil {
		return err
	}
	for _, record := range kept {
		if len(record.settings.Requests) > 0 {
			continue
		}
		if err := write(workspaceMoveAccessLine{OwnSettings: &record.settings}); err != nil {
			return err
		}
	}
	return nil
}

// workspaceMoveShareAddresses are the emails the workspace's pages are shared
// with, by the account that proved each.
func workspaceMoveShareAddresses(app core.App, workspaceID string) (map[string]string, error) {
	proven := []struct {
		UserID string `db:"user_id"`
		Email  string `db:"email"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[address]].[[user_id]], [[address]].[[email]] FROM {{leafen_account_emails}} [[address]]
		WHERE [[address]].[[email]] IN (SELECT lower(trim([[principal_id]])) FROM {{leafen_page_permissions}} WHERE [[workspace_id]] = {:workspace} AND [[principal_type]] = 'email')
			AND ` + provenAccountEmailInSQL("[[address]].", "{:workspace}") + ` ORDER BY [[address]].[[email]] DESC`).
		Bind(dbx.Params{"workspace": workspaceID}).All(&proven); err != nil {
		return nil, err
	}
	addresses := map[string]string{}
	for _, address := range proven {
		addresses[address.UserID] = address.Email
	}
	return addresses, nil
}

// ownSettings puts a line of them in on the new server: on the account its
// person was paired with or that proved their address, or kept by the ID the
// workspace names them by and that address. Someone the move names by neither
// has none here.
func (rules *workspaceMoveRulesIn) ownSettings(settings workspaceMoveOwnSettings) error {
	if len(settings.Places)+len(settings.Requests) == 0 {
		return nil
	}
	if err := rules.requestsHere(settings.Requests); err != nil {
		return err
	}
	person, address := rules.here[settings.Person], rules.guests[settings.Person]
	if rules.accounts[person] {
		return putWorkspaceMoveOwnSettings(rules.app, rules.workspaceID, person, settings)
	}
	if address == "" {
		address = normalizePageShareEmail(settings.Address)
	}
	if address != "" {
		account, err := pageShareEmailAccount(rules.app, rules.workspaceID, address)
		if err != nil {
			return err
		}
		if account != "" {
			return putWorkspaceMoveOwnSettings(rules.app, rules.workspaceID, account, settings)
		}
	}
	if !validImportedPeopleSourceID(person) {
		if person = ""; address == "" {
			return nil
		}
	}
	encoded, err := json.Marshal(workspaceMoveOwnSettings{Person: person, Address: address, Places: settings.Places, Requests: settings.Requests})
	if err != nil {
		return err
	}
	// The same line, put in again, is the same record.
	sum := sha256.Sum256([]byte(rules.workspaceID + "|" + string(encoded)))
	id := hex.EncodeToString(sum[:])[:15]
	_, err = rules.app.DB().NewQuery(`
		INSERT OR IGNORE INTO {{leafen_jobs}} ([[id]], [[owner]], [[workspace_id]], [[request_id]], [[request_hash]], [[kind]], [[page_id]], [[status]],
			[[error_code]], [[not_before]], [[created]], [[updated]], [[payload_json]], [[cursor]])
		VALUES ({:id}, {:owner}, {:workspace}, {:request}, '', {:kind}, '', {:status}, '', 0, {:now}, {:now}, {:payload}, {:person})`).
		Bind(dbx.Params{"id": id, "owner": rules.ownerID, "workspace": rules.workspaceID, "request": movedOwnSettingsJobKind + ":" + id,
			"kind": movedOwnSettingsJobKind, "status": durableJobStatusCompleted, "now": rules.now, "payload": string(encoded), "person": person}).Execute()
	return err
}

// putWorkspaceMoveOwnSettings gives an account what it set and asks what it waits for.
func putWorkspaceMoveOwnSettings(app core.App, workspaceID, userID string, settings workspaceMoveOwnSettings) error {
	if len(settings.Places) > 0 {
		if err := putWorkspaceMoveOwnPlaces(app, workspaceID, userID, settings.Places); err != nil {
			return err
		}
	}
	return askMovedRequests(app, workspaceID, userID, settings.Requests)
}

// putWorkspaceMoveOwnPlaces sets them for an account, on the places of the
// workspace that are here; one it has set already stays.
func putWorkspaceMoveOwnPlaces(app core.App, workspaceID, userID string, places []workspaceMoveOwnPlace) error {
	encoded, err := json.Marshal(places)
	if err != nil {
		return err
	}
	place := func(name string) string { return `json_extract([[place]].[[value]], '$.` + name + `')` }
	// CROSS JOIN keeps to this order: each place finds its page by ID, where
	// the planner would read every page of the workspace for each.
	from := func(kind string) string {
		return ` FROM json_each({:places}) AS [[place]] CROSS JOIN {{users}} AS [[person]] ON [[person]].[[id]] = {:person}
			CROSS JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = ` + place("pageId") + ` AND [[page]].[[workspace]] = {:workspace} AND ` + place("kind") + ` = '` + kind + `'`
	}
	database := ` CROSS JOIN {{leafen_database_containers}} AS [[object]] ON [[object]].[[id]] = ` + place("objectId") + ` AND [[object]].[[page_id]] = [[page]].[[id]]`
	at := `max(CAST(COALESCE(` + place("at") + `, 0) AS INTEGER), 0)`
	// A favorite's first revision, as if it were added here.
	favorite := `{:workspace}, [[person]].[[id]], 1, 1, 'workspace-move', '` + pageFavoriteRequestHash(pageFavoriteMutationInput{Favorite: true}) + `', ` + at
	for _, statement := range slices.Concat(workspaceMoveOwnMoreOnPages(from, database, at), []string{
		`INSERT INTO {{leafen_page_notification_preferences}} ([[page_id]], [[user_id]], [[workspace_id]], [[level]], [[updated_at]])
			SELECT [[page]].[[id]], [[person]].[[id]], {:workspace}, ` + place("level") + `, ` + at + from(workspaceMoveOwnFollow) + `
			WHERE ` + place("level") + ` IN ('` + pageNotificationAllComments + `', '` + databaseRowNotificationAllUpdates + `', '` + databaseRowNotificationImportantUpdates + `')
			ON CONFLICT ([[page_id]], [[user_id]]) DO NOTHING`,
		`INSERT INTO {{leafen_database_notification_preferences}} ([[container_id]], [[page_id]], [[user_id]], [[workspace_id]], [[level]], [[updated_at]])
			SELECT [[object]].[[id]], [[page]].[[id]], [[person]].[[id]], {:workspace}, '` + pageNotificationAllComments + `', ` + at + from(workspaceMoveOwnDatabaseFollow) + database + `
			WHERE ` + place("level") + ` = '` + pageNotificationAllComments + `'
			ON CONFLICT ([[container_id]], [[user_id]]) DO NOTHING`,
		`INSERT INTO {{leafen_comment_thread_states}} ([[comment_id]], [[user_id]], [[replies_muted]], [[marked_unread]], [[updated_at]])
			SELECT [[object]].[[id]], [[person]].[[id]], 1, 0, strftime('%Y-%m-%dT%H:%M:%fZ', ` + at + ` / 1000.0, 'unixepoch')` + from(workspaceMoveOwnRepliesOff) + `
				CROSS JOIN {{leafen_comments}} AS [[object]] ON [[object]].[[id]] = ` + place("objectId") + ` AND [[object]].[[workspace_id]] = {:workspace}
			WHERE TRUE ON CONFLICT ([[comment_id]], [[user_id]]) DO NOTHING`,
		`INSERT INTO {{leafen_page_favorites}} ([[page_id]], [[workspace_id]], [[principal_id]], [[favorite]], [[revision]], [[last_request_id]], [[last_request_hash]], [[updated]])
			SELECT [[page]].[[id]], ` + favorite + from(workspaceMoveOwnFavorite) + `
			WHERE TRUE ON CONFLICT ([[page_id]], [[principal_id]]) DO NOTHING`,
		`INSERT INTO {{leafen_database_favorites}} ([[container_id]], [[page_id]], [[workspace_id]], [[principal_id]], [[favorite]], [[revision]], [[last_request_id]], [[last_request_hash]], [[updated]])
			SELECT [[object]].[[id]], [[page]].[[id]], ` + favorite + from(workspaceMoveOwnDatabaseFavorite) + database + `
			WHERE TRUE ON CONFLICT ([[container_id]], [[principal_id]]) DO NOTHING`,
	}) {
		if _, err := app.DB().NewQuery(statement).Bind(dbx.Params{"places": string(encoded), "person": userID, "workspace": workspaceID}).Execute(); err != nil {
			return err
		}
	}
	return putWorkspaceMoveOwnMore(app, workspaceID, userID, places)
}

// keptMovedOwnSetting is a line's kept for someone not matched yet, by its record.
type keptMovedOwnSetting struct {
	id, workspaceID string
	settings        workspaceMoveOwnSettings
}

// keptMovedOwnSettings are those a workspace keeps, in the order they came.
func keptMovedOwnSettings(app core.App, workspaceID string) ([]keptMovedOwnSetting, error) {
	return readKeptMovedOwnSettings(app, `[[kept]].[[workspace_id]] = {:workspace}`, dbx.Params{"workspace": workspaceID})
}

func readKeptMovedOwnSettings(app core.App, where string, params dbx.Params) ([]keptMovedOwnSetting, error) {
	rows := []struct {
		ID          string `db:"id"`
		WorkspaceID string `db:"workspace_id"`
		Payload     string `db:"payload_json"`
	}{}
	params["kind"], params["status"] = movedOwnSettingsJobKind, durableJobStatusCompleted
	if err := app.DB().NewQuery(`SELECT [[kept]].[[id]], [[kept]].[[workspace_id]], [[kept]].[[payload_json]] FROM {{leafen_jobs}} AS [[kept]]
		WHERE ` + where + ` AND [[kept]].[[kind]] = {:kind} AND [[kept]].[[status]] = {:status} ORDER BY [[kept]].[[created]], [[kept]].[[id]]`).
		Bind(params).All(&rows); err != nil {
		return nil, err
	}
	kept := make([]keptMovedOwnSetting, 0, len(rows))
	for _, row := range rows {
		record := keptMovedOwnSetting{id: row.ID, workspaceID: row.WorkspaceID}
		if err := json.Unmarshal([]byte(row.Payload), &record.settings); err != nil {
			return nil, err
		}
		kept = append(kept, record)
	}
	return kept, nil
}

// giveMovedOwnSettings makes what is kept of the people matched (the ID the
// workspace names them by to the member) the member's own.
func giveMovedOwnSettings(app core.App, workspaceID string, pairs map[string]string) error {
	kept, err := keptMovedOwnSettings(app, workspaceID)
	if err != nil {
		return err
	}
	for _, record := range kept {
		if member := pairs[record.settings.Person]; member != "" {
			if err := giveMovedOwnSetting(app, record, member); err != nil {
				return err
			}
		}
	}
	return nil
}

// giveMovedOwnSettingsByAddress makes what is kept by an address the account
// has proved its own: in the workspaces that share a page with it, and of
// someone none of a workspace's people, in any.
func giveMovedOwnSettingsByAddress(app core.App, user *core.Record) error {
	if user == nil {
		return nil
	}
	kept, err := readKeptMovedOwnSettings(app, `[[kept]].[[workspace_id]] IN (SELECT [[id]] FROM {{`+workspacesCollection+`}})
		AND ([[kept]].[[cursor]] = '' OR [[kept]].[[workspace_id]] IN (SELECT [[share]].[[workspace_id]] FROM {{leafen_page_permissions}} [[share]]
			WHERE [[share]].[[principal_type]] = 'email' AND `+accountShareEmailSQL("[[share]]", "userId")+`))
		AND `+accountEmailInWorkspaceSQL(`json_extract([[kept]].[[payload_json]], '$.address')`, "[[kept]].[[workspace_id]]", "userId"),
		dbx.Params{"userId": user.Id})
	if err != nil {
		return err
	}
	for _, record := range kept {
		if err := giveMovedOwnSetting(app, record, user.Id); err != nil {
			return err
		}
	}
	return nil
}

func giveMovedOwnSetting(app core.App, record keptMovedOwnSetting, userID string) error {
	if err := putWorkspaceMoveOwnSettings(app, record.workspaceID, userID, record.settings); err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`DELETE FROM {{leafen_jobs}} WHERE [[id]] = {:id} AND [[kind]] = {:kind}`).
		Bind(dbx.Params{"id": record.id, "kind": movedOwnSettingsJobKind}).Execute(); err != nil {
		return err
	}
	wakeAfterCommit(app, func() {
		noteFavoriteChanges(record.workspaceID, userID)
		for _, place := range record.settings.Places {
			if place.Kind == workspaceMoveOwnSidebar {
				noteSidebarLayoutChanges(record.workspaceID, userID, place.At)
			}
		}
	})
	return nil
}
