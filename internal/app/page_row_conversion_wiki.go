package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A page of a wiki that leaves it as a page — moved under a page outside the
// wiki, to the top of a place, or out of the trash so — takes the wiki's
// pages under it along at every depth, each a page under the page it sat
// under, in the move's own change, by a menu move or a sidebar drag alike:
// each a page with no properties under the one above it, the wiki keeping
// none of them. Another
// database's page leaves its sub-items there as top-level rows
// (databaseRowLeaveOperations).

// wikiRowsLeaving are the wiki's pages under a page leaving its wiki, with
// the relation pairs their leaving lets go.
type wikiRowsLeaving struct {
	rows     []databaseRowPageAuthority
	pairWork []databaseRelationPairWork
}

func (leaving wikiRowsLeaving) ids() []string {
	ids := make([]string, len(leaving.rows))
	for index, row := range leaving.rows {
		ids[index] = row.RowID
	}
	return ids
}

// planDatabaseRowLeave plans a database page's leaving as a page: the change
// taking it, and a wiki's pages under it, out of its database, and the
// relation pairs their leaving lets go.
func planDatabaseRowLeave(
	app core.App, authority databaseRowPageAuthority, along *wikiRowsLeaving, pairWork *[]databaseRelationPairWork,
) ([]graphOperation, error) {
	var err error
	if *along, err = planWikiRowsLeaving(app, authority); err != nil {
		return nil, err
	}
	operations, err := databaseRowLeaveOperations(app, authority, along.ids())
	if err != nil {
		return nil, err
	}
	work, err := planDatabaseRelationPairDeletion(app, authority.OwnerID, databaseMutationTargetRow, authority.RowID)
	*pairWork = append(work, along.pairWork...)
	return operations, err
}

// planWikiRowsLeaving reads the wiki's pages under the page leaving, each
// parent's in their order there, and none for another database's page. A
// page being deleted for good stays, with the pages under it.
func planWikiRowsLeaving(app core.App, authority databaseRowPageAuthority) (wikiRowsLeaving, error) {
	leaving := wikiRowsLeaving{}
	wiki := false
	if err := app.DB().NewQuery(`SELECT [[wiki]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": authority.DataSourceID}).Row(&wiki); err != nil || !wiki {
		return leaving, ignoreNoRows(err)
	}
	ids := []string{}
	// The page reached leads the join (CROSS JOIN), or SQLite reads the
	// wiki's every page again for each one under it.
	if err := app.DB().NewQuery(`
		WITH RECURSIVE [[tree]]([[id]]) AS (
			SELECT {:rowId}
			UNION
			SELECT [[row]].[[id]] FROM [[tree]]
			CROSS JOIN {{leafen_database_rows}} AS [[row]] INDEXED BY [[idx_leafen_database_rows_subitem_order]]
				ON [[row]].[[owner]] = {:owner} AND [[row]].[[page_id]] = {:pageId}
				AND [[row]].[[data_source_id]] = {:sourceId} AND [[row]].[[subitem_parent_id]] = [[tree]].[[id]]
			WHERE NOT EXISTS (SELECT 1 FROM {{leafen_database_row_trash}} AS [[deleting]]
				WHERE [[deleting]].[[row_id]] = [[row]].[[id]] AND [[deleting]].[[deleting]] = 1)
		)
		SELECT [[row]].[[id]] FROM [[tree]]
		JOIN {{leafen_database_rows}} AS [[row]] ON [[row]].[[id]] = [[tree]].[[id]]
		WHERE [[tree]].[[id]] != {:rowId}
		ORDER BY [[row]].[[subitem_parent_id]], [[row]].[[position]], [[row]].[[id]]
	`).Bind(dbx.Params{
		"rowId": authority.RowID, "owner": authority.OwnerID, "pageId": authority.ContainerPageID,
		"sourceId": authority.DataSourceID,
	}).Column(&ids); err != nil || len(ids) == 0 {
		return leaving, err
	}
	authorities, err := readDatabaseRowPageAuthorities(app, ids, "TRUE")
	if err != nil {
		return leaving, err
	}
	byID := make(map[string]databaseRowPageAuthority, len(authorities))
	for _, row := range authorities {
		byID[row.RowID] = row
	}
	for _, id := range ids {
		row, found := byID[id]
		if !found || row.DataSourceID != authority.DataSourceID || row.ContainerPageID != authority.ContainerPageID {
			return leaving, errPageRowConversionConflict
		}
		work, err := planDatabaseRelationPairDeletion(app, row.OwnerID, databaseMutationTargetRow, row.RowID)
		if err != nil {
			return leaving, err
		}
		leaving.rows = append(leaving.rows, row)
		leaving.pairWork = append(leaving.pairWork, work...)
	}
	return leaving, nil
}

// turnWikiRowsIntoPages makes the wiki's pages leaving with a page pages,
// each under the page it sat under, after that page's pages, in their order
// in the wiki; their values wait for them as the page's do.
func turnWikiRowsIntoPages(app core.App, leaving wikiRowsLeaving) error {
	for _, row := range leaving.rows {
		if err := keepDatabaseRowPageValues(app, row); err != nil {
			return err
		} else if err := turnWikiRowIntoPage(app, row, row.ContainerPageID); err != nil {
			return err
		}
		if _, err := app.DB().NewQuery(`
			UPDATE {{leafen_pages}}
			SET [[position]] = (SELECT COALESCE(MAX([[sibling]].[[position]]), 0) + 1 FROM {{leafen_pages}} AS [[sibling]]
				WHERE [[sibling]].[[workspace]] = {:workspaceId} AND [[sibling]].[[parent_id]] = {:parentId}
					AND [[sibling]].[[data_source_id]] = '' AND [[sibling]].[[id]] != {:id})
			WHERE [[id]] = {:id}
		`).Bind(dbx.Params{"id": row.RowID, "workspaceId": row.WorkspaceID, "parentId": row.SubitemParentID}).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// settleWikiRowsLeft finishes the wiki's pages that left with a page: their
// files follow their kind, the links to them marked as the wiki's in the
// bodies of the pages above them turn back into their blocks, and those
// bodies take the blocks of sub-pages they lack.
func settleWikiRowsLeft(app core.App, authority databaseRowPageAuthority, actorID string, leaving wikiRowsLeaving) error {
	if len(leaving.rows) == 0 {
		return nil
	}
	for _, row := range leaving.rows {
		page, err := app.FindRecordById(pagesCollection, row.RowID)
		if err != nil {
			return err
		}
		if err := replaceProductFilePageReferences(
			app, row.WorkspaceID, page.Id, page.GetString("icon"), page.GetString("icon_type"), page.GetString("cover"),
		); err != nil {
			return err
		}
		if err := markSearchDirtyByPageID(app, page.Id); err != nil {
			return err
		}
	}
	ids := leaving.ids()
	if err := returnWikiPageLinks(app, authority.OwnerID, authority.WorkspaceID, actorID, authority.ContainerPageID, ids); err != nil {
		return err
	}
	return requestChildPageBlockBackfill(app, authority.WorkspaceID, append([]string{authority.RowID}, ids...)...)
}
