package app

import (
	"database/sql"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An inline database whose block left its page — deleted there or by
// notion-delete-databases — is kept by the trash of deleted databases, its
// block and its container gone (deleted_databases.go), and fetch, which
// reads any other database in the trash marked deleted (mcp_fetch_trash.go),
// found nothing at its address, though its data source still read and
// notion-restore-pages still brought it back. It reads from what that trash
// keeps: its name, the page it was on and its data sources. Its views went
// with its block and come back with it.

const mcpDeletedDatabaseSaid = "This database is in the trash: its views come back with it when it is restored " +
	"(notion-restore-pages with its address, or the trash in Leafen)."

// mcpDeletedDatabaseNamed is the deleted database an ID or an address names,
// if the trash keeps one, whoever asks.
func mcpDeletedDatabaseNamed(app core.App, id string) (storedDeletedDatabase, bool, error) {
	blockID, ok := parseMCPDatabaseIdentifier(id)
	if !ok {
		return storedDeletedDatabase{}, false, nil
	}
	if dashed, ok := normalizeNotionUUIDRequest(blockID); ok {
		blockID = dashed
	}
	deleted := storedDeletedDatabase{}
	err := app.DB().NewQuery(`
		SELECT [[block_id]], [[owner]], [[workspace_id]], [[page_id]], [[data_source_ids]], [[block_content]], [[title]]
		FROM {{leafen_deleted_databases}}
		WHERE [[block_id]] = {:id} AND NOT ` + deletionHeldSQL("[[block_id]]") + ` LIMIT 1
	`).Bind(dbx.Params{"id": blockID}).One(&deleted)
	if errors.Is(err, sql.ErrNoRows) {
		return storedDeletedDatabase{}, false, nil
	}
	return deleted, err == nil, err
}

// mcpDeletedDatabaseID is the ID of the deleted database a fetched ID or
// address names, or "".
func mcpDeletedDatabaseID(app core.App, id string) string {
	deleted, _, _ := mcpDeletedDatabaseNamed(app, id) // dropped read: reads an address only; unread, it is read as a page's
	return deleted.BlockID
}

// readMCPDeletedDatabase reads a deleted database for who may read the page
// it was on, as fetch gives one in the trash; sql.ErrNoRows for none.
func readMCPDeletedDatabase(txApp core.App, authority mcpAuthority, databaseID string, sourcesOnly bool) (mcpReadDatabase, error) {
	deleted, found, err := mcpDeletedDatabaseNamed(txApp, databaseID)
	if err != nil {
		return mcpReadDatabase{}, err
	}
	if !found {
		return mcpReadDatabase{}, sql.ErrNoRows
	}
	page, err := authorizePageBody(txApp, authority.PrincipalID, deleted.PageID, permissionWorkspaceRead)
	if err != nil || page.Workspace.OwnerID != deleted.Owner || page.Workspace.WorkspaceID != deleted.WorkspaceID {
		return mcpReadDatabase{}, mcpRefusedUnlessStorage(errMCPCantRead, err)
	}
	if !mcpAuthorityReachesPage(txApp, authority, page.Page) {
		return mcpReadDatabase{}, errMCPOutsideTokenPages
	}
	workspace, err := selectMCPWorkspace(txApp, authority, mcpWorkspaceInput{PageChecked: true, WorkspaceID: deleted.WorkspaceID},
		permissionWorkspaceRead)
	if err != nil || workspace.WorkspaceID != deleted.WorkspaceID {
		return mcpReadDatabase{}, mcpRefusedUnlessStorage(errMCPOutsideConnection, err)
	}
	sourceIDs := []string{}
	if err := json.Unmarshal([]byte(deleted.DataSourceIDs), &sourceIDs); err != nil {
		return mcpReadDatabase{}, err
	}
	read := mcpReadDatabase{URL: mcpDatabaseAddress(authority, deleted.BlockID)}
	dataSources := make([]string, 0, len(sourceIDs))
	for _, sourceID := range sourceIDs {
		source, err := loadMCPDataSourceLocationToRead(txApp, sourceID)
		if errors.Is(err, errMCPScopeDenied) {
			continue
		}
		if err != nil {
			return mcpReadDatabase{}, err
		}
		properties, _, err := loadMCPDataSourceSchema(txApp, source, authority.PrincipalID)
		if err != nil {
			return mcpReadDatabase{}, err
		}
		templates, err := loadMCPDataSourceTemplates(txApp, source)
		if err != nil {
			return mcpReadDatabase{}, err
		}
		element, err := mcpDataSourceElement(txApp, authority, source, properties, templates)
		if err != nil {
			return mcpReadDatabase{}, err
		}
		if dataSources = append(dataSources, element); read.FirstSourceID == "" {
			read.FirstSourceID = source.ID
		}
	}
	// By the name it went by on its page, as the trash lists it.
	names, err := deletedDatabaseNamesFor(txApp, mcpReaderCloser(txApp, authority), []string{deleted.BlockID})
	if err != nil {
		return mcpReadDatabase{}, err
	}
	read.Title = deleted.Title
	if name, found := names[deleted.BlockID]; found {
		read.Title = mcpDatabaseNameShown(txApp, authority, deleted.WorkspaceID, name)
	}
	read.Title = mcpDatabaseShownTitle(txApp, authority.PrincipalID, read.Title)
	ancestors, err := mcpDatabaseAncestors(txApp, authority, deleted.PageID, deleted.BlockID)
	if err != nil {
		return mcpReadDatabase{}, err
	}
	read.Text, err = mcpDatabaseFetchText(mcpFetchedDatabase{
		URL: read.URL, Title: read.Title, Inline: true, Deleted: true, Locked: notionDeletedDatabaseLocked(deleted.BlockContent),
		Ancestors: ancestors, DataSources: dataSources, SourcesOnly: sourcesOnly, LeftOut: []string{mcpDeletedDatabaseSaid},
	})
	return read, err
}
