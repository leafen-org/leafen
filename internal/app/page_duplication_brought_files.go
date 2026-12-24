package app

import (
	"encoding/json"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A copy brings only the files of what it carries. It takes no comments,
// version history, blocks in the trash or site settings, so their files stay
// behind, as do those of database items, databases and deleted properties in
// the trash and, in a copy without content, of every item. A database's
// templates in a copy within its workspace go on naming the files the
// source's templates preset (remapDatabaseTemplateCopyProperties); into
// another workspace the live templates' presets come with their sources
// instead (takePageDuplicationDatabasePageFiles), and a deleted one's stay. A copy
// within its workspace goes on naming the files its items' icons
// name, as their covers and bodies do (duplicatePageDuplicationRowPages), so
// it makes no copies of those either. Before, every file a page referred to
// was copied, and the ones nothing in the copy named stayed until the
// cleanup of unused files took them. What a view's and a property's settings
// and a button's steps name comes as their text is written
// (page_duplication_named_files.go), but for a form's pictures a published
// site shows. A kind of reference not named here comes, as what holds it does.

// pageDuplicationCarriedFileReferences are the references among references
// whose files what the copy carries names.
func pageDuplicationCarriedFileReferences(
	app core.App, job storedPageDuplicationJob, references []pageDuplicationFileReference,
) ([]pageDuplicationFileReference, error) {
	rowIDs, sourceIDs, propertyIDs, blockIDs := []string{}, []string{}, []string{}, []string{}
	for _, reference := range references {
		switch reference.OwnerKind {
		case productFileReferenceOwnerBlock:
			blockIDs = append(blockIDs, reference.OwnerID)
		case productFileReferenceOwnerRow, productFileReferenceOwnerDatabaseRowPageIcon:
			rowIDs = append(rowIDs, reference.OwnerID)
			propertyIDs = append(propertyIDs, reference.PropertyID)
		case productFileReferenceOwnerDataSourceIcon, productFileReferenceOwnerDataSourceCover:
			sourceIDs = append(sourceIDs, reference.OwnerID)
		}
	}
	rows, err := pageDuplicationCarriedRows(app, job, rowIDs)
	if err != nil {
		return nil, err
	}
	sources, err := pageDuplicationCarriedDataSources(app, job, sourceIDs)
	if err != nil {
		return nil, err
	}
	deleted, err := deletedDatabaseProperties(app, propertyIDs)
	if err != nil {
		return nil, err
	}
	buttons, err := buttonBlockIDs(app, blockIDs)
	if err != nil {
		return nil, err
	}
	isRow, isSource, isDeleted := pageDuplicationIDSet(rows), pageDuplicationIDSet(sources), pageDuplicationIDSet(deleted)
	isButton := pageDuplicationIDSet(buttons)
	carried := make([]pageDuplicationFileReference, 0, len(references))
	for _, reference := range references {
		comes := true
		switch reference.OwnerKind {
		case productFileReferenceOwnerComment, productFileReferenceOwnerPageHistory, productFileReferenceOwnerPageHistoryNamed,
			productFileReferenceOwnerBlockTrash, productFileReferenceOwnerSitePreviewImage,
			productFileReferenceOwnerSiteFavicon, productFileReferenceOwnerTemplate, productFileReferenceOwnerDatabaseProperty:
			comes = false
		case productFileReferenceOwnerDatabaseView:
			comes = !pageDuplicationReadsAsActor(job)
		case productFileReferenceOwnerBlock:
			comes = !isButton[reference.OwnerID]
		case productFileReferenceOwnerRow:
			comes = isRow[reference.OwnerID] && !isDeleted[reference.PropertyID]
		case productFileReferenceOwnerDatabaseRowPageIcon:
			comes = job.crossWorkspace() && isRow[reference.OwnerID]
		case productFileReferenceOwnerDataSourceIcon, productFileReferenceOwnerDataSourceCover:
			comes = isSource[reference.OwnerID]
		}
		if comes {
			carried = append(carried, reference)
		}
	}
	return carried, nil
}

// buttonBlockIDs are the buttons among blockIDs.
func buttonBlockIDs(app core.App, blockIDs []string) ([]string, error) {
	buttons := []string{}
	if len(blockIDs) == 0 {
		return buttons, nil
	}
	encoded, err := json.Marshal(blockIDs)
	if err != nil {
		return nil, err
	}
	err = app.DB().NewQuery(`SELECT [[id]] FROM {{leafen_blocks}}
		WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND [[type]] = {:type}`).
		Bind(dbx.Params{"ids": string(encoded), "type": graphBlockTypeButton}).Column(&buttons)
	return buttons, err
}

// pageDuplicationIDSet holds ids for a window's references to be looked up
// in once each.
func pageDuplicationIDSet(ids []string) map[string]bool {
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	return set
}

// pageDuplicationCarriedRows are the database items among rowIDs the copy
// carries: those it has given an identity, and those it will, out of the
// trash in a database out of the trash, unless it goes without content.
func pageDuplicationCarriedRows(app core.App, job storedPageDuplicationJob, rowIDs []string) ([]string, error) {
	if len(rowIDs) == 0 {
		return nil, nil
	}
	withoutContent, err := durableJobWithoutContent(app, job.ID)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(rowIDs)
	if err != nil {
		return nil, err
	}
	carried := []string{}
	err = app.DB().NewQuery(`
		SELECT [[row]].[[id]] FROM {{leafen_database_rows}} AS [[row]]
		WHERE [[row]].[[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND (
			EXISTS (SELECT 1 FROM {{leafen_page_duplication_identity_map}} AS [[mapped]]
				WHERE [[mapped]].[[job_id]]={:jobId} AND [[mapped]].[[kind]]='row'
					AND [[mapped]].[[source_id]]=[[row]].[[id]])
			OR {:content} AND ` + databaseRowNotTrashedSQL("[[row]].[[id]]") + `
				AND ` + databaseSourceNotTrashedSQL("[[row]].[[data_source_id]]") + `)
	`).Bind(dbx.Params{
		"ids": string(encoded), "jobId": job.ID, "content": !withoutContent,
	}).Column(&carried)
	return carried, err
}

// pageDuplicationCarriedDataSources are the data sources among sourceIDs the
// copy carries: those it has given an identity, and those it will, as their
// database is out of the trash.
func pageDuplicationCarriedDataSources(
	app core.App, job storedPageDuplicationJob, sourceIDs []string,
) ([]string, error) {
	if len(sourceIDs) == 0 {
		return nil, nil
	}
	encoded, err := json.Marshal(sourceIDs)
	if err != nil {
		return nil, err
	}
	carried := []string{}
	err = app.DB().NewQuery(`
		SELECT [[source]].[[id]] FROM {{leafen_data_sources}} AS [[source]]
		WHERE [[source]].[[id]] IN (SELECT [[value]] FROM json_each({:ids})) AND (
			EXISTS (SELECT 1 FROM {{leafen_page_duplication_identity_map}} AS [[mapped]]
				WHERE [[mapped]].[[job_id]]={:jobId} AND [[mapped]].[[kind]]='data_source'
					AND [[mapped]].[[source_id]]=[[source]].[[id]])
			OR ` + databaseSourceNotTrashedSQL("[[source]].[[id]]") + `)
	`).Bind(dbx.Params{"ids": string(encoded), "jobId": job.ID}).Column(&carried)
	return carried, err
}
