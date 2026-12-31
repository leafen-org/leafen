package app

import (
	"encoding/json"
	"maps"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What is closed while a copy runs stays out of it. Whoever manages a page
// changes what it shares without waiting for a copy that reads it
// (sharingPastCopy), so the copy asks again of each page as it comes to it,
// and of the page under its hand at every turn: one its maker may no longer
// open — for a visitor's copy, one the site no longer shows — is left out
// with what is under it, or taken back where part of it was copied already.
// A database's items are asked about again as their window is copied, and a
// page's files before their copying. The copy's top closed ends the copy with
// its reason, and what it made goes (sourceReadable). Before, the copy asked
// only as it first read the tree, and took a page unlinked, or moved off its
// site, a second later.

// pageDuplicationPageClosed says a page the copy found under its top is one
// its maker may no longer open, or its site no longer shows.
func pageDuplicationPageClosed(app core.App, job storedPageDuplicationJob, pageID string) (bool, error) {
	if !pageDuplicationReadsAsActor(job) {
		return siteCopyPageClosed(app, job, pageID)
	}
	left, err := copyUnreadablePages(app, job.ActorID, job.sourceWorkspace(), []string{pageID})
	_, closed := left[pageID]
	return closed, err
}

// siteCopyPageClosed says a page is under its site's page no longer: unlinked
// from the pages above or under one that is, moved elsewhere, or in the
// trash. It reads the pages themselves rather than the site's graph, which
// follows them a moment later and is empty while a site published again has
// it made anew. Whether the site is up is sourceReadable's to say.
func siteCopyPageClosed(app core.App, job storedPageDuplicationJob, pageID string) (bool, error) {
	var root string
	if err := app.DB().NewQuery(`SELECT [[root_page_id]] FROM {{leafen_public_share_links}} WHERE [[id]]={:link}`).
		Bind(dbx.Params{"link": job.SourcePublicLinkID}).Row(&root); err != nil {
		return false, err
	}
	above, err := loadPageAccessAncestorIDs(app, job.sourceWorkspace(), pageID)
	if isPermissionDenied(err) || err == nil && !slices.Contains(above, root) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	trashed, err := loadPageTrashEffects(app, []string{pageID})
	return len(trashed) > 0, err
}

// takeBackClosedPageDuplicationItem leaves out the page under the copy's hand
// once it is closed to the copy: what was copied of it is taken away, a
// turn's worth at a time, as a failed copy's pages are, and the copy goes on
// with the next. It says whether it did any of that; begun, it goes on to
// the end whatever the page has become. No page under this one is made yet:
// a copy makes the pages of one depth before those below them.
func takeBackClosedPageDuplicationItem(app core.App, job storedPageDuplicationJob) (bool, error) {
	held, err := pageDuplicationHeldPage(app, job.ID)
	if err != nil || held == "" || held == job.SourceRootPageID {
		return false, err
	}
	item := storedPageDuplicationItem{}
	if err := app.DB().NewQuery(`
		SELECT [[job_id]],[[source_page_id]],[[target_page_id]],[[page_created]],[[copied]],[[cleanup_lane]]
		FROM {{leafen_page_duplication_items}}
		WHERE [[job_id]]={:jobId} AND [[source_page_id]]={:sourcePageId}
	`).Bind(dbx.Params{"jobId": job.ID, "sourcePageId": held}).One(&item); err != nil {
		return false, err
	}
	if item.Copied {
		return false, nil
	}
	if item.CleanupLane == 0 {
		if closed, err := pageDuplicationPageClosed(app, job, held); err != nil || !closed {
			return false, err
		}
	}
	if item.PageCreated {
		emptied, err := newWorkspaceImportCleanupWindow().emptyPage(app, item.TargetPageID, &item.CleanupLane)
		if err != nil {
			return false, err
		}
		if !emptied {
			_, err := app.DB().NewQuery(`
				UPDATE {{leafen_page_duplication_items}} SET [[cleanup_lane]]={:lane}, [[updated_at]]={:updatedAt}
				WHERE [[job_id]]={:jobId} AND [[source_page_id]]={:sourcePageId}
			`).Bind(dbx.Params{
				"jobId": job.ID, "sourcePageId": held, "lane": item.CleanupLane, "updatedAt": time.Now().UTC().UnixMilli(),
			}).Execute()
			return true, err
		}
		if err := deletePageDuplicationTarget(app, job, item.TargetPageID); err != nil {
			return false, err
		}
	}
	return true, skipPageDuplicationItem(app, job, item)
}

// forgetPageDuplicationIdentities has nothing the copy writes from here on
// name copies of these that it doesn't make: it names the pages, rows or
// files themselves, as it does what was closed to it from the start.
func forgetPageDuplicationIdentities(app core.App, jobID, kind string, sourceIDs []string) error {
	encoded, err := json.Marshal(sourceIDs)
	if err != nil {
		return err
	}
	_, err = app.DB().NewQuery(`
		DELETE FROM {{leafen_page_duplication_identity_map}}
		WHERE [[job_id]]={:jobId} AND [[kind]]={:kind} AND [[source_id]] IN (SELECT [[value]] FROM json_each({:ids}))
	`).Bind(dbx.Params{"jobId": jobID, "kind": kind, "ids": string(encoded)}).Execute()
	return err
}

// leaveClosedPageDuplicationRows leaves out of a window's database items
// those closed to the copy, or put in the trash, since they were mapped: an
// item stays open to its own changes while its database is copied. A sub-item
// of one comes as an item of its own, as where its item was left out from
// the start.
func leaveClosedPageDuplicationRows(
	app core.App, job storedPageDuplicationJob, state storedPageDuplicationEntityState, rows []pageDuplicationSourceDatabaseRow,
) ([]pageDuplicationSourceDatabaseRow, error) {
	if len(rows) == 0 {
		return rows, nil
	}
	mapped := make([]pageDuplicationDatabaseSourceID, len(rows))
	ids := make([]string, len(rows))
	for index, row := range rows {
		mapped[index], ids[index] = pageDuplicationDatabaseSourceID{ID: row.ID}, row.ID
	}
	left, err := pageDuplicationUnreadableRows(app, job, mapped)
	if err != nil {
		return nil, err
	}
	trashed, err := trashedDatabaseRowIDs(app, ids)
	if err != nil {
		return nil, err
	}
	maps.Copy(left, trashed)
	if len(left) == 0 {
		return rows, nil
	}
	kept, leftIDs, targets := rows[:0:0], []string{}, map[string]string{}
	for _, row := range rows {
		if _, closed := left[row.ID]; closed {
			leftIDs = append(leftIDs, row.ID)
			if _, inTrash := trashed[row.ID]; !inTrash {
				targets[row.TargetID] = row.ID
			} else {
				targets[row.TargetID] = ""
			}
			continue
		}
		if _, closed := left[row.SubitemParentID]; closed {
			row.TargetParentID = ""
		}
		kept = append(kept, row)
	}
	if err := forgetPageDuplicationIdentities(app, job.ID, "row", leftIDs); err != nil {
		return nil, err
	}
	return kept, unnameLeftPageDuplicationRows(app, job, state.TargetPageID, targets)
}

// unnameLeftPageDuplicationRows has the items already copied that name one
// left out since say what they would had it been left out from the start: no
// item above them, and in a relation the item itself, by its copy's ID in
// targets, or nothing where it is in the trash ("").
func unnameLeftPageDuplicationRows(app core.App, job storedPageDuplicationJob, pageID string, targets map[string]string) error {
	encoded, err := json.Marshal(slices.Collect(maps.Keys(targets)))
	if err != nil {
		return err
	}
	if _, err := app.DB().NewQuery(`
		UPDATE {{leafen_database_rows}} SET [[subitem_parent_id]]=''
		WHERE [[owner]]={:ownerId} AND [[page_id]]={:pageId}
			AND [[subitem_parent_id]] IN (SELECT [[value]] FROM json_each({:targets}))
	`).Bind(dbx.Params{"ownerId": job.OwnerID, "pageId": pageID, "targets": string(encoded)}).Execute(); err != nil {
		return err
	}
	cells := []struct {
		PageID       string `db:"page_id"`
		DataSourceID string `db:"data_source_id"`
		RowID        string `db:"row_id"`
		PropertyID   string `db:"property_id"`
		Value        string `db:"value"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT DISTINCT [[named]].[[page_id]],[[named]].[[data_source_id]],[[named]].[[row_id]],[[named]].[[property_id]],[[cell]].[[value]]
		FROM {{leafen_database_relation_items}} AS [[named]] INDEXED BY [[idx_leafen_database_relation_items_target]]
		JOIN {{leafen_database_row_values}} AS [[cell]]
			ON [[cell]].[[row_id]]=[[named]].[[row_id]] AND [[cell]].[[property_id]]=[[named]].[[property_id]]
		WHERE [[named]].[[owner]]={:ownerId} AND [[named]].[[page_id]] IN (
			SELECT [[target_page_id]] FROM {{leafen_page_duplication_items}} WHERE [[job_id]]={:jobId} AND [[page_created]]=1
		) AND [[named]].[[target_row_id]] IN (SELECT [[value]] FROM json_each({:targets}))
	`).Bind(dbx.Params{"ownerId": job.OwnerID, "jobId": job.ID, "targets": string(encoded)}).All(&cells); err != nil {
		return err
	}
	now := time.Now().UTC().UnixMilli()
	for _, cell := range cells {
		named := []string{}
		for _, id := range graphRelationRowIDs(json.RawMessage(cell.Value)) {
			if source, out := targets[id]; out {
				id = source
			}
			if id != "" {
				named = append(named, id)
			}
		}
		value, err := json.Marshal(named)
		if err != nil {
			return err
		}
		if _, err := app.DB().NewQuery(`
			UPDATE {{leafen_database_row_values}} SET [[value]]={:value}, [[updated]]={:now}
			WHERE [[row_id]]={:rowId} AND [[property_id]]={:propertyId}
		`).Bind(dbx.Params{"value": string(value), "now": now, "rowId": cell.RowID, "propertyId": cell.PropertyID}).Execute(); err != nil {
			return err
		}
		if err := replaceDatabaseRelationProjection(
			app, job.OwnerID, job.WorkspaceID, cell.PageID, cell.DataSourceID, cell.RowID, cell.PropertyID, string(value), now,
		); err != nil {
			return err
		}
	}
	return nil
}

// leaveClosedPageDuplicationFile leaves out a file not yet copied whose page
// is closed to the copy since it was found there, or that is itself
// (pageDuplicationFileClosed), and says whether it did. Another page of the
// copy that shows it brings it in its turn
// (inventoryPageDuplicationFilesSinceMapping).
func leaveClosedPageDuplicationFile(app core.App, job storedPageDuplicationJob, file storedPageDuplicationFile) (bool, error) {
	if file.SourcePageID == "" {
		return false, nil
	}
	left := false
	err := app.RunInTransaction(func(txApp core.App) error {
		closed, err := pageDuplicationFileClosed(txApp, job, file)
		if err != nil || !closed {
			return err
		}
		left = true
		if err := forgetPageDuplicationIdentities(txApp, job.ID, "file", []string{file.SourceFileID}); err != nil {
			return err
		}
		_, err = txApp.DB().NewQuery(`
			DELETE FROM {{leafen_page_duplication_files}}
			WHERE [[job_id]]={:jobId} AND [[source_file_id]]={:fileId} AND [[status]]='pending'
		`).Bind(dbx.Params{"jobId": job.ID, "fileId": file.SourceFileID}).Execute()
		return err
	})
	return left && err == nil, err
}

// pageDuplicationFileClosed is whether the copy may not take a file it found:
// its page is closed to it, or its maker may no longer read it, whatever
// holds it. That none of the page's own references brings it now
// (pageDuplicationBroughtFiles) doesn't say so: a template's and a button's
// files and those the settings name come by routes of their own, and what is
// in an item's body the page may name in its versions alone. A visitor's copy
// reads as the system, so what the site shows is asked of each of them.
func pageDuplicationFileClosed(app core.App, job storedPageDuplicationJob, file storedPageDuplicationFile) (bool, error) {
	if file.SourcePageID != job.SourceRootPageID {
		if closed, err := pageDuplicationPageClosed(app, job, file.SourcePageID); err != nil || closed {
			return closed, err
		}
	}
	if pageDuplicationReadsAsActor(job) {
		_, err := job.sourceReader().readWorkspaceFile(app, file.SourceFileID)
		if isPermissionDenied(err) {
			return true, nil
		}
		return false, err
	}
	references := []pageDuplicationFileReference{}
	if err := app.DB().NewQuery(`
		SELECT [[page_id]] AS [[source_page_id]],[[owner_kind]],[[owner_id]],[[property_id]],[[file_id]] AS [[source_file_id]]
		FROM {{leafen_file_references}} INDEXED BY [[idx_leafen_file_references_file]]
		WHERE [[file_id]]={:fileId} AND [[workspace_id]]={:workspaceId} AND [[page_id]]={:pageId}
	`).Bind(dbx.Params{
		"fileId": file.SourceFileID, "workspaceId": job.sourceWorkspace(), "pageId": file.SourcePageID,
	}).All(&references); err != nil {
		return false, err
	}
	if brought, err := pageDuplicationBroughtFiles(app, job, references); err != nil || len(brought) > 0 {
		return false, err
	}
	for _, reference := range references {
		if shown, err := siteCopyTemplateFileShown(app, reference); err != nil || shown {
			return false, err
		}
	}
	within, err := siteCopyOwnPageFileReferences(app, job, file)
	if err != nil {
		return false, err
	}
	// A file nothing here names, a brought emoji's picture say, is the copy's
	// for another reason.
	if len(references)+len(within) == 0 {
		return false, nil
	}
	shown, err := siteCopyFileReferences(app, within)
	return len(shown) == 0, err
}

// siteCopyOwnPageFileReferences are the references to the file in the bodies
// and covers of the own pages of the page's databases that a site shows: the
// items its views list and the templates not deleted.
func siteCopyOwnPageFileReferences(
	app core.App, job storedPageDuplicationJob, file storedPageDuplicationFile,
) ([]pageDuplicationFileReference, error) {
	references := []pageDuplicationFileReference{}
	err := app.DB().NewQuery(`
		SELECT [[reference]].[[page_id]] AS [[source_page_id]],[[reference]].[[owner_kind]],[[reference]].[[owner_id]],
			[[reference]].[[property_id]],[[reference]].[[file_id]] AS [[source_file_id]]
		FROM {{leafen_file_references}} AS [[reference]] INDEXED BY [[idx_leafen_file_references_file]]
		WHERE [[reference]].[[file_id]]={:fileId} AND [[reference]].[[workspace_id]]={:workspaceId}
			AND [[reference]].[[owner_kind]] IN ({:block},{:cover})
			AND (EXISTS (SELECT 1 FROM {{leafen_database_rows}} AS [[row]]
					WHERE [[row]].[[id]]=[[reference]].[[page_id]] AND [[row]].[[page_id]]={:pageId}
						AND ` + databaseRowNotTrashedSQL("[[row]].[[id]]") + `
						AND NOT ` + databaseRowApartSQL("[[row]].[[id]]") + `)
				OR EXISTS (SELECT 1 FROM {{leafen_database_templates}} AS [[template]]
					WHERE [[template]].[[id]]=[[reference]].[[page_id]] AND [[template]].[[page_id]]={:pageId}
						AND NOT EXISTS (SELECT 1 FROM {{leafen_database_toolbar_template_state}} AS [[state]]
							WHERE [[state]].[[template_id]]=[[template]].[[id]] AND [[state]].[[deleted_at]]!='')))
	`).Bind(dbx.Params{
		"fileId": file.SourceFileID, "workspaceId": job.sourceWorkspace(), "pageId": file.SourcePageID,
		"block": productFileReferenceOwnerBlock, "cover": productFileReferenceOwnerPageCover,
	}).All(&references)
	return references, err
}

// siteCopyTemplateFileShown is whether a visitor's copy takes the file a
// template holds: its icon, or what it presets in a property the site shows.
func siteCopyTemplateFileShown(app core.App, reference pageDuplicationFileReference) (bool, error) {
	sourceID := ""
	if reference.OwnerKind != productFileReferenceOwnerTemplate {
		return false, nil
	}
	found, err := queryRow(app.DB().NewQuery(`SELECT [[data_source_id]] FROM {{leafen_database_templates}} WHERE [[id]]={:id}`).
		Bind(dbx.Params{"id": reference.OwnerID}), &sourceID)
	if err != nil || !found || reference.PropertyID == "" {
		return found, err
	}
	return propertyShownAnyone(app, sourceID, "", reference.PropertyID)
}

// letUnusedPageDuplicationFilesGo has the files a finished copy brought for
// what it then left out go their usual way, after the usual grace, as a block
// copy's do (endBlockCopyFiles).
func letUnusedPageDuplicationFilesGo(app core.App, job storedPageDuplicationJob) error {
	unused := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[file]].[[target_file_id]] FROM {{leafen_page_duplication_files}} AS [[file]]
		WHERE [[file]].[[job_id]]={:jobId} AND [[file]].[[status]]='copied' AND NOT EXISTS (
			SELECT 1 FROM {{leafen_file_references}} AS [[reference]] WHERE [[reference]].[[file_id]]=[[file]].[[target_file_id]]
		)
	`).Bind(dbx.Params{"jobId": job.ID}).Column(&unused); err != nil {
		return err
	}
	return reconcileProductFileReferenceLifecycle(app, job.WorkspaceID, unused)
}

// sharingPastCopy is a decision to change what a page shares, which a copy
// that reads the page doesn't hold up. The copy holds the page's content
// still for its windows, and sharing is none of it: held too, whoever could
// duplicate a published page kept its owner from closing it for as long as
// they went on (6 s for a table of 2,000 items, and 42 of 45 s with five
// people duplicating it in turn). A copy still being made waits until it is
// whole, as does every other hold.
func sharingPastCopy(app core.App, authorization pageAuthorization, err error) (pageAuthorization, error) {
	held := pageHoldDenialOf(err)
	if held == nil || held.busy != pageBusyCopying || held.authorization.Page == nil {
		return authorization, err
	}
	underWay, readErr := pageDuplicationTargetUnderWay(app, held.authorization.Page)
	if readErr != nil {
		return pageAuthorization{}, readErr
	}
	if underWay {
		return authorization, err
	}
	return held.authorization, nil
}
