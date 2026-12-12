package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The mentions a batch's files that didn't come in leave outside a block's
// text (workspace_import_batch_unlinked.go): in its blocks' table cells and
// captions, and in its databases' title and text cells. Each page's are
// written again in one change of its structure, as Leafen's own, its cells
// keeping who wrote them last.

// workspaceImportStructureSpans are a page's blocks and database cells with
// rich text, read for one change.
type workspaceImportStructureSpans struct {
	owner, workspaceID string
	blocks             []storedNotionBlock
	cells              []personMentionRepairCell
}

// workspaceImportStructureCursor is where a page's reading of its blocks
// and cells naming pages stopped: past this block and this row's property.
type workspaceImportStructureCursor struct {
	block, row, property string
}

// workspaceImportStructureSelect reads a page's blocks and title and text
// cells, as blockWhere and cellWhere pick them, with params.
func workspaceImportStructureSelect(
	app core.App, pageID, blockWhere, cellWhere string, params dbx.Params,
) (workspaceImportStructureSpans, bool, error) {
	found := workspaceImportStructureSpans{}
	owner, workspaceID, there, err := loadWorkspaceImportPagePlace(app, pageID)
	if err != nil || !there {
		return found, false, err
	}
	found.owner, found.workspaceID = owner, workspaceID
	params["pageId"] = pageID
	if err := app.DB().NewQuery(`SELECT [[id]], [[page_id]], [[parent_id]], [[position]], [[type]], [[content]]
		FROM {{leafen_blocks}} WHERE [[page_id]] = {:pageId} AND ` + blockWhere).Bind(params).All(&found.blocks); err != nil {
		return found, false, err
	}
	if err := app.DB().NewQuery(`
		SELECT [[value]].[[page_id]], [[value]].[[workspace_id]], [[value]].[[row_id]], [[value]].[[property_id]],
			[[row]].[[data_source_id]], [[row]].[[position]], [[row]].[[subitem_parent_id]],
			[[value]].[[type]], [[value]].[[value]], [[value]].[[spans]]
		FROM {{leafen_database_row_values}} [[value]] JOIN {{leafen_database_rows}} [[row]] ON [[row]].[[id]] = [[value]].[[row_id]]
		WHERE [[value]].[[page_id]] = {:pageId} AND [[value]].[[type]] IN ('title', 'rich_text') AND ` + cellWhere).
		Bind(params).All(&found.cells); err != nil {
		return found, false, err
	}
	return found, len(found.blocks)+len(found.cells) > 0, nil
}

// loadWorkspaceImportStructureWindow reads, past after, the next blocks and
// cells of a page whose rich text names a page, a window of each.
func loadWorkspaceImportStructureWindow(
	app core.App, pageID string, after workspaceImportStructureCursor,
) (workspaceImportStructureSpans, bool, error) {
	return workspaceImportStructureSelect(app, pageID,
		`[[id]] > {:afterBlock} AND instr([[content]], '"pageId"') > 0 ORDER BY [[id]] LIMIT {:limit}`,
		`([[value]].[[row_id]] > {:afterRow} OR [[value]].[[row_id]] = {:afterRow} AND [[value]].[[property_id]] > {:afterProperty})
			AND instr([[value]].[[spans]], '"pageId"') > 0
		ORDER BY [[value]].[[row_id]], [[value]].[[property_id]] LIMIT {:limit}`,
		dbx.Params{"afterBlock": after.block, "afterRow": after.row, "afterProperty": after.property, "limit": workspaceImportUnlinkWindow})
}

// loadWorkspaceImportStructureNamed reads these blocks of a page and these
// rows' title and text cells, the IDs given as one value however many.
func loadWorkspaceImportStructureNamed(
	app core.App, pageID string, blockIDs, rowIDs []string,
) (workspaceImportStructureSpans, bool, error) {
	blocks, err := json.Marshal(blockIDs)
	if err != nil {
		return workspaceImportStructureSpans{}, false, err
	}
	rows, err := json.Marshal(rowIDs)
	if err != nil {
		return workspaceImportStructureSpans{}, false, err
	}
	return workspaceImportStructureSelect(app, pageID,
		`[[id]] IN (SELECT [[value]] FROM json_each({:blocks})) ORDER BY [[id]]`,
		`[[value]].[[row_id]] IN (SELECT [[value]] FROM json_each({:rows})) ORDER BY [[value]].[[row_id]], [[value]].[[property_id]]`,
		dbx.Params{"blocks": string(blocks), "rows": string(rows)})
}

// loadWorkspaceImportPagePlace is a page's owner and workspace; found is
// false for a page that is gone.
func loadWorkspaceImportPagePlace(app core.App, pageID string) (string, string, bool, error) {
	page := struct {
		Owner     string `db:"owner"`
		Workspace string `db:"workspace"`
	}{}
	err := app.DB().NewQuery(`SELECT [[owner]], [[workspace]] FROM {{leafen_pages}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": pageID}).One(&page)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", false, nil
	}
	return page.Owner, page.Workspace, err == nil, err
}

// workspaceImportContentSpans visits, in a set order, the pieces of rich
// text in a block's content — its table's cells, its caption — keys in their
// order, so a piece's place is the same each time it is read.
func workspaceImportContentSpans(value any, richText bool, visit func(map[string]any)) {
	switch typed := value.(type) {
	case []any:
		for _, item := range typed {
			workspaceImportContentSpans(item, richText, visit)
		}
	case map[string]any:
		if richText {
			visit(typed)
			return
		}
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		slices.Sort(keys)
		for _, key := range keys {
			workspaceImportContentSpans(typed[key], graphContentRichTextField(key), visit)
		}
	}
}

// workspaceImportSpanChange changes, in place, the one piece of rich text
// it is given, and says whether it did.
type workspaceImportSpanChange func(position int, span map[string]any) bool

// changeWorkspaceImportStructure writes again a page's blocks' contents and
// database cells whose pieces change says it changed.
func changeWorkspaceImportStructure(
	app core.App, pageID string, read workspaceImportStructureSpans,
	blockChange func(blockID string) workspaceImportSpanChange,
	cellChange func(rowID, propertyID string) workspaceImportSpanChange,
) error {
	operations, rowOperations := []graphOperation{}, []graphOperation{}
	for _, block := range read.blocks {
		var content any
		if json.Unmarshal([]byte(block.Content), &content) != nil {
			continue
		}
		position, changed, change := 0, false, blockChange(block.ID)
		workspaceImportContentSpans(content, false, func(span map[string]any) {
			changed = change(position, span) || changed
			position++
		})
		if !changed {
			continue
		}
		encoded, err := json.Marshal(content)
		if err != nil {
			return err
		}
		var parentID *string
		if block.ParentID != "" {
			parent := block.ParentID
			parentID = &parent
		}
		operations = append(operations, graphOperation{Kind: graphOperationKindUpsertBlock, Block: &graphBlock{
			ID: block.ID, ParentID: parentID, Position: block.Position, Type: block.Type, Content: encoded,
		}})
	}
	rows, order := map[string]*graphDatabaseRow{}, []string{}
	for _, cell := range read.cells {
		spans := []map[string]any{}
		if json.Unmarshal([]byte(cell.Spans), &spans) != nil {
			continue
		}
		// A cell whose value isn't its spans' words is left as it is: what to write there isn't certain.
		if words, _ := json.Marshal(workspaceImportSpanWords(spans)); string(words) != cell.Value {
			continue
		}
		changed, change := false, cellChange(cell.RowID, cell.PropertyID)
		for position, span := range spans {
			changed = change(position, span) || changed
		}
		if !changed {
			continue
		}
		value := graphRowValue{Type: cell.Type}
		encoded, err := json.Marshal(spans)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(encoded, &value.Spans); err != nil {
			return err
		}
		if value.Value, err = json.Marshal(workspaceImportSpanWords(spans)); err != nil {
			return err
		}
		row := rows[cell.RowID]
		if row == nil {
			var parent *string
			if cell.SubitemParentID != "" {
				subitem := cell.SubitemParentID
				parent = &subitem
			}
			row = &graphDatabaseRow{ID: cell.RowID, DataSourceID: cell.DataSourceID, Position: cell.Position,
				SubitemParentID: parent, Values: map[string]graphRowValue{}}
			rows[cell.RowID], order = row, append(order, cell.RowID)
		}
		row.Values[cell.PropertyID] = value
	}
	for _, rowID := range order {
		rowOperations = append(rowOperations, graphOperation{Kind: graphOperationKindUpsertRow, Row: rows[rowID]})
	}
	if len(operations)+len(rowOperations) == 0 {
		return nil
	}
	batch, err := loadStructuralMutationBatch(app, pageID, map[string]*structuralMutationBatch{})
	if err != nil {
		return err
	}
	// A database's cells are its records, kept as written by whoever wrote them last: Leafen's upkeep is no edit of a row.
	if len(rowOperations) > 0 {
		if err := applyDatabaseGraphMutationWithOptions(app, batch.doc, read.owner, read.workspaceID, pageID, leafenSystemAuthorID,
			rowOperations, nil, databaseRecordMutationOptions{PreserveRowEditStamps: true, RowVersionsBy: leafenSystemAuthorID}); err != nil {
			return err
		}
	}
	if len(operations) > 0 {
		if _, err := applyStructuralGraphMutation(
			app, batch.doc, read.owner, read.workspaceID, pageID, leafenSystemAuthorID, operations, false, nil,
		); err != nil {
			return err
		}
		if err := saveServerStructuralBatch(app, read.owner, pageID, leafenSystemAuthorID, "workspace-import-unlinked", batch, nil); err != nil {
			return err
		}
	}
	if err := markSearchDirtyByPageID(app, pageID); err != nil {
		return err
	}
	return recordPageHistoryRewrite(app, pageID, leafenSystemAuthorID, true)
}

func workspaceImportSpanWords(spans []map[string]any) string {
	var words strings.Builder
	for _, span := range spans {
		text, _ := span["text"].(string)
		words.WriteString(text)
	}
	return words.String()
}

// unlinkWorkspaceImportStructureMentions turns, past after, a window of a
// page's cell and caption mentions of the pages names lists into their
// words, and says where each now stands, where the window ended and whether
// more may follow.
func unlinkWorkspaceImportStructureMentions(
	app core.App, pageID string, names map[string]string, after workspaceImportStructureCursor,
) ([]workspaceImportUnlinkedMention, workspaceImportStructureCursor, bool, error) {
	read, found, err := loadWorkspaceImportStructureWindow(app, pageID, after)
	if err != nil || !found {
		return nil, after, false, err
	}
	if count := len(read.blocks); count > 0 {
		after.block = read.blocks[count-1].ID
	}
	if count := len(read.cells); count > 0 {
		after.row, after.property = read.cells[count-1].RowID, read.cells[count-1].PropertyID
	}
	more := len(read.blocks) == workspaceImportUnlinkWindow || len(read.cells) == workspaceImportUnlinkWindow
	kept := []workspaceImportUnlinkedMention{}
	unlink := func(record workspaceImportUnlinkedMention) workspaceImportSpanChange {
		return func(position int, span map[string]any) bool {
			target, _ := span["pageId"].(string)
			name, missing := names[target]
			if !missing || span["mention"] != "page" {
				return false
			}
			words, _ := span["text"].(string)
			if strings.TrimSpace(words) == "" || words == target {
				words = name
			}
			if words == "" {
				return false
			}
			delete(span, "mention")
			delete(span, "pageId")
			delete(span, "blockId")
			span["text"] = words
			record.Target, record.Words, record.Position = target, words, position
			kept = append(kept, record)
			return true
		}
	}
	err = changeWorkspaceImportStructure(app, pageID, read,
		func(blockID string) workspaceImportSpanChange {
			return unlink(workspaceImportUnlinkedMention{PageID: pageID, BlockID: blockID, Place: "content"})
		},
		func(rowID, propertyID string) workspaceImportSpanChange {
			return unlink(workspaceImportUnlinkedMention{PageID: pageID, Place: "cell", Row: rowID, Property: propertyID})
		})
	return kept, after, more, err
}

// workspaceImportStructureSpot is where a piece of rich text stands outside a
// block's text: a block's content or a row's cell, and its place there.
type workspaceImportStructureSpot struct {
	place, block, row, property string
	position                    int
}

// relinkWorkspaceImportStructureMentions links again a page's cell and
// caption words that were its mentions, where they still stand as they were.
func relinkWorkspaceImportStructureMentions(app core.App, pageID string, mentions []workspaceImportUnlinkedMention) error {
	if len(mentions) == 0 {
		return nil
	}
	spots := make(map[workspaceImportStructureSpot]workspaceImportUnlinkedMention, len(mentions))
	blocks, rows := map[string]bool{}, map[string]bool{}
	for _, mention := range mentions {
		spots[workspaceImportStructureSpot{mention.Place, mention.BlockID, mention.Row, mention.Property, mention.Position}] = mention
		if mention.Place == "content" {
			blocks[mention.BlockID] = true
		} else {
			rows[mention.Row] = true
		}
	}
	read, found, err := loadWorkspaceImportStructureNamed(app, pageID, slices.Sorted(maps.Keys(blocks)), slices.Sorted(maps.Keys(rows)))
	if err != nil || !found {
		return err
	}
	relink := func(spot workspaceImportStructureSpot) workspaceImportSpanChange {
		return func(position int, span map[string]any) bool {
			spot.position = position
			mention, kept := spots[spot]
			text, _ := span["text"].(string)
			if !kept || span["mention"] != nil || mention.Words != text {
				return false
			}
			span["mention"], span["pageId"] = "page", mention.Target
			return true
		}
	}
	return changeWorkspaceImportStructure(app, pageID, read,
		func(blockID string) workspaceImportSpanChange {
			return relink(workspaceImportStructureSpot{place: "content", block: blockID})
		},
		func(rowID, propertyID string) workspaceImportSpanChange {
			return relink(workspaceImportStructureSpot{place: "cell", row: rowID, property: propertyID})
		})
}
