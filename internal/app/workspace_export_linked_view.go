package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The Markdown & CSV export of a linked database opened as a page names the
// view's CSV after the linked database itself,
// its own name — "제목 없음" while it has none — and its ID, at the top of
// the archive, and writes its source's "_all" CSV where the source stands:
// under the folders of the pages holding it ("<test page>/<page>/<source>
// <id>_all.csv"). A database export asked for by a linked database — its
// block, or a full-page one's page — exports its first source, named so.

// workspaceExportLinkedView is the linked database a database export was
// asked for by.
type workspaceExportLinkedView struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// ViewID is the view of it that goes out, and PageID the page it is on,
	// which its filters may name; the export holds neither
	// (loadLinkedDatabase). A job asked for before they were kept has none and
	// goes out by its source's own first view.
	ViewID string `json:"viewId,omitempty"`
	PageID string `json:"pageId,omitempty"`
}

// workspaceExportUntitledName names what has no name in an export, in the
// language it is made in ("제목 없음" in Korean).
func workspaceExportUntitledName(language string) string {
	if language == accountLanguageKo {
		return "제목 없음"
	}
	return "Untitled"
}

// resolveWorkspaceExportLinkedView reads a database export's target: a data
// source stands for itself; a linked database the person may view stands
// for the source its view shows — the view their screen shows, else the one
// its block keeps, else its first — or for its first source when it holds no
// view, with the view it was asked for by. Anything else is left to the
// scope's own authorization, which refuses it.
func resolveWorkspaceExportLinkedView(
	app core.App, input workspaceExportAdmissionInput,
) (workspaceExportScope, *workspaceExportLinkedView, error) {
	actorID, workspaceID, scope := input.ActorID, input.WorkspaceID, input.Scope
	if scope.Kind != workspaceExportScopeDatabase {
		return scope, nil, nil
	}
	var sources int
	if err := app.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_data_sources}}
		WHERE [[id]] = {:target} AND [[workspace_id]] = {:workspace}`).
		Bind(dbx.Params{"target": scope.TargetID, "workspace": workspaceID}).Row(&sources); err != nil || sources > 0 {
		return scope, nil, err
	}
	linked, err := linkedDatabaseNamed(app, scope.TargetID)
	if err != nil {
		return scope, nil, err
	}
	if linked.SourceID == "" || linked.WorkspaceID != workspaceID {
		return scope, nil, nil
	}
	holder, err := pageAccessDespiteHold(authorizePageAccessRole(app, actorID, linked.PageID, pageAccessRoleView))
	if err != nil {
		return scope, nil, err
	}
	view := &workspaceExportLinkedView{ID: linked.BlockID, PageID: linked.PageID}
	if shown, err := linkedDatabaseViewShown(app, linked.Owner, linked.PageID, linked.BlockID, linked.ID, input); err != nil {
		return scope, nil, err
	} else if shown.ID != "" {
		view.ViewID, linked.SourceID = shown.ID, shown.DataSourceID
	}
	// A full-page linked database is its page.
	if top, found, err := loadDatabasePageBlock(app, linked.Owner, linked.PageID); err != nil {
		return scope, nil, err
	} else if found && top.ID == linked.BlockID && isFullPageDatabase(holder.Page) {
		view.ID = linked.PageID
	}
	view.Title, _, _ = databaseOwnName(app, linked.Owner, linked.PageID, linked.BlockID, holder.Page)
	return workspaceExportScope{Kind: scope.Kind, TargetID: linked.SourceID}, view, nil
}

// linkedDatabaseByName is a linked database an export's scope names.
type linkedDatabaseByName struct {
	ID          string `db:"id"`
	Owner       string `db:"owner"`
	WorkspaceID string `db:"workspace_id"`
	PageID      string `db:"page_id"`
	BlockID     string `db:"block_id"`
	SourceID    string `db:"source_id"`
}

// linkedDatabaseNamed is the linked database an ID names, its block's or a
// full-page one's page's, with its first source: nothing for any other ID,
// nor for one in the trash.
func linkedDatabaseNamed(app core.App, id string) (linkedDatabaseByName, error) {
	linked := linkedDatabaseByName{}
	err := app.DB().NewQuery(`
		SELECT [[container]].[[id]], [[container]].[[owner]], [[container]].[[workspace_id]], [[container]].[[page_id]],
			[[container]].[[block_id]],
			COALESCE((SELECT [[place]].[[data_source_id]] FROM {{leafen_database_container_sources}} [[place]]
				WHERE [[place]].[[container_id]] = [[container]].[[id]]
				ORDER BY [[place]].[[position]], [[place]].[[data_source_id]] LIMIT 1), '') AS [[source_id]]
		FROM {{leafen_database_containers}} [[container]]
		JOIN {{leafen_pages}} [[holder]] ON [[holder]].[[id]] = [[container]].[[page_id]]
		WHERE [[container]].[[kind]] = '` + databaseContainerKindLinked + `'
			AND ([[container]].[[block_id]] = {:target} OR ([[container]].[[page_id]] = {:target}
				AND [[container]].[[parent_block_id]] = '' AND [[holder]].[[kind]] = '` + pageKindDatabase + `'))
			AND NOT EXISTS (SELECT 1 FROM {{leafen_database_container_trash}} [[trash]]
				WHERE [[trash]].[[container_id]] = [[container]].[[id]])
		ORDER BY [[container]].[[position]], [[container]].[[id]] LIMIT 1
	`).Bind(dbx.Params{"target": id}).One(&linked)
	if errors.Is(err, sql.ErrNoRows) {
		return linkedDatabaseByName{}, nil
	}
	return linked, err
}

// linkedDatabaseViewShown is the view a linked database asked for goes out by,
// as chosenDatabaseView (web databaseViewChoice.ts) finds the one a screen
// shows.
func linkedDatabaseViewShown(
	app core.App, ownerID, pageID, blockID, containerID string, input workspaceExportAdmissionInput,
) (shown struct {
	ID           string `db:"id"`
	DataSourceID string `db:"data_source_id"`
}, err error) {
	chosen, kept := "", struct {
		ViewID string `json:"viewId"`
	}{}
	if !input.Options.DefaultDatabaseViews {
		content, _, err := storedDatabaseBlockContent(app, ownerID, pageID, blockID)
		if err != nil {
			return shown, err
		}
		_ = json.Unmarshal([]byte(content), &kept)
		if input.Views != nil {
			chosen = input.Views.Chosen[blockID]
		}
	}
	err = app.DB().NewQuery(`
		SELECT [[id]], [[data_source_id]] FROM {{leafen_database_views}}
		WHERE [[container_id]] = {:container} AND COALESCE(json_extract([[config]], '$.dashboardViewId'), '') = ''
		ORDER BY [[id]] = {:chosen} DESC, [[id]] = {:kept} DESC, [[position]], [[id]] LIMIT 1
	`).Bind(dbx.Params{"container": containerID, "chosen": chosen, "kept": kept.ViewID}).One(&shown)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return shown, err
}

// workspaceExportSourceFolder is the folder a database's own files stand in
// within the pages holding it: each page above it, named by its title as
// a page's folder is, from the highest the person
// exporting may view, the database's own page among them unless the
// database is that page, however deep (parent_chain.go).
func workspaceExportSourceFolder(app core.App, actorID, sourceID, untitled string) (string, error) {
	pageID := ""
	if err := app.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": sourceID}).Row(&pageID); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	folders := []string{}
	chain := parentChain[string]{}
	for depth := 0; pageID != "" && chain.climb(pageID); depth++ {
		page := struct {
			Title    string `db:"title"`
			Kind     string `db:"kind"`
			ParentID string `db:"parent_id"`
		}{}
		err := app.DB().NewQuery(`SELECT [[title]], [[kind]], [[parent_id]] FROM {{leafen_pages}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": pageID}).One(&page)
		if errors.Is(err, sql.ErrNoRows) {
			break
		}
		if err != nil {
			return "", err
		}
		if _, err := pageAccessDespiteHold(authorizePageAccessRole(app, actorID, pageID, pageAccessRoleView)); err != nil {
			if isPermissionDenied(err) {
				break
			}
			return "", err
		}
		if depth > 0 || page.Kind != pageKindDatabase {
			folders = append(folders, workspaceExportFolderName(page.Title, untitled))
		}
		pageID = page.ParentID
	}
	var folder strings.Builder
	for index := len(folders) - 1; index >= 0; index-- {
		folder.WriteString(folders[index])
	}
	return folder.String(), nil
}
