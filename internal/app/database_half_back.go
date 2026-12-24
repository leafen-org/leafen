package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A database stands on its page by its block, and by its row among the
// databases, which holds its sources (database_block_return.go). A page's
// version restored with its databases once brought back the block alone when
// another database it showed was in the trash or gone, or a source of its own
// was gone for good: the page showed the database, whole or as one that can't
// be used, while its own sources stayed in the trash of deleted databases.
// After their 30 days there the rows left the page, and 30 days later the
// store. A Leafen file of its workspace didn't come in again, either
// (workspace_import_archive_deleted_databases.go).
//
// Such a database is half back. What is on the page now is the database: its
// rows, views and settings as they stand, with whatever was changed since,
// and never what the trash kept of it. It takes its row again and leaves the
// trash (standHalfBackDatabase), once for those a server holds
// (standHalfBackDatabases) and one at a time when someone takes one out of the
// trash (restoreDeletedDatabaseBlock).
//
// One that can't be told whose its sources are stays as it is, in the trash
// too, and no day there ends for it: the trash's own days pass by a database
// whose block stands on its page (deletedDatabaseStandsSQL).

// halfBackDatabase is a database's block standing on its page with no row
// among the databases.
type halfBackDatabase struct {
	ID          string `db:"id"`
	Owner       string `db:"owner"`
	WorkspaceID string `db:"workspace_id"`
	PageID      string `db:"page_id"`
	ParentID    string `db:"parent_id"`
	Position    string `db:"position"`
	Content     string `db:"content"`
}

// deletedDatabaseStandsSQL says the block of the deleted database the
// expressions name, by its block and its page, stands on that page.
func deletedDatabaseStandsSQL(block, page string) string {
	return `EXISTS (SELECT 1 FROM {{leafen_blocks}} AS [[standing]]
		WHERE [[standing]].[[id]] = ` + block + ` AND [[standing]].[[page_id]] = ` + page + `
			AND [[standing]].[[type]] = '` + graphBlockTypeInlineDatabase + `')`
}

// standsOnItsPage says so of a database in the trash or in its 30 days.
func (database heldDatabase) standsOnItsPage(app core.App) (bool, error) {
	stands := false
	err := app.DB().NewQuery(`SELECT ` + deletedDatabaseStandsSQL("{:id}", "{:pageId}")).
		Bind(dbx.Params{"id": database.ID, "pageId": database.PageID}).Row(&stands)
	return stands, err
}

// settleInTrash has a deleted database keep its own sources alone before its
// days there end, or a person deletes it for good, and says whether there is
// one to delete: left with none, it is out of the trash. One its page shows
// is refused, as one restored since.
func (database *heldDatabase) settleInTrash(app core.App) (bool, error) {
	stored, there, err := settleDeletedDatabaseSources(app, database.ID)
	if err != nil || !there {
		return false, err
	}
	database.Sources = stored.DataSourceIDs
	if stands, err := database.standsOnItsPage(app); err != nil {
		return false, err
	} else if stands {
		return false, errDatabaseRowPageNotFound
	}
	return true, nil
}

// loadHalfBackDatabases reads the databases half back: the one a block's ID
// names, or every one for "". Sources no database on their page owns are few,
// so the pages holding them are read for their database blocks, not every
// block of the server. A page still being copied, brought in or taken away
// has its databases made or taken by that.
func loadHalfBackDatabases(app core.App, blockID string) ([]halfBackDatabase, error) {
	blocks := []halfBackDatabase{}
	err := app.DB().NewQuery(`
		SELECT DISTINCT [[block]].[[id]], [[block]].[[owner]], [[block]].[[workspace_id]], [[block]].[[page_id]],
			[[block]].[[parent_id]], [[block]].[[position]], [[block]].[[content]]
		FROM {{leafen_data_sources}} AS [[source]]
		CROSS JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[source]].[[page_id]]
		CROSS JOIN {{leafen_blocks}} AS [[block]] ON [[block]].[[page_id]] = [[source]].[[page_id]]
			AND [[block]].[[type]] = {:type} AND +[[block]].[[owner]] = [[source]].[[owner]]
		WHERE ({:blockId} = '' OR [[block]].[[id]] = {:blockId})
			AND [[page]].[[notion_import_staging]] = FALSE AND [[page]].[[duplication_target_job_id]] = ''
			AND ([[page]].[[deletion_job_id]] = '' OR substr([[page]].[[deletion_job_id]], 1, {:fence}) = {:held})
			AND NOT EXISTS (SELECT 1 FROM {{leafen_database_containers}} AS [[row]] WHERE [[row]].[[id]] = [[block]].[[id]])
			AND NOT EXISTS (SELECT 1 FROM {{leafen_database_container_sources}} AS [[member]]
				WHERE [[member]].[[data_source_id]] = [[source]].[[id]] AND [[member]].[[source_container_id]] = ''
					AND [[member]].[[page_id]] = [[source]].[[page_id]])
		ORDER BY [[block]].[[page_id]], [[block]].[[position]], [[block]].[[id]]
	`).Bind(dbx.Params{
		"type": graphBlockTypeInlineDatabase, "blockId": blockID,
		"held": pageDeletionHoldFencePrefix, "fence": len(pageDeletionHoldFencePrefix),
	}).All(&blocks)
	return blocks, err
}

// halfBackSource is a source a block half back names as its own, as it
// stands: whether it is there, its page, the database owning it with that
// database's page, and whether it is in its 30 days after a deletion for good.
type halfBackSource struct {
	ID        string `db:"id"`
	PageID    string `db:"page_id"`
	OwnerID   string `db:"container_id"`
	OwnerPage string `db:"container_page_id"`
	Held      bool   `db:"held"`
}

// ownSources are the block's own sources as they stand, in its order, those
// gone for good left out.
func (block halfBackDatabase) ownSources(app core.App, content databaseContainerBlockContent) ([]halfBackSource, error) {
	encoded, err := json.Marshal(content.ownDataSourceIDs())
	if err != nil {
		return nil, err
	}
	sources := []halfBackSource{}
	err = app.DB().NewQuery(`
		SELECT [[source]].[[id]], [[source]].[[page_id]],
			COALESCE([[member]].[[container_id]], '') AS [[container_id]], COALESCE([[member]].[[page_id]], '') AS [[container_page_id]],
			` + dataSourceHeldSQL("[[source]].[[id]]") + ` AS [[held]]
		FROM json_each({:ids}) AS [[named]]
		CROSS JOIN {{leafen_data_sources}} AS [[source]] ON [[source]].[[id]] = [[named]].[[value]]
			AND [[source]].[[owner]] = {:owner} AND [[source]].[[workspace_id]] = {:workspaceId}
		LEFT JOIN {{leafen_database_container_sources}} AS [[member]]
			ON [[member]].[[owner]] = [[source]].[[owner]] AND [[member]].[[workspace_id]] = [[source]].[[workspace_id]]
			AND [[member]].[[data_source_id]] = [[source]].[[id]] AND +[[member]].[[source_container_id]] = ''
		ORDER BY [[named]].[[key]]
	`).Bind(dbx.Params{"ids": string(encoded), "owner": block.Owner, "workspaceId": block.WorkspaceID}).All(&sources)
	return sources, err
}

// standHalfBackDatabase has a database half back be its page's database
// again, as the page shows it, and gives the pages of the copies that held
// its sources; stands is false for one left, whose caller takes back what
// was begun. A source of its own gone for good, or that a person deleted for
// good, leaves it, as it leaves a database that stood all the while. One
// another database holds, on its page or elsewhere with the source, isn't told
// from one moved there, so the whole is left. But a source belongs with its
// page: the block of a copied page that took this one's, naming it where the
// copy's own should stand, lets it go.
func standHalfBackDatabase(app core.App, block halfBackDatabase) (copyPages []string, stands bool, err error) {
	content, err := parseDatabaseContainerBlockContent(json.RawMessage(block.Content))
	if err != nil || content.LinkedDatabaseSource || len(content.ownDataSourceIDs()) == 0 {
		return nil, false, nil
	}
	if err := endHalfBackRetentionHold(app, block); err != nil {
		return nil, false, err
	}
	sources, err := block.ownSources(app, content)
	if err != nil {
		return nil, false, err
	}
	own, copies := []string{}, []string{}
	for _, source := range sources {
		switch {
		case source.Held:
			continue
		case source.PageID != block.PageID, source.OwnerID != "" && source.OwnerPage == source.PageID:
			return nil, false, nil
		case source.OwnerID != "" && !slices.Contains(copies, source.OwnerID):
			copies, copyPages = append(copies, source.OwnerID), append(copyPages, source.OwnerPage)
		}
		own = append(own, source.ID)
	}
	if len(own) == 0 {
		return nil, false, nil
	}
	for _, id := range copies {
		if err := deleteDatabaseContainerProjection(app, id); err != nil {
			return nil, false, err
		}
	}
	if len(own) == len(content.ownDataSourceIDs()) {
		check := newDatabaseOwnershipCheck(block.Owner, block.WorkspaceID, block.PageID, block.Owner)
		if err := projectDatabaseBlock(app, block.Owner, block.WorkspaceID, block.PageID, block.ID,
			graphBlockTypeInlineDatabase, block.ParentID, block.Position, json.RawMessage(block.Content), check); err != nil {
			return nil, false, err
		}
		return copyPages, true, check.finish(app)
	}
	return copyPages, true, block.standWithout(app, content, own)
}

// standWithout writes the block again with the sources of its own that are
// left, as a recorded change of its page that leaves the page's last edit.
func (block halfBackDatabase) standWithout(app core.App, content databaseContainerBlockContent, own []string) error {
	edit, err := readPageLastEdit(app, block.PageID)
	if err != nil {
		return err
	}
	batch, err := loadStructuralMutationBatch(app, block.PageID, map[string]*structuralMutationBatch{})
	if err != nil {
		return err
	}
	written, err := block.showing(app, batch.doc, own, content.linkedMemberList())
	if err != nil {
		return err
	}
	if err := applyRecordedDatabaseStep(app, block.Owner, block.WorkspaceID, block.Owner, block.PageID,
		"database-half-back:"+newDiagnosticReference()+":"+block.ID, batch,
		[]graphOperation{{Kind: graphOperationKindUpsertBlock, Block: written}}); err != nil {
		return err
	}
	page, err := app.FindRecordById(pagesCollection, block.PageID)
	if err != nil {
		return err
	}
	return restorePageLastEdit(app, page, edit.EditedAt, edit.EditedBy)
}

// writtenAgain is the block as taking its database out of the trash writes
// it, where it stands: as the page has it, with the sources of its own the
// trash gives back.
func (block halfBackDatabase) writtenAgain(app core.App, doc *crdt.Doc, stored storedDeletedDatabase) (*graphBlock, error) {
	content, err := parseDatabaseContainerBlockContent(json.RawMessage(block.Content))
	if err != nil {
		return nil, err
	}
	kept := []string{}
	if err := json.Unmarshal([]byte(stored.DataSourceIDs), &kept); err != nil {
		return nil, err
	}
	return block.showing(app, doc, kept, content.linkedMemberList())
}

// showing is the block in its place on its page showing these sources, on a
// view it shows.
func (block halfBackDatabase) showing(
	app core.App, doc *crdt.Doc, own []string, linked []databaseContainerLinkedMember,
) (*graphBlock, error) {
	metadata, err := structuralMetadata(doc)
	if err != nil {
		return nil, err
	}
	entry, stands := metadata[block.ID]
	if !stands || entry.Type != graphBlockTypeInlineDatabase {
		return nil, errors.New("the database's block isn't in its page's structure")
	}
	next := withDatabaseContainerMembers(entry.Content, own, linked)
	if err := selectDeletedDatabaseShownView(app, storedDeletedDatabase{
		BlockID: block.ID, Owner: block.Owner, PageID: block.PageID,
	}, next); err != nil {
		return nil, err
	}
	return notionDataSourceMoveBlock(app, entry, block.ID, block.PageID, block.Owner, next)
}

// endHalfBackRetentionHold ends the 30 days the trash's own days took a
// database half back into, no one having deleted it for good. Those a person
// began go on.
func endHalfBackRetentionHold(app core.App, block halfBackDatabase) error {
	requestID := ""
	found, err := queryRow(app.DB().NewQuery(`
		SELECT [[request_id]] FROM {{leafen_page_deletion_holds}} WHERE [[page_id]] = {:id}
	`).Bind(dbx.Params{"id": block.ID}), &requestID)
	if err != nil || !found || !strings.HasPrefix(requestID, pageTrashRetentionRequestPrefix) {
		return err
	}
	return endPageDeletionHold(app, block.WorkspaceID, block.ID)
}

// standHalfBackDatabases is its migration's content: every database half back
// stands again, each on its own, one that can't left as it was. A copied
// page whose block named this page's sources has its own in no database then:
// they go to the trash, with no end to their days, for the person to take
// out. What the trash keeps that is another database's leaves it. Run again
// it finds nothing more to do.
func standHalfBackDatabases(app core.App) error {
	if err := endHoldsOfStandingDatabases(app); err != nil {
		return err
	}
	blocks, err := loadHalfBackDatabases(app, "")
	if err != nil {
		return err
	}
	stood, left, copies := 0, 0, []string{}
	for _, block := range blocks {
		pages, stands := []string(nil), false
		done, err := halfBackDatabaseSettled(app, block.ID, func() (err error) {
			if pages, stands, err = standHalfBackDatabase(app, block); err == nil && !stands {
				err = errHalfBackDatabaseLeft
			}
			return err
		})
		if err != nil {
			return err
		}
		if done {
			stood, copies = stood+1, append(copies, pages...)
		} else {
			left++
		}
	}
	if len(blocks) > 0 {
		app.Logger().Info("leafen: databases standing on their pages taken out of the trash", "stood", stood, "left", left)
	}
	if err := keepOrphanDataSourcesOfPagesInTrash(app, copies); err != nil {
		return err
	}
	return settleDeletedDatabasesOfOthersSources(app)
}

// halfBackDatabaseSettled does one database's part, taken back whole when it
// can't be done, and says whether it was; an error is the store's alone.
func halfBackDatabaseSettled(app core.App, id string, settle func() error) (bool, error) {
	err := inWorkspaceImportSavepoint(app, settle)
	if err == nil || storageFailure(err) {
		return err == nil, err
	}
	if !errors.Is(err, errHalfBackDatabaseLeft) {
		app.Logger().Warn("leafen: a database half back is left as it is", "database", id, "error", err)
	}
	return false, nil
}

// settleDeletedDatabasesOfOthersSources has each deleted database's record
// let go of what isn't its own (settleDeletedDatabaseSources): the block a
// database left behind on its page, deleted since, took the database's sources
// to the trash with it.
func settleDeletedDatabasesOfOthersSources(app core.App) error {
	records := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[deleted]].[[block_id]] FROM {{leafen_deleted_databases}} AS [[deleted]]
		WHERE EXISTS (SELECT 1 FROM json_each([[deleted]].[[data_source_ids]]) AS [[named]]
			WHERE NOT EXISTS (SELECT 1 FROM {{leafen_data_sources}} AS [[source]] WHERE [[source]].[[id]] = [[named]].[[value]])
				OR EXISTS (SELECT 1 FROM {{leafen_database_container_sources}} AS [[member]]
					WHERE [[member]].[[owner]] = [[deleted]].[[owner]] AND [[member]].[[workspace_id]] = [[deleted]].[[workspace_id]]
						AND [[member]].[[data_source_id]] = [[named]].[[value]] AND +[[member]].[[source_container_id]] = ''
						AND [[member]].[[container_id]] != [[deleted]].[[block_id]]))
		ORDER BY [[deleted]].[[block_id]]
	`).Column(&records); err != nil {
		return err
	}
	for _, id := range records {
		if _, err := halfBackDatabaseSettled(app, id, func() error {
			_, _, err := settleDeletedDatabaseSources(app, id)
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}

// endHoldsOfStandingDatabases ends the 30 days after a deletion for good of
// each database that came back to its page since — undone, or with a version of the
// page: those days went on, and the pages of its items opened to no one. A
// hold that ended by itself left its fence on them.
func endHoldsOfStandingDatabases(app core.App) error {
	standing := []struct {
		ID          string `db:"id"`
		WorkspaceID string `db:"workspace_id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT DISTINCT [[database]].[[id]], [[database]].[[workspace_id]]
		FROM {{leafen_pages}} AS [[item]]
		CROSS JOIN {{leafen_database_rows}} AS [[row]] ON [[row]].[[id]] = [[item]].[[id]]
		CROSS JOIN {{leafen_database_container_sources}} AS [[member]]
			ON [[member]].[[owner]] = [[row]].[[owner]] AND [[member]].[[workspace_id]] = [[row]].[[workspace_id]]
			AND [[member]].[[data_source_id]] = [[row]].[[data_source_id]] AND +[[member]].[[source_container_id]] = ''
		CROSS JOIN {{leafen_database_containers}} AS [[database]] ON [[database]].[[id]] = [[member]].[[container_id]]
		WHERE [[item]].[[deletion_job_id]] != '' AND [[item]].[[deletion_job_id]] >= {:held} AND [[item]].[[deletion_job_id]] < {:after}
			AND NOT EXISTS (SELECT 1 FROM {{leafen_database_container_trash}} AS [[trash]] WHERE [[trash]].[[container_id]] = [[database]].[[id]])
			AND NOT EXISTS (SELECT 1 FROM {{leafen_deleted_databases}} AS [[deleted]] WHERE [[deleted]].[[block_id]] = [[database]].[[id]])
	`).Bind(dbx.Params{"held": pageDeletionHoldFencePrefix, "after": pageDeletionHoldFencePrefix + "~"}).All(&standing); err != nil {
		return err
	}
	for _, database := range standing {
		if err := endPageDeletionHold(app, database.WorkspaceID, database.ID); err != nil {
			return err
		}
	}
	return nil
}

var errHalfBackDatabaseLeft = errors.New("the database's sources can't be told to be its own")

// validateHalfBackDatabasesStand is its check: the tables it reads and writes
// are there.
func validateHalfBackDatabasesStand(app core.App) error {
	for _, table := range []string{
		"leafen_blocks", "leafen_data_sources", "leafen_database_containers", "leafen_database_container_sources",
		"leafen_deleted_databases", "leafen_page_deletion_holds",
	} {
		if !app.HasTable(table) {
			return fmt.Errorf("databases half back: the table %s is missing", table)
		}
	}
	return nil
}
