package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A source kept in the trash where it stands goes for good when its 30 days
// end, or when a person deletes it from the trash for good: it takes the 30
// days a deletion for good keeps (database_deletion_hold.go), then the trash's
// retention deletes it with its pages. Its database lets it go first, in the
// trash's own forms. One whose database keeps another source of its own
// leaves it as a database of its own in the trash, held
// (notion_data_source_trash.go); one that was all its
// database had takes the database with it — an inline database's block goes
// to the trash of deleted blocks, held, and a full-page database's
// page is deleted for good as a page from the trash is — whole, the source
// out of the trash where it stood, so what the owner brings back from the
// hold is the database with its rows. The trash's runner
// ends them a few a turn (block_trash_retention_runner.go); one whose page is
// in the trash or that a legal hold keeps waits — its page or its block
// coming back wakes the runner (wakeTrashRetentionForReturnedSources) — and
// one that can't go now waits for the runner's next turn — the store busy or
// unavailable ends the turn, which comes back after the busy store's wait.

const databaseSourcesTrashedInPlaceRetiredPerTurn = 4

type databaseSourceTrashedInPlaceDue struct {
	DataSourceID string `db:"data_source_id"`
	ContainerID  string `db:"container_id"`
	OwnerID      string `db:"owner"`
	WorkspaceID  string `db:"workspace_id"`
	PageID       string `db:"page_id"`
}

// retireDatabaseSourcesTrashedInPlace ends the trash of the sources whose
// time is over, and says whether more wait now and when the next one is due.
func retireDatabaseSourcesTrashedInPlace(
	ctx context.Context, app core.App, rooms workspaceRoomInvalidator, now time.Time,
) (bool, sql.NullInt64, error) {
	nowMillis := now.UTC().UnixMilli()
	// A source deleted for good with its database needs no record.
	if _, err := app.DB().NewQuery(`
		DELETE FROM {{leafen_data_source_trash_in_place}} WHERE NOT EXISTS (
			SELECT 1 FROM {{leafen_data_sources}} AS [[source]]
			WHERE [[source]].[[id]] = {{leafen_data_source_trash_in_place}}.[[data_source_id]]
		)
	`).WithContext(ctx).Execute(); err != nil {
		return false, sql.NullInt64{}, err
	}
	// One whose page a legal hold keeps stays in the trash, as every
	// database there (trashedDatabaseLegalHoldSQL).
	legal, err := trashedDatabaseLegalHoldSQL(app, "[[container]].[[page_id]]", "[[container]].[[workspace_id]]",
		"json_array([[kept]].[[data_source_id]])")
	if err != nil {
		return false, sql.NullInt64{}, err
	}
	due := []databaseSourceTrashedInPlaceDue{}
	if err := app.DB().NewQuery(`
		SELECT [[kept]].[[data_source_id]], [[container]].[[id]] AS [[container_id]], [[container]].[[owner]],
			[[container]].[[workspace_id]], [[container]].[[page_id]]
		FROM {{leafen_data_source_trash_in_place}} AS [[kept]]
		JOIN {{leafen_database_containers}} AS [[container]]
			ON [[container]].[[id]] = [[kept]].[[container_id]] AND [[container]].[[kind]] = 'source'
		WHERE [[kept]].[[expires_at]] <= {:now}
			AND ` + databaseSourceTrashedInPlaceSQL("[[kept]].[[data_source_id]]") + `
			AND NOT ` + legal + `
		ORDER BY [[kept]].[[expires_at]], [[kept]].[[data_source_id]]
	`).Bind(dbx.Params{"now": nowMillis}).WithContext(ctx).All(&due); err != nil {
		return false, sql.NullInt64{}, err
	}
	ygo, _ := app.Store().Get(ygoPersistenceStoreKey).(*pocketBaseYgoPersistence)
	retired := 0
	for _, source := range due {
		if ygo == nil || retired == databaseSourcesTrashedInPlaceRetiredPerTurn {
			break
		}
		done := false
		err := guardedError(app, "database source trash retention", func() (err error) {
			done, err = retireDatabaseSourceTrashedInPlace(ctx, app, rooms, ygo, source)
			return err
		})
		if err != nil {
			if ctx.Err() != nil {
				return false, sql.NullInt64{}, ctx.Err()
			}
			// A store busy or unavailable ends the turn, said as a wait, which comes again soon (block_trash_retention_runner.go).
			if storePassing(err) {
				return false, sql.NullInt64{}, err
			}
			logDurableJobDiagnostic(app, errorCodeJobRunnerFailed, newDiagnosticReference(), source.DataSourceID,
				"data-source.trash-in-place", "retire", err)
			continue
		}
		if done {
			retired++
		}
	}
	next := sql.NullInt64{}
	err = app.DB().NewQuery(`
		SELECT MIN([[expires_at]]) FROM {{leafen_data_source_trash_in_place}} WHERE [[expires_at]] > {:now}
	`).Bind(dbx.Params{"now": nowMillis}).WithContext(ctx).Row(&next)
	return retired == databaseSourcesTrashedInPlaceRetiredPerTurn, next, err
}

// retireDatabaseSourceTrashedInPlace lets one source's database let it go,
// held; false is one that waits.
func retireDatabaseSourceTrashedInPlace(
	ctx context.Context, app core.App, rooms workspaceRoomInvalidator, ygo *pocketBaseYgoPersistence,
	due databaseSourceTrashedInPlaceDue,
) (bool, error) {
	if trashed, err := pageInTrashPath(app, due.PageID); err != nil || trashed {
		return false, err
	}
	workspace, err := app.FindRecordById(workspacesCollection, due.WorkspaceID)
	if err != nil {
		return false, err
	}
	page, err := app.FindRecordById(pagesCollection, due.PageID)
	if err != nil {
		return false, err
	}
	stored := ""
	if err := app.DB().NewQuery(`SELECT [[content]] FROM {{leafen_blocks}} WHERE [[id]] = {:id} AND [[page_id]] = {:pageId}`).
		Bind(dbx.Params{"id": due.ContainerID, "pageId": due.PageID}).Row(&stored); err != nil {
		return false, err
	}
	content, err := parseDatabaseContainerBlockContent(json.RawMessage(stored))
	if err != nil || !content.trashedInPlace(due.DataSourceID) {
		return false, err
	}
	// The trash's retention works as the system (system_job_access.go), as a
	// trashed database's does. What it changes on the database's page is no
	// one's edit: Leafen's own upkeep (contentGraphMutationHooks.LeafenOwn) —
	// a version Leafen's in the page's history, no line in the workspace's
	// updates or its audit, no event for a webhook or an app — and the page
	// keeps who edited it last and when (KeepsEditTime). Before, the page of
	// a member's source showed the workspace's owner, who had done nothing
	// there, as its last editor and in its history, updates and audit
	// (2026-12-05). A hold it takes names no one in the owner's list of pages
	// deleted for good, as the trash's own 30 days
	// (pageTrashRetentionRequestPrefix); one a person's deletion for good took
	// of the source goes on as its database's, theirs.
	system := systemJobSubjectFor(workspace)
	others := slices.DeleteFunc(content.ownDataSourceIDs(), func(id string) bool { return id == due.DataSourceID })
	switch {
	case len(others) > 0:
		return true, detachDatabaseSourceTrashedInPlace(ctx, ygo, system, due)
	case isFullPageDatabase(page):
		// Its time in the trash is its source's, already over: it goes as a
		// page deleted for good from the trash does, its page's hold standing
		// for one a person's deletion took of the source
		// (holdRetiredSourcePage). The page goes whole,
		// its source taken out of the trash where it stood: the hold stands
		// for the source's deletion, so the owner's Restore — the API's
		// recover, then the page's restore — brings the database back with
		// its rows. Kept in the trash there, the source stayed in it after
		// the Restore, its rows listed in the trash and gone for good 30
		// days on. Source back, put in the trash and held in one commit: a
		// page left in the trash unheld — the store busy between them — would
		// wait there as one in the trash, 30 days more.
		hold := storedPageDeletionHold{}
		_, err := ygo.applyContentGraphMutationContext(ctx, system.actorID(), due.PageID,
			graphMutationInput{MutationID: "data-source-trash-retention:" + newDiagnosticReference()},
			contentGraphMutationHooks{
				LeafenOwn: true, KeepsEditTime: true,
				Authorize: systemPageBodyWrite(system, due.PageID),
				Prepare:   retiredSourceBackInDatabase(due),
				AfterApply: func(txApp core.App, _ pageAuthorization, _ *crdt.Doc) error {
					if err := trashSourceDatabasePage(txApp, system, due.PageID); err != nil {
						return err
					}
					var err error
					hold, err = holdRetiredSourcePage(txApp, system, due)
					return err
				},
			},
		)
		if err != nil {
			return false, err
		}
		if rooms != nil {
			return true, invalidatePermanentPageRooms(rooms, hold.WorkspaceID)
		}
		return true, nil
	}
	_, err = ygo.applyContentGraphMutationContext(ctx, system.actorID(), due.PageID,
		graphMutationInput{
			MutationID: "data-source-trash-retention:" + newDiagnosticReference(),
			Operations: []graphOperation{{
				Kind: graphOperationKindDeleteBlock, Deletion: &graphBlockDelete{BlockID: due.ContainerID},
			}},
		},
		contentGraphMutationHooks{
			LeafenOwn: true, KeepsEditTime: true,
			Authorize:             systemPageBodyWrite(system, due.PageID),
			BeforeApplyOperations: captureRecoverableBlockTrash(due.ContainerID, system.actorID()),
			AfterApply: func(txApp core.App, _ pageAuthorization, _ *crdt.Doc) error {
				// Its block goes whole too, its source out of the trash where
				// it stood, as the full-page database's above: kept in it, the
				// Restore brought the block back with its source still there,
				// and the trash's next cleanup, its time over, took it back to
				// its hold.
				if _, err := restoreNotionDataSourceInTrashedDatabase(txApp, notionDataSourceTrashState{
					RootBlockID: sql.NullString{String: due.ContainerID, Valid: true},
					PageID:      due.PageID, ContainerID: due.ContainerID, DataSource: due.DataSourceID,
				}); err != nil {
					return err
				}
				return holdRetiredSourceDatabase(txApp, due.ContainerID, due.DataSourceID, system.actorID())
			},
		},
	)
	return err == nil, err
}

// holdRetiredSourcePage holds the page of a full-page database whose last
// source's time in the trash where it stood is over, the page just put in
// the trash, as holdRetiredSourceDatabase holds an inline database's block:
// the hold a person's deletion for good took of the source goes on as the
// page's, with who deleted it and the days it has left, its source's fence
// on its items' pages giving way to the page's; else the trash's own 30 days
// take it now. Before, the page took the trash's own 30 days either way: the
// owner's list named no one, as for a page whose time in the trash ended,
// and counted the 30 days again from the cleanup, where an inline
// database's line kept the person and the day they deleted it.
func holdRetiredSourcePage(
	app core.App, system systemJobSubject, due databaseSourceTrashedInPlaceDue,
) (storedPageDeletionHold, error) {
	person, err := loadPageDeletionHold(app, due.DataSourceID)
	if errors.Is(err, sql.ErrNoRows) {
		hold, _, err := holdPageForPermanentDeletion(app, system, due.PageID,
			pageTrashRetentionRequestPrefix+"data-source:"+due.DataSourceID)
		return hold, err
	}
	if err != nil {
		return storedPageDeletionHold{}, err
	}
	// As a page's own deletion for good, one a Markdown replace is writing
	// waits (holdPageForPermanentDeletion).
	if leased, err := workspaceMarkdownReplacePageLeased(app, due.PageID, ""); err != nil {
		return storedPageDeletionHold{}, err
	} else if leased {
		return storedPageDeletionHold{}, errPagePermanentDeleteConflict
	}
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_page_deletion_holds}} SET [[page_id]] = {:pageId} WHERE [[page_id]] = {:sourceId}
	`).Bind(dbx.Params{"pageId": due.PageID, "sourceId": due.DataSourceID}).Execute(); err != nil {
		return storedPageDeletionHold{}, err
	}
	// Its items' pages are behind the page's fence, under it.
	if err := endPageDeletionHold(app, person.WorkspaceID, due.DataSourceID); err != nil {
		return storedPageDeletionHold{}, err
	}
	page, err := app.FindRecordById(pagesCollection, due.PageID)
	if err != nil {
		return storedPageDeletionHold{}, err
	}
	page.Set("deletion_job_id", pageDeletionFence(due.PageID))
	if err := savePageKeepingLastEdit(app, page); err != nil {
		return storedPageDeletionHold{}, err
	}
	if err := checkPeopleGuests(app, person.WorkspaceID); err != nil {
		return storedPageDeletionHold{}, err
	}
	person.PageID = due.PageID
	return person, nil
}

// systemPageBodyWrite lets the system write the page's body.
func systemPageBodyWrite(system systemJobSubject, pageID string) func(core.App) (pageAuthorization, error) {
	return func(txApp core.App) (pageAuthorization, error) {
		return system.authorizePageBody(txApp, pageID, permissionWorkspaceWrite)
	}
}

// retiredSourceBackInDatabase is the change that takes a source whose time
// in the trash where it stands is over out of it, in its database's block,
// as the database goes whole with it.
func retiredSourceBackInDatabase(
	due databaseSourceTrashedInPlaceDue,
) func(core.App, pageAuthorization, *crdt.Doc) (contentGraphMutationPreparation, error) {
	return func(txApp core.App, _ pageAuthorization, doc *crdt.Doc) (contentGraphMutationPreparation, error) {
		entry, content, err := notionDataSourceContainerBlock(doc, due.ContainerID)
		if err != nil {
			return contentGraphMutationPreparation{}, err
		}
		if !content.trashedInPlace(due.DataSourceID) {
			return contentGraphMutationPreparation{}, errDatabaseRowPageConflict
		}
		trashed := slices.DeleteFunc(slices.Clone(content.TrashedDataSourceIDs), func(id string) bool {
			return id == due.DataSourceID
		})
		block, err := notionDatabaseBlockWithTrashedSources(
			txApp, entry, due.ContainerID, due.PageID, due.OwnerID, trashed, "",
		)
		if err != nil {
			return contentGraphMutationPreparation{}, err
		}
		return contentGraphMutationPreparation{Operations: []graphOperation{{
			Kind: graphOperationKindUpsertBlock, Block: block,
		}}}, nil
	}
}

// trashSourceDatabasePage puts a full-page database whose last source's 30
// days are over into the trash, as Leafen's own upkeep of its page
// (page_metadata_upkeep.go).
func trashSourceDatabasePage(app core.App, system systemJobSubject, pageID string) error {
	status := pageMetadataApplied
	err := app.RunInTransaction(func(txApp core.App) error {
		current, err := txApp.FindRecordById(pagesCollection, pageID)
		if err != nil {
			return err
		}
		input := pageMetadataInput{
			Title: current.GetString("title"), ParentID: current.GetString("parent_id"), InTrash: true,
			MutationID: "data-source-trash-retention:" + newDiagnosticReference(), BaseCursor: current.GetInt("cursor"),
		}
		_, status, err = applyPageMetadataTransactionWithLock(
			txApp, leafenUpkeepSubject{system}, pageID, input, pageMetadataRequestHash(pageID, input), pageLockIgnored,
		)
		return err
	})
	if err == nil && status != pageMetadataApplied {
		return errDatabaseRowPageConflict
	}
	return err
}

// detachDatabaseSourceTrashedInPlace takes the source out of its database,
// which keeps its other sources, as a database of its own in the trash, held.
func detachDatabaseSourceTrashedInPlace(
	ctx context.Context, ygo *pocketBaseYgoPersistence, system systemJobSubject, due databaseSourceTrashedInPlaceDue,
) error {
	var entry structuralBlockMetadata
	view := ""
	_, err := ygo.applyContentGraphMutationContext(ctx, system.actorID(), due.PageID,
		graphMutationInput{MutationID: "data-source-trash-retention:" + newDiagnosticReference()},
		contentGraphMutationHooks{
			Authorize: systemPageBodyWrite(system, due.PageID), LeafenOwn: true, KeepsEditTime: true,
			Prepare: func(txApp core.App, _ pageAuthorization, doc *crdt.Doc) (contentGraphMutationPreparation, error) {
				current, content, err := notionDataSourceContainerBlock(doc, due.ContainerID)
				if err != nil {
					return contentGraphMutationPreparation{}, err
				}
				if !content.trashedInPlace(due.DataSourceID) {
					return contentGraphMutationPreparation{}, errDatabaseRowPageConflict
				}
				// A copy of this database may keep its tabs for the source, linked
				// to it (database_copy_trash.go): they read as linking one gone
				// for good once it goes (database_gone_links_live.go).
				remaining := slices.DeleteFunc(content.dataSourceIDs(), func(id string) bool { return id == due.DataSourceID })
				block, err := notionDataSourceMembershipBlock(txApp, current, due.ContainerID, due.PageID, due.OwnerID, remaining)
				if err != nil {
					return contentGraphMutationPreparation{}, err
				}
				err = txApp.DB().NewQuery(`
					SELECT [[id]] FROM {{leafen_database_views}}
					WHERE [[owner]]={:owner} AND [[page_id]]={:pageId} AND [[data_source_id]]={:sourceId} AND [[container_id]]=''
					ORDER BY [[position]], [[id]] LIMIT 1
				`).Bind(dbx.Params{"owner": due.OwnerID, "pageId": due.PageID, "sourceId": due.DataSourceID}).Row(&view)
				if errors.Is(err, sql.ErrNoRows) {
					return contentGraphMutationPreparation{}, errDatabaseRowPageConflict
				}
				entry = current
				return contentGraphMutationPreparation{Operations: []graphOperation{{
					Kind: graphOperationKindUpsertBlock, Block: block,
				}}}, err
			},
			AfterApply: func(txApp core.App, page pageAuthorization, doc *crdt.Doc) error {
				order, err := structuralOrder(doc, entry.ParentID)
				if err != nil {
					return err
				}
				successorID := ""
				if index := structuralIndex(order, due.ContainerID); index >= 0 && index+1 < len(order) {
					successorID = order[index+1]
				}
				rootID, err := persistDetachedDataSourceTrash(
					txApp, page, system.actorID(), due.ContainerID, successorID, entry.ParentID, due.DataSourceID, view,
				)
				if err != nil {
					return err
				}
				return holdRetiredSourceDatabase(txApp, rootID, due.DataSourceID, system.actorID())
			},
		},
	)
	return err
}
