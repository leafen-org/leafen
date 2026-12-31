package app

import (
	"context"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
)

// Where someone may put pages others shared: their own private pages, which
// nobody else sees and which come first, the top of a teamspace, or under a
// page. Each is asked as a page made there is (authorizeWorkspaceImportArchivePlace),
// so none is shown that would refuse them; it is asked again as the pages come
// in.

const (
	broughtPlacesMost = 20
	// broughtPlacesAsked is how many pages by a name are asked about to find so
	// many: most by a name are the asker's to add to.
	broughtPlacesAsked = 100

	broughtPlacePrivate   = "private"
	broughtPlaceTeamspace = "teamspace"
	broughtPlacePage      = "page"
)

// broughtPlaceID names a place: its workspace, what it is, and which.
func broughtPlaceID(workspaceID string, place workspaceImportArchivePlace) string {
	switch {
	case place.ParentPageID != "":
		return workspaceID + "/" + broughtPlacePage + "/" + place.ParentPageID
	case place.TeamspaceID != "":
		return workspaceID + "/" + broughtPlaceTeamspace + "/" + place.TeamspaceID
	}
	return workspaceID + "/" + broughtPlacePrivate
}

// broughtPlaceOf reads a place's ID, false for what names none.
func broughtPlaceOf(id string) (string, workspaceImportArchivePlace, bool) {
	parts := strings.Split(id, "/")
	for _, part := range parts {
		if part == "" || len(part) > maxWorkspacePermissionIdentifierLength {
			return "", workspaceImportArchivePlace{}, false
		}
	}
	switch {
	case len(parts) == 2 && parts[1] == broughtPlacePrivate:
		return parts[0], workspaceImportArchivePlace{}, true
	case len(parts) == 3 && parts[1] == broughtPlaceTeamspace:
		return parts[0], workspaceImportArchivePlace{TeamspaceID: parts[2]}, true
	case len(parts) == 3 && parts[1] == broughtPlacePage:
		return parts[0], workspaceImportArchivePlace{ParentPageID: parts[2]}, true
	}
	return "", workspaceImportArchivePlace{}, false
}

func (r *durableJobRunner) broughtPagesPlaces(ctx context.Context, by account.Identity, kind, words string) ([]bringin.Place, error) {
	places := []bringin.Place{}
	if kind != bringin.KindPage {
		return places, nil
	}
	// A workspace made or joined a moment ago is among theirs.
	if _, err := settleBootstrapVisibilityProjectionFor(ctx, r.app, by.UserID); err != nil {
		return nil, err
	}
	app := withAccessMemo(r.app)
	workspaces, err := loadBootstrapPageWorkspaces(app, by.UserID)
	if err != nil {
		return nil, err
	}
	words = strings.TrimSpace(words)
	private := "Private"
	if language, err := serverTextLanguage(app, by.UserID, nil); err != nil {
		return nil, err
	} else if language == accountLanguageKo {
		private = "개인 페이지"
	}
	called := func(name string) bool {
		return words == "" || strings.Contains(strings.ToLower(name), strings.ToLower(words))
	}
	add := func(workspaceID, workspaceName, name string, place workspaceImportArchivePlace) error {
		if len(places) >= broughtPlacesMost {
			return nil
		}
		err := authorizeWorkspaceImportArchivePlace(app, by.UserID, workspaceID, place)
		if err == nil {
			places = append(places, bringin.Place{ID: broughtPlaceID(workspaceID, place), Name: name, Within: workspaceName})
			return nil
		}
		return broughtPlaceClosed(err)
	}
	names := map[string]string{}
	// Private pages first, whichever the workspace: nobody else sees those.
	for _, workspace := range workspaces {
		name := ""
		if err := app.DB().NewQuery(`SELECT [[name]] FROM {{leafen_workspaces}} WHERE [[id]] = {:id}`).Bind(dbx.Params{"id": workspace.ID}).Row(&name); err != nil {
			return nil, err
		}
		names[workspace.ID] = name
		if called(private) || called(name) {
			if err := add(workspace.ID, name, private, workspaceImportArchivePlace{}); err != nil {
				return nil, err
			}
		}
	}
	for _, workspace := range workspaces {
		teamspaces := []struct {
			ID   string `db:"id"`
			Name string `db:"name"`
		}{}
		if err := app.DB().NewQuery(`SELECT [[teamspace]].[[id]], [[teamspace]].[[name]] FROM {{leafen_teamspaces}} [[teamspace]]
			WHERE [[teamspace]].[[workspace_id]] = {:workspaceId} AND ` + bootstrapTeamspaceAccessSQL("[[teamspace]]", "{:principalId}") + `
			ORDER BY [[teamspace]].[[name]], [[teamspace]].[[id]]`).
			Bind(dbx.Params{"workspaceId": workspace.ID, "principalId": by.UserID}).All(&teamspaces); err != nil {
			return nil, err
		}
		for _, teamspace := range teamspaces {
			if called(teamspace.Name) {
				if err := add(workspace.ID, names[workspace.ID], teamspace.Name, workspaceImportArchivePlace{TeamspaceID: teamspace.ID}); err != nil {
					return nil, err
				}
			}
		}
	}
	for _, workspace := range workspaces {
		pages, err := broughtPlacePages(app, by.UserID, workspace.ID, words)
		if err != nil {
			return nil, err
		}
		for _, page := range pages {
			if err := add(workspace.ID, names[workspace.ID], page.Title, workspaceImportArchivePlace{ParentPageID: page.ID}); err != nil {
				return nil, err
			}
		}
	}
	return places, nil
}

type broughtPlacePageRow struct {
	ID    string `db:"id"`
	Title string `db:"title"`
}

// broughtPlacePages are a workspace's pages by a name, or those someone last
// changed, the latest first; which of them they may add to is asked after.
func broughtPlacePages(app core.App, userID, workspaceID, words string) ([]broughtPlacePageRow, error) {
	pages := []broughtPlacePageRow{}
	condition, order := `[[page]].[[last_edited_by]] = {:user}`, `[[page]].[[updated]] DESC`
	params := dbx.Params{"workspace": workspaceID, "user": userID, "limit": broughtPlacesMost}
	if words != "" {
		condition, order = `instr(lower([[page]].[[title]]), lower({:words})) > 0`, `length([[page]].[[title]]), [[page]].[[updated]] DESC`
		params["words"], params["limit"] = words, broughtPlacesAsked
	}
	err := app.DB().NewQuery(`SELECT [[page]].[[id]], [[page]].[[title]] FROM {{leafen_pages}} AS [[page]]
		WHERE [[page]].[[workspace]] = {:workspace} AND [[page]].[[in_trash]] = FALSE AND [[page]].[[notion_import_staging]] = FALSE
			AND [[page]].[[title]] != '' AND [[page]].[[kind]] = 'page' AND NOT [[page]].[[` + databaseTemplatePageField + `]] AND ` + condition + ` ORDER BY ` + order + `, [[page]].[[id]] LIMIT {:limit}`).
		Bind(params).All(&pages)
	return pages, err
}

// broughtPlaceClosed is nil for a place refused to someone, which is none of
// theirs, and the failure for one that couldn't be read.
func broughtPlaceClosed(err error) error {
	if storageFailure(err) {
		return err
	}
	return nil
}
