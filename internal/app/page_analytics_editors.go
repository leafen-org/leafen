package app

import (
	"cmp"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

// A page's editors in its analytics ("편집자"): who made it and
// when, and who edited it lately, each once with their last edit. They come
// from the page's history versions, the newest 500 of them, each by its maker
// as the history names them; a page's maker as its record's "Created by"
// reads, or else its first version (a database item's page has its versions
// under the item). A person a move kept by name is named so.

const pageAnalyticsEditorVersions = 500

type storedPageAnalyticsEditor struct {
	UserID      string         `db:"user_id"`
	DisplayName sql.NullString `db:"display_name"`
	At          int64          `db:"at"`
	// An app's own account, named as the app it is (readCanonicalActorProfiles).
	App bool `db:"app"`
}

func (stored storedPageAnalyticsEditor) wire() pageAnalyticsEditor {
	editor := pageAnalyticsEditor{UserID: stored.UserID, At: time.UnixMilli(stored.At).UTC().Format(time.RFC3339Nano), App: stored.App}
	if stored.DisplayName.Valid && strings.TrimSpace(stored.DisplayName.String) != "" {
		name := stored.DisplayName.String
		editor.DisplayName = &name
	}
	return editor
}

func readPageAnalyticsEditors(app core.App, workspaceID, targetID string, page bool) (*pageAnalyticsEditor, []pageAnalyticsEditor, error) {
	params := dbx.Params{"workspaceId": workspaceID, "targetId": targetID, "versions": pageAnalyticsEditorVersions}
	// Each version by its maker as the page's history names them: a kept
	// Notion person where a move dated a version for them
	// (page_history_kept_actors.go).
	versions := []storedPageHistoryVersion{}
	if err := app.DB().NewQuery(`
		SELECT [[actor_id]], [[created_at]], [[version_cursor]] FROM {{leafen_page_history_versions}}
		INDEXED BY [[idx_leafen_page_history_versions_page_frontier]]
		WHERE [[page_id]] = {:targetId} AND [[workspace_id]] = {:workspaceId} AND ` + pageHistoryEditVersion("") + `
		ORDER BY [[version_cursor]] DESC LIMIT {:versions}
	`).Bind(params).All(&versions); err != nil {
		return nil, nil, err
	}
	if err := namePageHistoryKeptActors(app, targetID, versions); err != nil {
		return nil, nil, err
	}
	latest := map[string]int64{}
	for _, version := range versions {
		if version.ActorID != "" && version.CreatedAt >= latest[version.ActorID] {
			latest[version.ActorID] = version.CreatedAt
		}
	}
	recent := make([]storedPageAnalyticsEditor, 0, len(latest))
	for actorID, at := range latest {
		recent = append(recent, storedPageAnalyticsEditor{UserID: actorID, At: at})
	}
	slices.SortFunc(recent, func(a, b storedPageAnalyticsEditor) int {
		return cmp.Or(cmp.Compare(b.At, a.At), cmp.Compare(a.UserID, b.UserID))
	})
	// The latest of them are named, enough to fill the list past any no
	// longer here.
	recent = recent[:min(len(recent), commentNotificationInboxMaxSize-2)]
	// A page's maker as its "Created by" reads them (database_row_kept_authors.go).
	maker := struct {
		UserID  string `db:"user_id"`
		Created string `db:"created"`
	}{}
	if page {
		if err := app.DB().NewQuery(`
			SELECT ` + keptCreatedBySQL("[[page]].[[id]]", "[[page]]") + ` AS [[user_id]], [[page]].[[created]]
			FROM {{leafen_pages}} AS [[page]] WHERE [[page]].[[id]] = {:targetId}
		`).Bind(params).One(&maker); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, nil, err
		}
	}
	first := storedPageHistoryVersion{}
	if err := app.DB().NewQuery(`
		SELECT [[actor_id]], [[created_at]], [[version_cursor]] FROM {{leafen_page_history_versions}}
		INDEXED BY [[idx_leafen_page_history_versions_page_frontier]]
		WHERE [[page_id]] = {:targetId} AND [[workspace_id]] = {:workspaceId}
		ORDER BY [[version_cursor]] ASC LIMIT 1
	`).Bind(params).One(&first); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, nil, err
	}
	firsts := []storedPageHistoryVersion{first}
	if err := namePageHistoryKeptActors(app, targetID, firsts); err != nil {
		return nil, nil, err
	}
	actors := make([]string, 0, len(recent)+2)
	for _, editor := range recent {
		actors = append(actors, editor.UserID)
	}
	actors = append(actors, maker.UserID, firsts[0].ActorID)
	// Named as accounts and kept people are: one with neither is left out.
	profiles, err := readCanonicalActorProfiles(app, actors)
	if err != nil {
		return nil, nil, err
	}
	names := make(map[string]sql.NullString, len(profiles))
	apps := make(map[string]bool, len(profiles))
	for _, profile := range profiles {
		names[profile.UserID] = sql.NullString{String: profile.DisplayName, Valid: true}
		apps[profile.UserID] = profile.App
	}
	editors := make([]pageAnalyticsEditor, 0, maxPageAnalyticsRecentEditors)
	for _, editor := range recent {
		if name, known := names[editor.UserID]; known && len(editors) < maxPageAnalyticsRecentEditors {
			editor.DisplayName, editor.App = name, apps[editor.UserID]
			editors = append(editors, editor.wire())
		}
	}
	if name, known := names[maker.UserID]; known {
		if created, parsed := types.ParseDateTime(maker.Created); parsed == nil && !created.IsZero() {
			creator := storedPageAnalyticsEditor{UserID: maker.UserID, DisplayName: name, At: created.Time().UnixMilli(), App: apps[maker.UserID]}.wire()
			return &creator, editors, nil
		}
	}
	name, known := names[firsts[0].ActorID]
	if !known {
		return nil, editors, nil
	}
	creator := storedPageAnalyticsEditor{UserID: firsts[0].ActorID, DisplayName: name, At: firsts[0].CreatedAt, App: apps[firsts[0].ActorID]}.wire()
	return &creator, editors, nil
}
