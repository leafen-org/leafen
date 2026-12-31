package app

import (
	"cmp"
	"encoding/json"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What else each person set for themselves goes with them in a move to
// another server (workspace_move_own_settings.go), beside what they follow and
// their favorites: their favorite forms, which pages and databases keep their
// visits out of who viewed them, the locked pages open to them alone, and,
// of the workspace as a whole, their sidebar, "내 작업" — what it gathers from
// and how it shows it —, whether others see their visits at all, and their
// profile there: what they wrote about themselves, its cover, and where an
// agent keeps what it remembers for them. Someone who had asked not to be
// listed among a page's viewers was listed on the new server from their first
// visit on.

const (
	workspaceMoveOwnFormFavorite     = "formFavorite"
	workspaceMoveOwnPageUnlisted     = "pageUnlisted"
	workspaceMoveOwnDatabaseUnlisted = "databaseUnlisted"
	workspaceMoveOwnUnlocked         = "unlocked"
	workspaceMoveOwnSidebar          = "sidebar"
	workspaceMoveOwnTaskSources      = "taskSources"
	workspaceMoveOwnTaskViews        = "taskViews"
	workspaceMoveOwnVisitsUnlisted   = "visitsUnlisted"
	workspaceMoveOwnProfileSettings  = "profile"
)

// workspaceMoveOwnProfile is a person's profile in a workspace, as a place's Level.
type workspaceMoveOwnProfile struct {
	About          string `json:"about,omitempty"`
	Cover          string `json:"cover,omitempty"`
	CoverPosition  int    `json:"coverPosition"`
	MemoryPage     string `json:"memoryPage,omitempty"`
	MemoryDatabase string `json:"memoryDatabase,omitempty"`
}

type workspaceMoveOwnKind struct{ kind, people, places string }

// workspaceMoveOwnMoment is a moment kept as text, as a place's time.
func workspaceMoveOwnMoment(column string) string {
	return `CAST(ROUND((julianday(` + column + `) - 2440587.5) * 86400000) AS INTEGER)`
}

// workspaceMoveOwnMoreKinds read them as workspaceMoveOwnKinds does: one of
// the workspace as a whole is one place of no page, what was set its Level.
func workspaceMoveOwnMoreKinds() []workspaceMoveOwnKind {
	unlisted := func(kind, table, object, key string) workspaceMoveOwnKind {
		return workspaceMoveOwnKind{kind,
			`SELECT [[user_id]] FROM {{` + table + `}} WHERE [[workspace_id]] = {:workspace}`,
			`SELECT [[page_id]], ` + object + ` AS [[object_id]], '' AS [[level]], ` + workspaceMoveOwnMoment("[[created_at]]") + ` AS [[at]], ` + key + ` AS [[key]] FROM {{` + table + `}}
				WHERE [[user_id]] = {:person} AND [[workspace_id]] = {:workspace} AND ` + key + ` > {:after}`}
	}
	whole := func(kind, table, person, level, at, where string) workspaceMoveOwnKind {
		return workspaceMoveOwnKind{kind,
			`SELECT [[` + person + `]] FROM {{` + table + `}} WHERE [[workspace_id]] = {:workspace}` + where,
			`SELECT '' AS [[page_id]], '' AS [[object_id]], ` + level + ` AS [[level]], ` + at + ` AS [[at]], 'whole' AS [[key]] FROM {{` + table + `}}
				WHERE [[` + person + `]] = {:person} AND [[workspace_id]] = {:workspace} AND 'whole' > {:after}` + where}
	}
	return []workspaceMoveOwnKind{
		{workspaceMoveOwnFormFavorite,
			`SELECT [[owner_id]] FROM {{leafen_form_favorites}} WHERE [[workspace_id]] = {:workspace}`,
			`SELECT [[link]].[[page_id]], [[link]].[[view_id]] AS [[object_id]], '' AS [[level]], [[favorite]].[[updated_at]] AS [[at]], [[link]].[[id]] AS [[key]]
				FROM {{leafen_form_favorites}} [[favorite]] JOIN {{leafen_form_links}} [[link]] ON [[link]].[[id]] = [[favorite]].[[form_link_id]]
				WHERE [[favorite]].[[owner_id]] = {:person} AND [[favorite]].[[workspace_id]] = {:workspace} AND [[link]].[[id]] > {:after}`},
		unlisted(workspaceMoveOwnPageUnlisted, "leafen_page_analytics_page_opt_outs", "''", "[[page_id]]"),
		unlisted(workspaceMoveOwnDatabaseUnlisted, "leafen_database_analytics_opt_outs", "[[container_id]]", "[[container_id]]"),
		{workspaceMoveOwnUnlocked,
			`SELECT [[principal_id]] FROM {{leafen_page_lock_unlocks}} WHERE [[workspace_id]] = {:workspace}`,
			`SELECT [[page_id]], '' AS [[object_id]], '' AS [[level]], [[created_at]] AS [[at]], [[page_id]] AS [[key]] FROM {{leafen_page_lock_unlocks}}
				WHERE [[principal_id]] = {:person} AND [[workspace_id]] = {:workspace} AND [[page_id]] > {:after}`},
		whole(workspaceMoveOwnSidebar, "leafen_sidebar_layouts", "owner_id", "[[layout]]", "[[updated_at]]", ""),
		whole(workspaceMoveOwnTaskSources, "leafen_my_task_sources", "owner_id", "[[sources]]", "[[updated_at]]", ""),
		whole(workspaceMoveOwnTaskViews, "leafen_my_task_views", "owner_id", "[[views]]", "[[updated_at]]", ""),
		whole(workspaceMoveOwnVisitsUnlisted, "leafen_page_analytics_member_preferences", "user_id", "''", workspaceMoveOwnMoment("[[updated_at]]"),
			` AND [[identified_history_enabled]] = 0`),
		whole(workspaceMoveOwnProfileSettings, "leafen_workspace_person_profiles", "user_id",
			`json_object('about', [[about]], 'cover', [[cover]], 'coverPosition', [[cover_position]], 'memoryPage', [[memory_page_id]], 'memoryDatabase', [[memory_database_id]])`,
			"[[updated_at]]", ""),
	}
}

// workspaceMoveOwnMoreOnPages puts those of a page in, one statement each, as
// putWorkspaceMoveOwnPlaces does: from gives the places of a kind with the
// person and the page, at when each was set.
func workspaceMoveOwnMoreOnPages(from func(kind string) string, database, at string) []string {
	moment := `strftime('%Y-%m-%dT%H:%M:%fZ', ` + at + ` / 1000.0, 'unixepoch')`
	return []string{
		`INSERT INTO {{leafen_page_analytics_page_opt_outs}} ([[workspace_id]], [[page_id]], [[user_id]], [[created_at]])
			SELECT {:workspace}, [[page]].[[id]], [[person]].[[id]], ` + moment + from(workspaceMoveOwnPageUnlisted) + `
			WHERE TRUE ON CONFLICT DO NOTHING`,
		`INSERT INTO {{leafen_database_analytics_opt_outs}} ([[workspace_id]], [[container_id]], [[page_id]], [[user_id]], [[created_at]])
			SELECT {:workspace}, [[object]].[[id]], [[page]].[[id]], [[person]].[[id]], ` + moment + from(workspaceMoveOwnDatabaseUnlisted) + database + `
			WHERE TRUE ON CONFLICT DO NOTHING`,
		`INSERT INTO {{leafen_page_lock_unlocks}} ([[page_id]], [[principal_id]], [[workspace_id]], [[created_at]])
			SELECT [[page]].[[id]], [[person]].[[id]], {:workspace}, ` + at + from(workspaceMoveOwnUnlocked) + `
			WHERE TRUE ON CONFLICT DO NOTHING`,
	}
}

// putWorkspaceMoveOwnMore puts the rest in for an account: its favorite forms
// and what it set of the workspace as a whole, each where it has none there
// yet. A layout or views this server doesn't take are left out.
func putWorkspaceMoveOwnMore(app core.App, workspaceID, userID string, places []workspaceMoveOwnPlace) error {
	for _, place := range places {
		params := dbx.Params{"person": userID, "workspace": workspaceID, "level": place.Level, "at": max(place.At, 0)}
		statement := ""
		switch place.Kind {
		case workspaceMoveOwnFormFavorite:
			link, found, err := movedFormLink(app, workspaceID, place.PageID, place.ObjectID)
			if err != nil {
				return err
			}
			if !found {
				continue
			}
			params["link"] = link
			statement = `INSERT INTO {{leafen_form_favorites}} ([[owner_id]], [[workspace_id]], [[form_link_id]], [[updated_at]])
				SELECT [[id]], {:workspace}, {:link}, {:at} FROM {{users}} WHERE [[id]] = {:person} ON CONFLICT DO NOTHING`
		case workspaceMoveOwnSidebar:
			layout := sidebarLayoutWire{}
			if json.Unmarshal([]byte(place.Level), &layout) != nil || !validSidebarLayout(layout) {
				continue
			}
			statement = workspaceMoveOwnWholeSQL("leafen_sidebar_layouts", "layout")
		case workspaceMoveOwnTaskSources:
			statement = workspaceMoveOwnWholeSQL("leafen_my_task_sources", "sources")
		case workspaceMoveOwnTaskViews:
			views, err := movedTaskViews(app, workspaceID, place.Level)
			if err != nil {
				return err
			}
			params["level"] = views
			statement = workspaceMoveOwnWholeSQL("leafen_my_task_views", "views")
		case workspaceMoveOwnVisitsUnlisted:
			statement = `INSERT INTO {{leafen_page_analytics_member_preferences}} ([[workspace_id]], [[user_id]], [[identified_history_enabled]], [[updated_at]])
				SELECT {:workspace}, [[id]], 0, strftime('%Y-%m-%dT%H:%M:%fZ', {:at} / 1000.0, 'unixepoch') FROM {{users}} WHERE [[id]] = {:person} ON CONFLICT DO NOTHING`
		case workspaceMoveOwnProfileSettings:
			if err := putMovedProfile(app, workspaceID, userID, place); err != nil {
				return err
			}
			continue
		default:
			continue
		}
		if _, err := app.DB().NewQuery(statement).Bind(params).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// workspaceMoveOwnWholeSQL keeps a person's own JSON of a workspace, where
// they keep none and the table takes it.
func workspaceMoveOwnWholeSQL(table, column string) string {
	return `INSERT OR IGNORE INTO {{` + table + `}} ([[owner_id]], [[workspace_id]], [[` + column + `]], [[updated_at]])
		SELECT [[id]], {:workspace}, {:level}, {:at} FROM {{users}} WHERE [[id]] = {:person} AND json_valid({:level})`
}

// movedCover is a cover as it is on this server: none where it is a file that
// didn't come, as no page of the workspace shows it.
func movedCover(app core.App, workspaceID, cover string) (string, error) {
	fileID, managed := productFilePresentationID(cover)
	if !managed {
		return cover, nil
	}
	here := false
	err := app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_files}} WHERE [[id]] = {:id} AND [[workspace]] = {:workspace})`).
		Bind(dbx.Params{"id": fileID, "workspace": workspaceID}).Row(&here)
	if err != nil || !here {
		return "", err
	}
	return cover, nil
}

// movedTaskViews are the views of "내 작업" as another server keeps them,
// without a cover whose file didn't come.
func movedTaskViews(app core.App, workspaceID, level string) (string, error) {
	views := []map[string]any{}
	if json.Unmarshal([]byte(level), &views) != nil || len(views) == 0 {
		return level, nil
	}
	config, _ := views[0]["config"].(map[string]any)
	cover, _ := config["myTasksCover"].(string)
	if cover == "" {
		return level, nil
	}
	if kept, err := movedCover(app, workspaceID, cover); err != nil || kept != "" {
		return level, err
	}
	delete(config, "myTasksCover")
	delete(config, "myTasksCoverPosition")
	encoded, err := json.Marshal(views)
	return string(encoded), err
}

// putMovedProfile gives a person the profile they had, each part of it that
// they haven't written there themselves.
func putMovedProfile(app core.App, workspaceID, userID string, place workspaceMoveOwnPlace) error {
	profile := workspaceMoveOwnProfile{}
	if json.Unmarshal([]byte(place.Level), &profile) != nil {
		return nil
	}
	cover, err := movedCover(app, workspaceID, profile.Cover)
	if err != nil || profile.About == "" && cover == "" && profile.MemoryPage == "" && profile.MemoryDatabase == "" {
		return err
	}
	unset := func(column string) string {
		return `[[` + column + `]] = CASE WHEN [[` + column + `]] = '' THEN excluded.[[` + column + `]] ELSE [[` + column + `]] END`
	}
	result, err := app.DB().NewQuery(`
		INSERT INTO {{leafen_workspace_person_profiles}} ([[workspace_id]], [[user_id]], [[about]], [[updated_at]], [[cover]], [[cover_position]], [[memory_page_id]], [[memory_database_id]])
		SELECT {:workspace}, [[id]], {:about}, {:at}, {:cover}, {:position}, {:page}, {:database} FROM {{users}}
		WHERE [[id]] = {:person} AND length({:about}) <= 2000 AND length({:cover}) <= 8192 AND {:position} BETWEEN 0 AND 100
		ON CONFLICT ([[workspace_id]], [[user_id]]) DO UPDATE SET
			[[cover_position]] = CASE WHEN [[cover]] = '' THEN excluded.[[cover_position]] ELSE [[cover_position]] END,
			` + unset("about") + `, ` + unset("cover") + `, ` + unset("memory_page_id") + `, ` + unset("memory_database_id")).
		Bind(dbx.Params{"workspace": workspaceID, "person": userID, "about": profile.About, "at": max(place.At, 1), "cover": cover,
			"position": profile.CoverPosition, "page": profile.MemoryPage, "database": profile.MemoryDatabase}).Execute()
	if err != nil {
		return err
	}
	if put, err := result.RowsAffected(); err != nil || put == 0 {
		return err
	}
	notePeopleChangedAfterCommit(app, workspaceID)
	return nil
}

// movedFormLink is the link of a form that came with a moved workspace, made
// as its view says who may answer it (formLinkAsSaid) where it has none here
// yet: links are each server's own, and a favorite names its form's. A form
// that was closed has one too, closed, so the favorite is there once it opens.
func movedFormLink(app core.App, workspaceID, pageID, viewID string) (string, bool, error) {
	made := struct {
		Owner        string `db:"owner"`
		DataSourceID string `db:"data_source_id"`
		CreatedBy    string `db:"created_by"`
		Config       string `db:"config"`
	}{}
	found, err := queryOne(app.DB().NewQuery(`
		SELECT [[page]].[[owner]], [[view]].[[data_source_id]], [[view]].[[created_by]], [[view]].[[config]]
		FROM {{leafen_database_views}} [[view]] JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[view]].[[page_id]]
		WHERE [[view]].[[id]] = {:view} AND [[page]].[[id]] = {:page} AND [[page]].[[workspace]] = {:workspace} AND [[view]].[[type]] = {:form}`).
		Bind(dbx.Params{"view": viewID, "page": pageID, "workspace": workspaceID, "form": graphViewTypeForm}), &made)
	if err != nil || !found {
		return "", false, err
	}
	link, found, err := loadStoredFormLinkByView(app, made.Owner, pageID, viewID)
	if err != nil || found {
		return link.ID, found, err
	}
	config := formViewSettings(made.Config)
	audience := formAudienceSaid(config)
	// One never set up has its link made with its questions (formLinkAsSaid), and one is
	// opened to the web by someone here alone (broughtFormViewConfig).
	if _, configured := config["leafenForm"]; !configured || audience == formAudienceWeb {
		return "", false, nil
	}
	link = storedFormLink{
		ID: core.GenerateDefaultRandomId(), Owner: made.Owner, WorkspaceID: workspaceID, PageID: pageID,
		DataSourceID: made.DataSourceID, ViewID: viewID, SubmitterAccess: formSubmitterAccessSaid(config),
		CreatedBy: cmp.Or(made.CreatedBy, made.Owner), CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	token, err := formToken(app, link.ID)
	if err != nil {
		return "", false, err
	}
	link.TokenDigest = formTokenDigest(token)
	return link.ID, true, setFormAudience(app, link, link.TokenDigest, audience, link.CreatedBy)
}
