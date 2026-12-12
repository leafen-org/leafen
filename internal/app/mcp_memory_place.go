package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A person's memory, as Notion's MCP keeps it: in each
// workspace, a private About page
// that sums up what their agents should know of them, and a private
// Memories database whose rows are what they saved — each with a Type,
// Profile, Preference, Work, People or Notes. notion-create-pages with
// parent "memory" adds a row there, making both on the first save;
// notion-fetch with id "memory" reads both without making them; and
// notion-memory-search searches the rows. They are the person's own
// ordinary pages: nothing else in Leafen treats them apart, and nobody else
// opens them unless the person shares them.

const (
	mcpMemoryID            = "memory"
	mcpMemoryAboutTitle    = "About me"
	mcpMemoryDatabaseTitle = "Memories"
	mcpMemoryDatabaseTable = `CREATE TABLE "Memories" ("Name" TITLE, "Type" SELECT('Profile', 'Preference', 'Work', 'People', 'Notes'))`
)

// mcpMemoryPlace is where a person's memory is in one workspace: their
// About page, their Memories database and its data source.
type mcpMemoryPlace struct {
	WorkspaceID  string
	AboutPageID  string
	DatabaseID   string
	DataSourceID string
}

// mcpMemoryPlaceLocks keep one person's first save in a workspace from
// making two About pages or two databases at once.
var mcpMemoryPlaceLocks sync.Map

func mcpMemoryPlaceLock(workspaceID, personID string) *sync.Mutex {
	lock, _ := mcpMemoryPlaceLocks.LoadOrStore(workspaceID+"\x00"+personID, &sync.Mutex{})
	return lock.(*sync.Mutex)
}

// errMCPMemoryNarrowed refuses memory to a token held to chosen pages: the
// person's About page and Memories database are none of them.
var errMCPMemoryNarrowed = mcpDenied("this token reaches only the pages chosen on its page, and the person's memory — " +
	"their own About page and Memories database — isn't one of them: use a token for all pages, or save it on a chosen page")

// mcpMemoryWorkspace is the workspace a memory call is for: the one the
// connection reaches, or the one its call names.
func mcpMemoryWorkspace(app core.App, authority mcpAuthority, requirement permissionRequirement) (workspaceAuthorization, error) {
	if authority.PagesNarrowed {
		return workspaceAuthorization{}, errMCPMemoryNarrowed
	}
	workspace, err := selectMCPWorkspace(app, authority, mcpWorkspaceInput{AllowImplicit: true}, requirement)
	if errors.Is(err, errMCPWorkspaceRequired) {
		return workspaceAuthorization{}, mcpWorkspaceNeeded(authority, "")
	}
	return workspace, err
}

// loadMCPMemoryPlace is a person's memory in a workspace as it stands: the
// About page and the database it keeps, each only while it is there and out
// of the trash. A person who trashed one gets a new one at their next save.
func loadMCPMemoryPlace(app core.App, workspaceID, personID string) (mcpMemoryPlace, error) {
	place := mcpMemoryPlace{WorkspaceID: workspaceID}
	err := app.DB().NewQuery(`SELECT [[memory_page_id]], [[memory_database_id]] FROM {{leafen_workspace_person_profiles}}
		WHERE [[workspace_id]] = {:workspaceId} AND [[user_id]] = {:personId}`).
		Bind(dbx.Params{"workspaceId": workspaceID, "personId": personID}).Row(&place.AboutPageID, &place.DatabaseID)
	if errors.Is(err, sql.ErrNoRows) {
		return place, nil
	}
	if err != nil {
		return place, err
	}
	if place.AboutPageID != "" {
		if here, err := mcpMemoryPageHere(app, workspaceID, place.AboutPageID); err != nil || !here {
			place.AboutPageID = ""
			if err != nil {
				return place, err
			}
		}
	}
	if place.DatabaseID != "" {
		if here, err := mcpMemoryDatabaseHere(app, workspaceID, place.DatabaseID); err != nil || !here {
			place.DatabaseID = ""
			if err != nil {
				return place, err
			}
		} else if sources, err := loadMCPDatabaseContainerShownMembers(app, place.DatabaseID); err != nil {
			return place, err
		} else if len(sources) > 0 {
			place.DataSourceID = sources[0].DataSourceID
		} else {
			place.DatabaseID = ""
		}
	}
	return place, nil
}

// mcpMemoryPageHere says a page is in the workspace and out of the trash.
func mcpMemoryPageHere(app core.App, workspaceID, pageID string) (bool, error) {
	record, err := app.FindRecordById(pagesCollection, pageID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil || record.GetString("workspace") != workspaceID {
		return false, err
	}
	trashed, err := pageInTrashPath(app, pageID)
	return err == nil && !trashed, err
}

// mcpMemoryDatabaseHere says a database is in the workspace, out of the
// trash, its page too.
func mcpMemoryDatabaseHere(app core.App, workspaceID, databaseID string) (bool, error) {
	if !mcpDatabaseContainerExists(app, databaseID) {
		return false, nil
	}
	var pageID string
	err := app.DB().NewQuery(`SELECT [[page_id]] FROM {{leafen_database_containers}} WHERE [[id]] = {:id} AND [[workspace_id]] = {:workspaceId}`).
		Bind(dbx.Params{"id": databaseID, "workspaceId": workspaceID}).Row(&pageID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return mcpMemoryPageHere(app, workspaceID, pageID)
}

// ensureMCPMemoryPlace is a person's memory in a workspace, making what of
// it isn't there yet: a private About page and a private Memories database
// at the top of the workspace, as the person makes them.
func ensureMCPMemoryPlace(ctx context.Context, app core.App, workspaceID string) (mcpMemoryPlace, error) {
	authority, err := mcpAuthorityFromContext(ctx)
	if err != nil {
		return mcpMemoryPlace{}, err
	}
	lock := mcpMemoryPlaceLock(workspaceID, authority.PrincipalID)
	lock.Lock()
	defer lock.Unlock()
	place, err := loadMCPMemoryPlace(app, workspaceID, authority.PrincipalID)
	if err != nil || place.AboutPageID != "" && place.DataSourceID != "" {
		return place, err
	}
	// Made as their own calls are, not as the save's: its key names the
	// save's row, not these.
	made := context.WithValue(ctx, mcpIdempotencyContextKey{}, nil)
	if place.AboutPageID == "" {
		_, output, err := createMCPPagesIn(made, nil, app, notionMCPCreatePagesInput{
			Pages: []notionMCPCreatePageDefinition{{Properties: map[string]any{"title": mcpMemoryAboutTitle}}},
		})
		if err != nil {
			return place, err
		}
		if len(output.Pages) != 1 {
			return place, errMCPToolFailed
		}
		place.AboutPageID = mcpLocalID(app, output.Pages[0].ID)
	}
	if place.DataSourceID == "" {
		_, database, err := createMCPDatabase(made, nil, app, notionMCPCreateDatabaseInput{
			Title: mcpMemoryDatabaseTitle, Schema: mcpMemoryDatabaseTable,
		})
		if err != nil {
			return place, err
		}
		place.DatabaseID, place.DataSourceID = mcpFullPageDatabaseContainer(app, database.PageID), database.DataSourceID
		if place.DatabaseID == "" {
			return place, errMCPToolFailed
		}
	}
	_, err = app.DB().NewQuery(`
		INSERT INTO {{leafen_workspace_person_profiles}} ([[workspace_id]], [[user_id]], [[memory_page_id]], [[memory_database_id]], [[updated_at]])
		VALUES ({:workspaceId}, {:personId}, {:page}, {:database}, {:now})
		ON CONFLICT ([[workspace_id]], [[user_id]]) DO UPDATE SET
			[[memory_page_id]] = excluded.[[memory_page_id]], [[memory_database_id]] = excluded.[[memory_database_id]]
	`).Bind(dbx.Params{"workspaceId": workspaceID, "personId": authority.PrincipalID, "page": place.AboutPageID,
		"database": place.DatabaseID, "now": time.Now().UnixMilli()}).Execute()
	if err != nil {
		return place, failedBecause(errMCPToolFailed, err)
	}
	return place, nil
}

// isMCPMemoryID says an ID is "memory", which names the person's memory.
func isMCPMemoryID(id string) bool {
	return strings.EqualFold(strings.TrimSpace(id), mcpMemoryID)
}

// mcpMemoryNotYet is fetch's answer for a person with no memory saved in
// the workspace: nothing to read yet, and how the first save makes it.
func mcpMemoryNotYet() notionMCPFetchOutput {
	return notionMCPFetchOutput{
		Metadata: notionMCPFetchMetadata{Type: "memory"}, Title: mcpMemoryDatabaseTitle,
		Text: fmt.Sprintf("No memory is saved in this workspace yet: there is no About page or %s database. "+
			"notion-create-pages with parent \"memory\" saves the first one, and makes both then.", mcpMemoryDatabaseTitle),
	}
}
