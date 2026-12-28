package app

import (
	"database/sql"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

// A batch's files go in a few at a time, each an import of its own that ends
// when it ends, a short one before a long one: the place of each is found by
// the batch's order, not by when it is done (2026-12-27: ten files chosen
// together came into a page, and into a database as its rows, in the order
// they ended).

// workspaceImportBatchPlacement is where a batch's page goes among its
// siblings in the body of parentID, the page it goes under: in the batch's
// order, a folder's folders first and then its files. It goes right after the nearest sibling before it
// that is there. With none there, it goes at the start of a folder's page; at
// the end of a document's own page, which keeps its text first, unless its
// text already stood it where it names it; and in the page the batch goes
// into, right before the nearest sibling after it, or at the end as the first
// there. The sidebar follows the block (placeChildPageBlock).
func workspaceImportBatchPlacement(app core.App, jobID string, position, parentPosition int, parentID string) (*pageBodyPlacement, error) {
	if jobID == "" || parentID == "" {
		return nil, nil
	}
	sibling := func(after bool) (string, error) {
		return workspaceImportBatchSibling(app, jobID, position, parentPosition, after, `SELECT 1 FROM {{leafen_blocks}} AS [[block]]
			WHERE [[block]].[[id]] = [[item]].[[page_id]] AND [[block]].[[page_id]] = {:place}
				AND [[block]].[[parent_id]] = '' AND [[block]].[[type]] = 'child_page'`, parentID)
	}
	before, err := sibling(false)
	if err != nil {
		return nil, err
	}
	if before != "" {
		return &pageBodyPlacement{Type: "after", AfterKind: pageBodyItemBlock, AfterID: before}, nil
	}
	var parentKind string
	if err := app.DB().NewQuery(`
		SELECT [[kind]] FROM {{leafen_workspace_import_batch_items}}
		WHERE [[job_id]] = {:jobId} AND [[position]] = {:parent} AND [[page_id]] = {:parentId}
	`).Bind(dbx.Params{"jobId": jobID, "parent": parentPosition, "parentId": parentID}).Row(&parentKind); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	switch parentKind {
	case "folder":
		return &pageBodyPlacement{Type: "start"}, nil
	case workspaceImportBatchItemKindDocument:
		return nil, nil
	}
	after, err := sibling(true)
	if err != nil || after == "" {
		return nil, err
	}
	// Right before that one: after the block it follows.
	var previous string
	err = app.DB().NewQuery(`
		SELECT [[block]].[[id]] FROM {{leafen_blocks}} AS [[next]]
		JOIN {{leafen_blocks}} AS [[block]] ON [[block]].[[page_id]] = [[next]].[[page_id]] AND [[block]].[[parent_id]] = ''
			AND ([[block]].[[position]], [[block]].[[id]]) < ([[next]].[[position]], [[next]].[[id]])
		WHERE [[next]].[[id]] = {:next}
		ORDER BY [[block]].[[position]] DESC, [[block]].[[id]] DESC LIMIT 1
	`).Bind(dbx.Params{"next": after}).Row(&previous)
	if errors.Is(err, sql.ErrNoRows) {
		return &pageBodyPlacement{Type: "start"}, nil
	}
	if err != nil {
		return nil, err
	}
	return &pageBodyPlacement{Type: "after", AfterKind: pageBodyItemBlock, AfterID: previous}, nil
}

// workspaceImportBatchPublishedPlacement is workspaceImportBatchPlacement for
// a page an import of its own made for the batch, a chosen file's or a
// database's, as it is published in the body of parentID: at the end for an
// import of no batch.
func workspaceImportBatchPublishedPlacement(app core.App, batchJobID, pageID, parentID string) (pageBodyPlacement, error) {
	end := pageBodyPlacement{Type: "end"}
	position, parentPosition, found, err := workspaceImportBatchPagePosition(app, batchJobID, pageID)
	if err != nil || !found {
		return end, err
	}
	placement, err := workspaceImportBatchPlacement(app, batchJobID, position, parentPosition, parentID)
	if err != nil || placement == nil {
		return end, err
	}
	return *placement, nil
}

// workspaceImportBatchRowPosition is the place among a database's rows of a
// batch's page that becomes one of them: right after the nearest file before
// it that is a row there, or right before the nearest after it; "" for the
// first there, or a page of no batch, which goes after the last row.
func workspaceImportBatchRowPosition(app core.App, batchJobID, ownerID, containerPageID, dataSourceID, pageID string) (string, error) {
	position, parentPosition, found, err := workspaceImportBatchPagePosition(app, batchJobID, pageID)
	if err != nil || !found {
		return "", err
	}
	for _, after := range []bool{false, true} {
		sibling, err := workspaceImportBatchSibling(app, batchJobID, position, parentPosition, after, `SELECT 1 FROM {{leafen_database_rows}} AS [[row]]
			WHERE [[row]].[[id]] = [[item]].[[page_id]] AND [[row]].[[data_source_id]] = {:place}`, dataSourceID)
		if err != nil {
			return "", err
		}
		if sibling == "" {
			continue
		}
		var stands string
		if err := app.DB().NewQuery(`SELECT [[position]] FROM {{leafen_database_rows}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": sibling}).Row(&stands); err != nil {
			return "", err
		}
		// The next row's place, or the one before.
		beyond, order := `>`, `ASC`
		if after {
			beyond, order = `<`, `DESC`
		}
		var next string
		err = app.DB().NewQuery(`
			SELECT [[position]] FROM {{leafen_database_rows}}
			WHERE [[owner]] = {:owner} AND [[page_id]] = {:pageId} AND [[data_source_id]] = {:sourceId} AND [[position]] ` + beyond + ` {:position}
			ORDER BY [[position]] ` + order + ` LIMIT 1
		`).Bind(dbx.Params{"owner": ownerID, "pageId": containerPageID, "sourceId": dataSourceID, "position": stands}).Row(&next)
		switch {
		case errors.Is(err, sql.ErrNoRows) && after:
			return databaseRowPositionAtStart(app, ownerID, containerPageID, dataSourceID)
		case errors.Is(err, sql.ErrNoRows):
			return databasePositionAfter(stands)
		case err != nil:
			return "", err
		case after:
			return databasePositionBetween(next, stands)
		}
		return databasePositionBetween(stands, next)
	}
	return "", nil
}

// workspaceImportBatchPagePosition is where the page pageID stands in a batch,
// and under which of its items.
func workspaceImportBatchPagePosition(app core.App, batchJobID, pageID string) (position, parentPosition int, found bool, err error) {
	if batchJobID == "" || pageID == "" {
		return 0, 0, false, nil
	}
	err = app.DB().NewQuery(`
		SELECT [[position]], [[parent_position]] FROM {{leafen_workspace_import_batch_items}}
		WHERE [[job_id]] = {:jobId} AND [[page_id]] = {:pageId} LIMIT 1
	`).Bind(dbx.Params{"jobId": batchJobID, "pageId": pageID}).Row(&position, &parentPosition)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, false, nil
	}
	return position, parentPosition, err == nil, err
}

// workspaceImportBatchSibling is the page of the batch's item nearest before
// position, or after it, among those under parentPosition whose page is in
// the place asked: there is one by the condition there, about [[item]] and
// {:place}. "" for none. The batch is walked from position, in its order.
func workspaceImportBatchSibling(
	app core.App, jobID string, position, parentPosition int, after bool, there, place string,
) (string, error) {
	side, order := `<`, `DESC`
	if after {
		side, order = `>`, `ASC`
	}
	var pageID string
	err := app.DB().NewQuery(`
		SELECT [[item]].[[page_id]] FROM {{leafen_workspace_import_batch_items}} AS [[item]]
		WHERE [[item]].[[job_id]] = {:jobId} AND +[[item]].[[parent_position]] = {:parent}
			AND [[item]].[[position]] ` + side + ` {:position} AND [[item]].[[page_id]] <> ''
			AND EXISTS (` + there + `)
		ORDER BY [[item]].[[position]] ` + order + ` LIMIT 1
	`).Bind(dbx.Params{"jobId": jobID, "parent": parentPosition, "position": position, "place": place}).Row(&pageID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return pageID, err
}

// workspaceImportBatchTopBefore is the top-level page of the batch made
// nearest before the batch's page pageID in the batch's order, which that
// one follows (newPageSiblingPosition): files chosen together go to the top
// of the private pages or the teamspace's in their order, rather than each
// going above the last — a file's page made by its own import, a folder's by
// the batch. None outside a batch, or when it is the first made.
func workspaceImportBatchTopBefore(txApp core.App, batchJobID, pageID string) (string, error) {
	position, _, found, err := workspaceImportBatchPagePosition(txApp, batchJobID, pageID)
	if err != nil || !found {
		return "", err
	}
	return workspaceImportBatchSibling(txApp, batchJobID, position, -1, false, `SELECT 1 FROM {{leafen_pages}} AS [[page]]
		WHERE [[page]].[[id]] = [[item]].[[page_id]] AND [[page]].[[parent_id]] = {:place}`, "")
}

// alignWorkspaceImportSubPages moves in the sidebar the sub-pages a
// document's text stood where it names them (leafen-subpage), when their
// pages were made before it: their blocks moved, and the sidebar follows as
// it does a person's move (child_page_blocks.go).
func alignWorkspaceImportSubPages(
	txApp core.App, authorization pageAuthorization, doc *crdt.Doc, pageID string, items []workspaceImportStagedItem,
) error {
	placed := []string{}
	for _, item := range items {
		if item.Type == graphBlockTypeChildPage {
			placed = append(placed, item.ID)
		}
	}
	if len(placed) == 0 {
		return nil
	}
	metadata, err := structuralMetadata(doc)
	if err != nil {
		return err
	}
	return alignChildPageSidebar(
		txApp, doc, metadata, authorization.Workspace.OwnerID, authorization.Workspace.WorkspaceID, pageID, placed,
	)
}
