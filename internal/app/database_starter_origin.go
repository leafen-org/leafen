package app

import (
	"net/http"
	"sort"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A data source keeps the template it was made from: the new database
// panel moves the templates a page already holds to the end of its
// suggestions. Renaming
// the database or changing its properties keeps it; it is written once, as
// the template's database is made.

func recordDatabaseStarterOrigin(app core.App, dataSourceID, templateKey string) error {
	_, err := app.DB().NewQuery(`UPDATE {{leafen_data_sources}} SET [[starter_template]]={:template} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"template": templateKey, "id": dataSourceID}).Execute()
	return err
}

// readDatabaseStarterUsed answers which templates the page holding a new
// database already shows, as its suggestions read them: the databases
// among its own blocks, inline or linked, and its
// full-page database sub-pages; not those of pages further down or beside
// it. A full-page database's own panel reads the page holding it.
func readDatabaseStarterUsed(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	pageID := strings.TrimSpace(event.Request.PathValue("pageId"))
	if pageID == "" || len(pageID) > maxGraphIdentifierLength {
		return apiError(event, http.StatusBadRequest, errorCodeDatabaseStarterInvalid, refusalMessage("Check the page.", queryPathProblem))
	}
	auth, err := authorizePage(event.App, user.Id, pageID, permissionWorkspaceRead)
	if storageFailure(err) {
		return err
	}
	if err != nil || auth.Page.GetBool("in_trash") {
		return apiError(event, http.StatusNotFound, errorCodePageNotFound, "Page not found.")
	}
	response := databaseStarterUsedResponse{Templates: []string{}}
	holder := pageID
	if isFullPageDatabase(auth.Page) {
		holder = auth.Page.GetString("parent_id")
		if holder == "" {
			return event.JSON(http.StatusOK, response)
		}
		if parent, err := authorizePage(event.App, user.Id, holder, permissionWorkspaceRead); storageFailure(err) {
			return err
		} else if err != nil || parent.Page.GetBool("in_trash") {
			return event.JSON(http.StatusOK, response)
		}
	}
	// The databases are found by the page they are on; the workspace is read
	// after (+), or SQLite, which keeps no statistics, reads the workspace's
	// every container.
	err = event.App.DB().NewQuery(`SELECT DISTINCT [[source]].[[starter_template]]
	 FROM {{leafen_database_containers}} [[container]]
	 JOIN {{leafen_database_container_sources}} [[member]] ON [[member]].[[container_id]]=[[container]].[[id]]
	 JOIN {{leafen_data_sources}} [[source]] ON [[source]].[[id]]=[[member]].[[data_source_id]]
	 WHERE [[container]].[[parent_block_id]]='' AND [[source]].[[starter_template]]!=''
	 AND +[[container]].[[workspace_id]]={:workspace}
	 AND ([[container]].[[page_id]]={:holder} OR [[container]].[[page_id]] IN (
	   SELECT [[id]] FROM {{leafen_pages}} WHERE [[parent_id]]={:holder} AND [[kind]]={:database} AND [[in_trash]]=FALSE))
	 AND NOT EXISTS (SELECT 1 FROM {{leafen_database_container_trash}} WHERE [[container_id]]=[[container]].[[id]])
	 ORDER BY 1`).
		Bind(dbx.Params{"holder": holder, "workspace": auth.Workspace.WorkspaceID, "database": pageKindDatabase}).Column(&response.Templates)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeGraphReadFailed, "Couldn't read the page's databases.", err)
	}
	return event.JSON(http.StatusOK, response)
}

// readDatabaseStarterTeamspaceUsed answers which templates a teamspace's top
// already holds, as the add window reads them to list those templates last
// when it adds there: the full-page databases right at the teamspace's top
// that the reader may open, made from a template. One moved into a page or
// to the trash no longer counts; renaming it keeps it. The private pages
// have no such answer: the add window keeps the templates' own order there.
func readDatabaseStarterTeamspaceUsed(event *core.RequestEvent) error {
	user, ok := authenticatedUser(event)
	if !ok {
		return apiError(event, http.StatusUnauthorized, errorCodeUnauthorized, "Login required.")
	}
	workspaceID := strings.TrimSpace(event.Request.PathValue("workspaceId"))
	teamspaceID := strings.TrimSpace(event.Request.PathValue("teamspaceId"))
	if workspaceID == "" || teamspaceID == "" || len(workspaceID) > maxGraphIdentifierLength || len(teamspaceID) > maxGraphIdentifierLength {
		return apiError(event, http.StatusBadRequest, errorCodeDatabaseStarterInvalid, refusalMessage("Check the workspace and the teamspace.", queryPathProblem))
	}
	if _, _, _, err := authorizeTeamspace(event.App, user.Id, workspaceID, teamspaceID, false); err != nil {
		return teamspaceRouteError(event, err, "starter-used", "")
	}
	held := []struct {
		PageID   string `db:"page_id"`
		Template string `db:"starter_template"`
	}{}
	err := event.App.DB().NewQuery(`SELECT DISTINCT [[page]].[[id]] AS [[page_id]], [[source]].[[starter_template]]
	 FROM {{leafen_pages}} [[page]]
	 JOIN {{leafen_database_containers}} [[container]] ON [[container]].[[page_id]]=[[page]].[[id]] AND [[container]].[[parent_block_id]]=''
	 JOIN {{leafen_database_container_sources}} [[member]] ON [[member]].[[container_id]]=[[container]].[[id]]
	 JOIN {{leafen_data_sources}} [[source]] ON [[source]].[[id]]=[[member]].[[data_source_id]]
	 WHERE [[page]].[[workspace]]={:workspace} AND [[page]].[[teamspace_id]]={:teamspace} AND [[page]].[[parent_id]]=''
	 AND [[page]].[[kind]]={:database} AND [[page]].[[in_trash]]=FALSE AND [[source]].[[starter_template]]!=''
	 AND NOT EXISTS (SELECT 1 FROM {{leafen_database_container_trash}} WHERE [[container_id]]=[[container]].[[id]])
	 ORDER BY 1, 2`).
		Bind(dbx.Params{"workspace": workspaceID, "teamspace": teamspaceID, "database": pageKindDatabase}).All(&held)
	if err != nil {
		return apiErrorFrom(event, http.StatusInternalServerError, errorCodeGraphReadFailed, "Couldn't read the teamspace's databases.", err)
	}
	response := databaseStarterUsedResponse{Templates: []string{}}
	opened := map[string]bool{}
	named := map[string]bool{}
	for _, row := range held {
		readable, seen := opened[row.PageID]
		if !seen {
			_, err := authorizePage(event.App, user.Id, row.PageID, permissionWorkspaceRead)
			if storageFailure(err) {
				return err
			}
			readable = err == nil
			opened[row.PageID] = readable
		}
		if readable && !named[row.Template] {
			named[row.Template] = true
			response.Templates = append(response.Templates, row.Template)
		}
	}
	sort.Strings(response.Templates)
	return event.JSON(http.StatusOK, response)
}
