package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/google/uuid"
)

// A published site's copy takes what its site shows a visitor, whoever makes
// it (public_page_duplicate.go): the pages it shows as they stand, without
// suggested blocks or suggested text; of their databases the items the
// site's views list and the properties visitors are shown, with those values,
// the templates' preset values of them, and the files of all that but the
// templates' presets (pageDuplicationCarriedFileReferences). A database
// item unlinked from its database, a property shown to no visitor or in the
// trash, and any file nothing copied shows stay behind. A mention or link of
// a page closed to the copy's readers reads as one, as everywhere
// (content_graph_reader_mentions.go).

// blocksInSuggestions are the blocks among blockIDs that are suggested, or
// sit inside a suggested block: none of them stands on its page.
func blocksInSuggestions(app core.App, blockIDs []string) (map[string]struct{}, error) {
	suggested := map[string]struct{}{}
	if len(blockIDs) == 0 {
		return suggested, nil
	}
	encodedIDs, err := json.Marshal(blockIDs)
	if err != nil {
		return nil, err
	}
	ids := []string{}
	if err := app.DB().NewQuery(`
		WITH RECURSIVE [[up]] ([[start]], [[parent_id]], [[suggested]]) AS (
			SELECT [[id]], [[parent_id]], NOT ` + blockStandsSQL("") + ` FROM {{leafen_blocks}}
			WHERE [[id]] IN (SELECT [[value]] FROM json_each({:ids}))
			UNION
			SELECT [[up]].[[start]], [[block]].[[parent_id]], NOT ` + blockStandsSQL("block") + ` FROM [[up]]
			JOIN {{leafen_blocks}} [[block]] ON [[block]].[[id]] = [[up]].[[parent_id]]
		)
		SELECT DISTINCT [[start]] FROM [[up]] WHERE [[suggested]]
	`).Bind(dbx.Params{"ids": string(encodedIDs)}).Column(&ids); err != nil {
		return nil, err
	}
	for _, id := range ids {
		suggested[id] = struct{}{}
	}
	return suggested, nil
}

func mapPageDuplicationBlocks(
	app core.App,
	job storedPageDuplicationJob,
	item storedPageDuplicationItem,
	blocks []pageDuplicationSourceBlock,
	now int64,
) error {
	// A database copied alone takes its block alone (public_database_duplicate.go).
	blocks, err := pageDuplicationMapsBlocks(app, job, item, blocks)
	if err != nil {
		return err
	}
	// A visitor's copy leaves suggested blocks and all inside them behind:
	// without a copy, neither is written.
	suggested := map[string]struct{}{}
	if !pageDuplicationReadsAsActor(job) {
		ids := make([]string, len(blocks))
		for index, block := range blocks {
			ids[index] = block.ID
		}
		if suggested, err = blocksInSuggestions(app, ids); err != nil {
			return err
		}
	}
	for _, block := range blocks {
		if _, left := suggested[block.ID]; left {
			continue
		}
		targetID := uuid.NewString()
		if isStoredChildPageBlock(block.ID, block.Type, block.Content) {
			// A sub-page's block becomes its copy's block, which has the
			// copy's ID; a sub-page not copied leaves no block.
			err := app.DB().NewQuery(`
				SELECT [[target_page_id]] FROM {{leafen_page_duplication_items}}
				WHERE [[job_id]]={:jobId} AND [[source_page_id]]={:pageId}
			`).Bind(dbx.Params{"jobId": job.ID, "pageId": block.ID}).Row(&targetID)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
		}
		if err := mapPageDuplicationIdentity(
			app, job.ID, "block", block.ID, targetID,
			item.SourcePageID, item.TargetPageID, now,
		); err != nil {
			return err
		}
	}
	return nil
}

// standingBlockContent drops from a block's content the marks of the
// suggestions it took part in, as a page shows it once they are left out,
// and a table row's cells read as they stand (page_suggestion_cells.go).
func standingBlockContent(content map[string]any) bool {
	changed := false
	if cells, suggested := graphTableCellsAsTheyStand(content["cells"]); suggested {
		content["cells"], changed = cells, true
	}
	for _, key := range []string{
		graphBlockSuggestionKey, graphBlockSuggestionAloneKey,
		graphBlockSplitSuggestionKey, graphBlockSplitBlockKey,
	} {
		if _, marked := content[key]; marked {
			delete(content, key)
			changed = true
		}
	}
	return changed
}

// standingPageDuplicationBlocks writes a visitor's copy's blocks without
// their suggestion marks, and without the name a page its visitor reads
// without one was made with (page_duplication_site_names.go).
func standingPageDuplicationBlocks(app core.App, job storedPageDuplicationJob, item storedPageDuplicationItem, blocks []pageDuplicationSourceBlock) error {
	if pageDuplicationReadsAsActor(job) {
		return nil
	}
	unnamed, err := siteCopyUnnamed(app, job.SourcePublicLinkID, []string{item.SourcePageID})
	if err != nil {
		return err
	}
	for index := range blocks {
		content := map[string]any{}
		if err := json.Unmarshal([]byte(blocks[index].Content), &content); err != nil {
			return err
		}
		standing := standingBlockContent(content)
		if !unnamedPageDuplicationBlocks(content, unnamed[item.SourcePageID]) && !standing {
			continue
		}
		encodedContent, err := json.Marshal(content)
		if err != nil {
			return err
		}
		blocks[index].Content = string(encodedContent)
	}
	return nil
}

// standingRowPageBody is a database page's or template's body as it stands:
// without suggested blocks and all inside them, and without suggested text.
func standingRowPageBody(body []newRowPageBlock) []newRowPageBlock {
	suggested := map[string]bool{}
	for _, block := range body {
		if id, _ := block.Content[graphBlockSuggestionKey].(string); id != "" {
			suggested[block.ID] = true
		}
	}
	for grew := len(suggested) > 0; grew; {
		grew = false
		for _, block := range body {
			if !suggested[block.ID] && suggested[block.ParentID] {
				suggested[block.ID], grew = true, true
			}
		}
	}
	body = slices.DeleteFunc(body, func(block newRowPageBlock) bool { return suggested[block.ID] })
	for index := range body {
		standingBlockContent(body[index].Content)
		body[index].Spans = graphTextSpansAsTheyStand(body[index].Spans, false)
	}
	return body
}

// pageDuplicationBodyAsShown is how a job's copy takes a database page's or
// template's body: as it stands for a visitor's copy, as kept otherwise.
func pageDuplicationBodyAsShown(job storedPageDuplicationJob) func([]newRowPageBlock) []newRowPageBlock {
	if pageDuplicationReadsAsActor(job) {
		return nil
	}
	return standingRowPageBody
}

// siteCopyUnlinkedRows are the database items among rowIDs whose sharing is
// unlinked from their database: a site's views don't list them
// (database_row_unlinked_access.go).
func siteCopyUnlinkedRows(app core.App, rowIDs []string) (map[string]struct{}, error) {
	left := map[string]struct{}{}
	if len(rowIDs) == 0 {
		return left, nil
	}
	encodedIDs, err := json.Marshal(rowIDs)
	if err != nil {
		return nil, err
	}
	unlinked := []string{}
	if err := app.DB().NewQuery(`
		SELECT [[page_id]] FROM {{leafen_page_share_unlinks}}
		WHERE [[page_id]] IN (SELECT [[value]] FROM json_each({:ids}))
	`).Bind(dbx.Params{"ids": string(encodedIDs)}).Column(&unlinked); err != nil {
		return nil, err
	}
	for _, id := range unlinked {
		left[id] = struct{}{}
	}
	return left, nil
}

// siteCopyLeftOutProperties are the properties of a page's databases a
// visitor's copy leaves out: those in the trash, those no visitor is shown
// (database_property_access.go), and the rollups through a relation left out.
func siteCopyLeftOutProperties(
	app core.App, job storedPageDuplicationJob, pageID string,
) (map[string]struct{}, error) {
	properties := []struct {
		ID           string `db:"id"`
		DataSourceID string `db:"data_source_id"`
		Type         string `db:"type"`
		Config       string `db:"config"`
		Trashed      bool   `db:"trashed"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[id]],[[data_source_id]],[[type]],[[config]],
			NOT ` + databasePropertyNotTrashedSQL("[[property]].[[id]]") + ` AS [[trashed]]
		FROM {{leafen_database_properties}} AS [[property]]
		WHERE [[owner]]={:ownerId} AND [[workspace_id]]={:workspaceId} AND [[page_id]]={:pageId}
		ORDER BY [[id]]
	`).Bind(dbx.Params{
		"ownerId": job.sourceOwner(), "workspaceId": job.sourceWorkspace(), "pageId": pageID,
	}).All(&properties); err != nil {
		return nil, err
	}
	sources := []string{}
	for _, property := range properties {
		if !slices.Contains(sources, property.DataSourceID) {
			sources = append(sources, property.DataSourceID)
		}
	}
	reader, err := newDatabasePropertyAccessReader(app, "", sources)
	if err != nil {
		return nil, err
	}
	left := map[string]struct{}{}
	for _, property := range properties {
		if property.Trashed {
			left[property.ID] = struct{}{}
			continue
		}
		if reader == nil || !reader.restricted(property.DataSourceID, property.ID) {
			continue
		}
		shown, err := reader.propertyShown(property.DataSourceID, property.ID)
		if err != nil {
			return nil, err
		}
		if !shown {
			left[property.ID] = struct{}{}
		}
	}
	for _, property := range properties {
		if property.Type != graphValueTypeRollup {
			continue
		}
		if config, err := decodeDatabaseComputedConfig(property.Config); err == nil {
			relationID, _, _ := config.rollupFields()
			if _, through := left[relationID]; through {
				left[property.ID] = struct{}{}
			}
		}
	}
	return left, nil
}

// siteCopyRollupTargets empties what a visitor's copy's rollup rolls up when
// the property, of a database it copies, stays behind: the rollup shows
// empty, as on the site, rather than waiting for a property that never comes.
func siteCopyRollupTargets(
	app core.App, job storedPageDuplicationJob, types []string, configs []json.RawMessage,
) error {
	if pageDuplicationReadsAsActor(job) {
		return nil
	}
	for index, raw := range configs {
		if types[index] != graphValueTypeRollup {
			continue
		}
		config, err := decodeDatabaseComputedConfig(string(raw))
		if err != nil {
			continue
		}
		_, targetID, _ := config.rollupFields()
		if targetID == "" {
			continue
		}
		mapped, err := pageDuplicationReferenceMappings(app, job.ID, "property", []string{targetID})
		if err != nil {
			return err
		}
		if mapped[targetID] != "" {
			continue
		}
		sourceID := ""
		err = app.DB().NewQuery(`SELECT [[data_source_id]] FROM {{leafen_database_properties}} WHERE [[id]] = {:id}`).
			Bind(dbx.Params{"id": targetID}).Row(&sourceID)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		if copied, err := pageDuplicationCopiesDataSource(app, job.ID, sourceID); err != nil {
			return err
		} else if !copied {
			continue
		}
		kept := map[string]any{}
		if err := json.Unmarshal(raw, &kept); err != nil {
			return err
		}
		delete(kept, "rollupTargetPropertyId")
		delete(kept, "targetPropertyId")
		if configs[index], err = json.Marshal(kept); err != nil {
			return err
		}
	}
	return nil
}

// siteCopyCells drops the values of the properties a visitor's copy leaves out.
func siteCopyCells(
	app core.App, job storedPageDuplicationJob, pageID string, cells []pageDuplicationSourceDatabaseCell,
) ([]pageDuplicationSourceDatabaseCell, error) {
	if pageDuplicationReadsAsActor(job) || len(cells) == 0 {
		return cells, nil
	}
	left, err := siteCopyLeftOutProperties(app, job, pageID)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(cells, func(cell pageDuplicationSourceDatabaseCell) bool {
		_, out := left[cell.PropertyID]
		return out
	}), nil
}

// siteCopyFileReferences are the references among a page's whose files the
// site shows: a standing block's, the page's icon and cover, its databases'
// icons and covers and their forms' pictures, and a listed item's icon and
// the values visitors are shown. Files of comments, version history, blocks in the trash and the
// rest stay behind.
func siteCopyFileReferences(
	app core.App, references []pageDuplicationFileReference,
) ([]pageDuplicationFileReference, error) {
	blockIDs := []string{}
	for _, reference := range references {
		if reference.OwnerKind == productFileReferenceOwnerBlock {
			blockIDs = append(blockIDs, reference.OwnerID)
		}
	}
	suggested, err := blocksInSuggestions(app, blockIDs)
	if err != nil {
		return nil, err
	}
	kept := make([]pageDuplicationFileReference, 0, len(references))
	for _, reference := range references {
		shown, err := false, error(nil)
		switch reference.OwnerKind {
		case productFileReferenceOwnerBlock:
			_, out := suggested[reference.OwnerID]
			shown = !out
		case productFileReferenceOwnerPageIcon, productFileReferenceOwnerPageCover:
			shown = true
		case productFileReferenceOwnerDataSourceIcon, productFileReferenceOwnerDataSourceCover:
			err = app.DB().NewQuery(`SELECT EXISTS (SELECT 1 FROM {{leafen_data_sources}}
				WHERE [[id]] = {:id} AND ` + databaseSourceShownSQL("{:id}") + `)`).
				Bind(dbx.Params{"id": reference.OwnerID}).Row(&shown)
		case productFileReferenceOwnerDatabaseView:
			shown, err = databaseViewSourceShown(app, reference.OwnerID)
		case productFileReferenceOwnerRow, productFileReferenceOwnerDatabaseRowPageIcon:
			shown, err = siteCopyRowFileShown(app, reference)
		}
		if err != nil {
			return nil, err
		}
		if shown {
			kept = append(kept, reference)
		}
	}
	return kept, nil
}

// siteCopyRowFileShown is whether a database item's icon or value file shows
// in the site's views: an item they list, and a value visitors are shown.
func siteCopyRowFileShown(app core.App, reference pageDuplicationFileReference) (bool, error) {
	sourceID := ""
	err := app.DB().NewQuery(`
		SELECT [[row]].[[data_source_id]] FROM {{leafen_database_rows}} [[row]]
		WHERE [[row]].[[id]] = {:id} AND ` + databaseRowNotTrashedSQL("[[row]].[[id]]") + `
			AND ` + databaseSourceShownSQL("[[row]].[[data_source_id]]") + `
			AND NOT EXISTS (SELECT 1 FROM {{leafen_page_share_unlinks}} [[unlink]] WHERE [[unlink]].[[page_id]] = [[row]].[[id]])
	`).Bind(dbx.Params{"id": reference.OwnerID}).Row(&sourceID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil || reference.OwnerKind == productFileReferenceOwnerDatabaseRowPageIcon {
		return err == nil, err
	}
	return propertyShownAnyone(app, sourceID, reference.OwnerID, reference.PropertyID)
}
