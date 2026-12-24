package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A wiki's pages are its database's, and nothing takes that database from
// its page but undoing the wiki (wiki_database_guards.go). Restoring a
// version of a wiki's page from before it was a wiki, with its databases,
// once did: the page stayed a wiki, its database went to the trash of deleted
// databases as one of the page's own, and the wiki's pages with it, still
// open and nowhere said to be going. After the trash's 30 days they opened to
// no one, and 30 days later they were deleted for good. Undoing such a wiki
// made its page a page and left its pages where they were, in a database on
// no page. Restores no longer do this (page_history_restore_wiki.go).
//
// Each such database a server holds stands on its page again, out of the
// trash and its days, as it is: its pages with their values, places and
// sharing were never changed. Where the page is a wiki, that is its wiki
// again. Where the wiki was undone since, a wiki change makes its pages pages
// again under it, as the undoing should have. Such a page could not be made
// a wiki again, one of its own still in the trash.
//
// What tells such a database from one a person deleted: a person can't delete
// a wiki's, its data source marked as the wiki's until the wiki is undone,
// and a restore of that very page by the one the trash names as its deleter
// ended right after it went there. One without that record stays as it is,
// as does one a person deleted for good out of the trash since.

// lostWikiDatabase is a wiki's database in the trash of deleted databases.
type lostWikiDatabase struct {
	storedDeletedDatabase
	SourceID string `db:"source_id"`
	// Restored is set when a restore of its page put it there; HeldFor names
	// what its 30 days after a deletion for good are for, empty before them.
	Restored bool   `db:"restored"`
	HeldFor  string `db:"held_for"`
	IsWiki   bool   `db:"is_wiki"`
}

// How long after its database went to the trash a restore's receipt may be:
// both are written in one change of the page.
const lostWikiDatabaseRestoreMost = 10 * time.Minute

func loadLostWikiDatabases(app core.App) ([]lostWikiDatabase, error) {
	lost := []lostWikiDatabase{}
	err := app.DB().NewQuery(`
		SELECT [[deleted]].[[block_id]], [[deleted]].[[owner]], [[deleted]].[[workspace_id]], [[deleted]].[[page_id]],
			[[deleted]].[[data_source_ids]], [[deleted]].[[block_content]], [[deleted]].[[title]],
			[[deleted]].[[deleted_at]], [[deleted]].[[expires_at]], [[source]].[[id]] AS [[source_id]], [[page]].[[is_wiki]],
			EXISTS (SELECT 1 FROM {{leafen_page_history_restore_receipts}} AS [[receipt]]
				WHERE [[receipt]].[[page_id]] = [[deleted]].[[page_id]] AND [[receipt]].[[actor_id]] = [[deleted]].[[deleted_by]]
					AND [[receipt]].[[created_at]] >= [[deleted]].[[deleted_at]]
					AND [[receipt]].[[created_at]] <= [[deleted]].[[deleted_at]] + {:most}) AS [[restored]],
			COALESCE((SELECT [[request_id]] FROM {{leafen_page_deletion_holds}} WHERE [[page_id]] = [[deleted]].[[block_id]]), '') AS [[held_for]]
		FROM {{leafen_deleted_databases}} AS [[deleted]], json_each([[deleted]].[[data_source_ids]]) AS [[named]]
		JOIN {{leafen_data_sources}} AS [[source]] ON [[source]].[[id]] = [[named]].[[value]]
			AND [[source]].[[wiki]] = 1 AND [[source]].[[page_id]] = [[deleted]].[[page_id]]
		JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[deleted]].[[page_id]]
		WHERE NOT EXISTS (SELECT 1 FROM {{leafen_database_container_sources}} AS [[member]]
			WHERE [[member]].[[data_source_id]] = [[source]].[[id]] AND [[member]].[[source_container_id]] = '')
		ORDER BY [[deleted]].[[block_id]]
	`).Bind(dbx.Params{"most": lostWikiDatabaseRestoreMost.Milliseconds()}).All(&lost)
	return lost, err
}

// standLostWikiDatabases is its migration's content: each stands again on its
// own, one that can't left as it was. Run again it finds nothing more to do.
func standLostWikiDatabases(app core.App) error {
	lost, err := loadLostWikiDatabases(app)
	if err != nil {
		return err
	}
	stood, left := 0, 0
	for _, database := range lost {
		if !database.Restored || database.HeldFor != "" && !strings.HasPrefix(database.HeldFor, pageTrashRetentionRequestPrefix) {
			app.Logger().Warn("leafen: a wiki's database in the trash is left there: a person's deletion, or none on record",
				"database", database.BlockID, "restored", database.Restored)
			left++
			continue
		}
		done, err := halfBackDatabaseSettled(app, database.BlockID, func() error { return database.stand(app) })
		if err != nil {
			return err
		}
		if done {
			stood++
		} else {
			left++
		}
	}
	if len(lost) > 0 {
		app.Logger().Info("leafen: wikis' databases taken out of the trash", "stood", stood, "left", left)
	}
	return linkWikiPagesHeldAsBlocks(app)
}

// linkWikiPagesHeldAsBlocks turns the page blocks of a wiki's own pages in
// its body into the wiki's links to them, where a restore of its page put
// them: it wrote a version from before the wiki as it was, also when it left
// the wiki's database, or that was taken out of the trash by hand.
func linkWikiPagesHeldAsBlocks(app core.App) error {
	held := []struct {
		PageID      string `db:"page_id"`
		Owner       string `db:"owner"`
		WorkspaceID string `db:"workspace_id"`
		ID          string `db:"id"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[source]].[[page_id]], [[source]].[[owner]], [[source]].[[workspace_id]], [[block]].[[id]]
		FROM {{leafen_data_sources}} AS [[source]]
		CROSS JOIN {{leafen_blocks}} AS [[block]] ON [[block]].[[page_id]] = [[source]].[[page_id]] AND [[block]].[[type]] = 'child_page'
		CROSS JOIN {{leafen_database_rows}} AS [[row]] ON [[row]].[[id]] = [[block]].[[id]] AND [[row]].[[data_source_id]] = [[source]].[[id]]
		WHERE [[source]].[[wiki]] = 1
			AND EXISTS (SELECT 1 FROM {{leafen_page_history_restore_receipts}} AS [[receipt]] WHERE [[receipt]].[[page_id]] = [[source]].[[page_id]])
			AND EXISTS (SELECT 1 FROM {{leafen_database_container_sources}} AS [[member]]
				WHERE [[member]].[[data_source_id]] = [[source]].[[id]] AND [[member]].[[source_container_id]] = '')
		ORDER BY [[source]].[[page_id]], [[block]].[[position]], [[block]].[[id]]
	`).All(&held); err != nil {
		return err
	}
	edits := map[string]pageLastEdit{}
	for _, block := range held {
		if _, kept := edits[block.PageID]; !kept {
			edit, err := readPageLastEdit(app, block.PageID)
			if err != nil {
				return err
			}
			edits[block.PageID] = edit
		}
		if _, err := halfBackDatabaseSettled(app, block.PageID, func() error {
			return swapChildPageBlocksForWikiLinks(app, block.Owner, block.WorkspaceID, leafenSystemAuthorID, []string{block.ID})
		}); err != nil {
			return err
		}
	}
	for _, pageID := range workspaceExportSortedKeys(edits) {
		page, err := app.FindRecordById(pagesCollection, pageID)
		if err != nil {
			return err
		}
		if err := restorePageLastEdit(app, page, edits[pageID].EditedAt, edits[pageID].EditedBy); err != nil {
			return err
		}
	}
	return nil
}

// validateLostWikiDatabasesStand is its check: the tables it reads and writes
// are there.
func validateLostWikiDatabasesStand(app core.App) error {
	for _, table := range []string{
		"leafen_blocks", "leafen_data_sources", "leafen_deleted_databases", "leafen_page_deletion_holds",
		"leafen_page_history_restore_receipts", "leafen_wiki_mutations", "leafen_jobs",
	} {
		if !app.HasTable(table) {
			return fmt.Errorf("wikis' databases in the trash: the table %s is missing", table)
		}
	}
	return nil
}

// stand puts the database's block back at the end of its page, which takes
// it out of the trash and ends its days there, and has a wiki undone since
// finish. The blocks its pages have on the page are the wiki's links to them
// again once it stands (linkWikiPagesHeldAsBlocks).
func (lost lostWikiDatabase) stand(app core.App) error {
	page, err := app.FindRecordById(pagesCollection, lost.PageID)
	if err != nil {
		return err
	}
	edit, err := readPageLastEdit(app, lost.PageID)
	if err != nil {
		return err
	}
	batch, err := loadStructuralMutationBatch(app, lost.PageID, map[string]*structuralMutationBatch{})
	if err != nil {
		return err
	}
	content, err := deletedDatabaseBlockShowingView(app, lost.storedDeletedDatabase)
	if err != nil {
		return err
	}
	end, err := endOfChildPageContainer(batch.doc, "")
	if err != nil {
		return err
	}
	if err := applyRecordedDatabaseStep(app, lost.Owner, lost.WorkspaceID, leafenSystemAuthorID, lost.PageID,
		"wiki-database-stands:"+newDiagnosticReference()+":"+lost.BlockID, batch, []graphOperation{{
			Kind: graphOperationKindUpsertBlock, Block: &graphBlock{
				ID: lost.BlockID, AfterID: end.After, Position: "p0000000000", Type: graphBlockTypeInlineDatabase, Content: content,
			},
		}}); err != nil {
		return err
	}
	if err := endPageDeletionHold(app, lost.WorkspaceID, lost.BlockID); err != nil {
		return err
	}
	if page, err = app.FindRecordById(pagesCollection, lost.PageID); err != nil {
		return err
	}
	if err := restorePageLastEdit(app, page, edit.EditedAt, edit.EditedBy); err != nil {
		return err
	}
	if stands, err := lost.stands(app); err != nil || !stands {
		return errors.Join(err, errHalfBackDatabaseLeft)
	}
	if lost.IsWiki {
		return nil
	}
	return lost.finishUndoing(app, page)
}

// stands reports whether the database is its page's again, out of the trash,
// with none of its pages closed.
func (lost lostWikiDatabase) stands(app core.App) (bool, error) {
	stands := false
	err := app.DB().NewQuery(`
		SELECT EXISTS (SELECT 1 FROM {{leafen_database_container_sources}}
				WHERE [[container_id]] = {:blockId} AND [[data_source_id]] = {:sourceId} AND [[page_id]] = {:pageId})
			AND EXISTS (SELECT 1 FROM {{leafen_blocks}} WHERE [[id]] = {:blockId} AND [[page_id]] = {:pageId})
			AND NOT EXISTS (SELECT 1 FROM {{leafen_deleted_databases}} WHERE [[block_id]] = {:blockId})
			AND NOT EXISTS (SELECT 1 FROM {{leafen_page_deletion_holds}} WHERE [[page_id]] = {:blockId})
	`).Bind(dbx.Params{"blockId": lost.BlockID, "sourceId": lost.SourceID, "pageId": lost.PageID}).Row(&stands)
	return stands, err
}

// finishUndoing has a wiki change make the database's pages pages under
// their page, as undoing the wiki does, and take the database away. It is no
// one's act.
func (lost lostWikiDatabase) finishUndoing(app core.App, page *core.Record) error {
	workspace, err := app.FindRecordById(workspacesCollection, lost.WorkspaceID)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(wikiDatabaseJobPayload{LeafenOwn: true})
	if err != nil {
		return err
	}
	now, revision := time.Now().UTC().UnixMilli(), page.GetInt("wiki_revision")
	requestID := "wiki-database-stands:" + lost.BlockID
	return insertWikiMutationJob(app, storedWikiMutation{
		ID: core.GenerateDefaultRandomId(), ActorID: workspacePermissionOwnerID(workspace), WorkspaceOwnerID: lost.Owner,
		WorkspaceID: lost.WorkspaceID, RootPageID: lost.PageID, TargetPageID: lost.PageID, Operation: wikiOperationUndo,
		ExpectedRevision: revision, TargetRevision: max(revision, 1), Phase: wikiMutationPhaseApplying,
		RequestHash:  wikiMutationRequestHash(lost.PageID, wikiMutationInput{RequestID: requestID, Operation: wikiOperationUndo}),
		OwnerIDsJSON: "[]", Status: durableJobStatusQueued, PayloadJSON: string(payload), Revision: 1, ItemCount: 1,
		CreatedAt: now, UpdatedAt: now,
	}, requestID, page)
}
