package app

import (
	"sort"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A move sends the pages its owner opens and the private pages of the
// people it pairs with accounts there, each to its account
// (workspace_move_out_send.go). The private pages of a person not paired,
// which the owner doesn't open, stay on the old server, where that person
// still opens them. Before the move starts, its check names each person whose
// private pages the owner doesn't open and how many each has, so the owner
// knows, as they pair people, whose go and whose stay, and can tell them
// (2026-12-02: a member's private page was missing after a move, the notice
// before it saying only that some pages stay). A page counts as the export
// reads it: one it opens, a database's row by its database's page; the titles
// stay unsaid, as the owner doesn't open them.

// workspaceMoveKeptPages is one person's private pages the owner doesn't open.
type workspaceMoveKeptPages struct {
	// ID is the person's, as the check's people name them.
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Pages int    `json:"pages"`
}

// workspaceMovePrivatePage is one of them, a database page by its own ID.
type workspaceMovePrivatePage struct{ ID, Person string }

// workspaceMovePrivatePageSQL holds of a [[page]] a move may carry as a
// private one, whoever's it is.
var workspaceMovePrivatePageSQL = `
	[[page]].[[workspace]] = {:workspaceId} AND [[page]].[[owner]] = {:ownerId}
	AND [[page]].[[notion_import_staging]] = FALSE AND [[page]].[[teamspace_id]] = ''
	AND ` + workspaceArchiveTargetPageSQL("[[page]]") + `
	AND ` + pageOutsideDeletionFenceSQL("[[page]].[[id]]", "{:workspaceId}")

// workspaceMoveOwnPagesOf counts the private pages of whoever moves the
// workspace: not matched, they come in as those of who made the code
// (workspaceImportArchivePageMaker's fallback), which the screen says before
// the move starts.
func workspaceMoveOwnPagesOf(app core.App, authorization workspaceAuthorization) (int, error) {
	pages := 0
	err := app.DB().NewQuery(`
		SELECT COUNT(*) FROM {{leafen_pages}} AS [[page]]
		WHERE [[page]].[[private_owner_id]] = {:actorId} AND ` + workspaceMovePrivatePageSQL).Bind(dbx.Params{
		"workspaceId": authorization.WorkspaceID, "ownerId": authorization.OwnerID, "actorId": authorization.PrincipalID,
	}).Row(&pages)
	return pages, err
}

// workspaceMovePrivatePagesOf are the private pages of others the workspace's
// owner doesn't open, which go with a person paired and otherwise stay here.
func workspaceMovePrivatePagesOf(app core.App, authorization workspaceAuthorization) ([]workspaceMovePrivatePage, error) {
	pages := []struct {
		ID           string `db:"id"`
		Person       string `db:"private_owner_id"`
		DatabasePage string `db:"database_page"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[page]].[[id]], [[page]].[[private_owner_id]], COALESCE([[source]].[[page_id]], '') AS [[database_page]]
		FROM {{leafen_pages}} AS [[page]]
		LEFT JOIN {{leafen_data_sources}} AS [[source]] ON [[source]].[[id]] = [[page]].[[data_source_id]]
		WHERE [[page]].[[private_owner_id]] != '' AND [[page]].[[private_owner_id]] != {:actorId} AND ` + workspaceMovePrivatePageSQL).Bind(dbx.Params{
		"workspaceId": authorization.WorkspaceID, "ownerId": authorization.OwnerID, "actorId": authorization.PrincipalID,
	}).All(&pages); err != nil {
		return nil, err
	}
	opened := map[string]bool{}
	opens := func(pageID string) (bool, error) {
		if known, read := opened[pageID]; read {
			return known, nil
		}
		role, err := effectiveUserPageAccessRole(app, authorization.WorkspaceID, pageID, authorization.PrincipalID)
		if isPermissionDenied(err) {
			err = nil
		}
		if err != nil {
			return false, err
		}
		opened[pageID] = role >= pageAccessRoleView
		return opened[pageID], nil
	}
	private := []workspaceMovePrivatePage{}
	for _, page := range pages {
		read := page.ID
		if page.DatabasePage != "" {
			read = page.DatabasePage
		}
		taken, err := opens(read)
		if err != nil {
			return nil, err
		}
		if !taken {
			private = append(private, workspaceMovePrivatePage{ID: page.ID, Person: page.Person})
		}
	}
	return private, nil
}

// workspaceMoveKeptPagesOf counts those pages, person by person.
func workspaceMoveKeptPagesOf(app core.App, authorization workspaceAuthorization) ([]workspaceMoveKeptPages, error) {
	private, err := workspaceMovePrivatePagesOf(app, authorization)
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, page := range private {
		counts[page.Person]++
	}
	kept := make([]workspaceMoveKeptPages, 0, len(counts))
	for person, count := range counts {
		named := workspaceMoveKeptPages{ID: person, Pages: count}
		// dropped read: a name to show only; unread, the person shows by their count alone
		_ = app.DB().NewQuery(`SELECT [[name]], lower(`+accountEmailSQL("users")+`) AS [[email]] FROM {{users}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": person}).Row(&named.Name, &named.Email)
		kept = append(kept, named)
	}
	sort.Slice(kept, func(i, j int) bool {
		if kept[i].Name != kept[j].Name {
			return kept[i].Name < kept[j].Name
		}
		return kept[i].Email < kept[j].Email
	})
	return kept, nil
}
