package app

import (
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
)

// The archive's row and block operations: a database page and its look, a
// page's or a database page's block in a pass's mode, with its linked members
// and text, and where an archived database page and its sub-pages go
// (split from workspace_import_archive_item_encoder.go).

func workspaceImportArchiveRowOperation(db *sql.DB, mode, pageID, encoded string) (workspaceImportStagedItem, error) {
	value := archiveRowValue{}
	if json.Unmarshal([]byte(encoded), &value) != nil || (mode != "skeleton" && mode != "full") {
		return workspaceImportStagedItem{}, workspaceImportInputError()
	}
	id, err := workspaceImportArchiveReference(db, value.ID, workspaceExportItemRow)
	if err != nil {
		return workspaceImportStagedItem{}, err
	}
	source, err := workspaceImportArchiveReference(db, value.DataSourceID, workspaceExportItemDataSource)
	if err != nil {
		return workspaceImportStagedItem{}, err
	}
	row := &graphDatabaseRow{ID: id, DataSourceID: source, Position: value.Position, Values: map[string]graphRowValue{}}
	var presentation *workspaceImportStagedRowPresentation
	if mode == "full" {
		if value.Icon, value.IconType, err = workspaceImportArchivePresentationIcon(
			db, value.Icon, value.IconType, value.CustomEmoji,
		); err != nil {
			return workspaceImportStagedItem{}, err
		}
		if value.ArchivedAt != nil && !validWorkspaceImportArchivedAt(*value.ArchivedAt) ||
			value.TrashedAt != nil && !validWorkspaceImportArchivedAt(*value.TrashedAt) ||
			!validWorkspaceImportCommentReactions(value.Reactions) {
			return workspaceImportStagedItem{}, workspaceImportInputError()
		}
		look, stamps, err := workspaceImportArchiveRowRecord(db, value)
		if err != nil {
			return workspaceImportStagedItem{}, err
		}
		verification, err := workspaceImportArchiveVerification(db, value.Verification)
		if err != nil {
			return workspaceImportStagedItem{}, err
		}
		presentation = &workspaceImportStagedRowPresentation{
			RowID: id, Icon: value.Icon, IconType: value.IconType, workspaceImportStagedPageLook: look,
			ArchivedAt: value.ArchivedAt, IsLocked: value.IsLocked, TrashedAt: value.TrashedAt, Reactions: value.Reactions, Stamps: stamps, Verification: verification,
			archiveBroughtIn: value.archiveBroughtIn,
		}
		if presentation.SubPageIDs, err = workspaceImportArchiveRowSubPages(db, value.ID); err != nil {
			return workspaceImportStagedItem{}, err
		}
		if value.TrashedAt != nil {
			presentation.TrashRootID = id
			if value.TrashRootID != nil && *value.TrashRootID != value.ID {
				if presentation.TrashRootID, err = workspaceImportArchiveReference(
					db, *value.TrashRootID, workspaceExportItemRow,
				); err != nil {
					return workspaceImportStagedItem{}, err
				}
			}
		}
	}
	if mode == "full" && value.SubitemParentID != nil {
		parent, err := workspaceImportArchiveReference(db, *value.SubitemParentID, workspaceExportItemRow)
		if err != nil {
			return workspaceImportStagedItem{}, err
		}
		row.SubitemParentID = &parent
	}
	for propertyID, rowValue := range value.Values {
		if mode == "skeleton" && rowValue.Type == graphValueTypeRelation {
			continue
		}
		mappedProperty, err := workspaceImportArchiveReference(db, propertyID, workspaceExportItemProperty)
		if err != nil {
			return workspaceImportStagedItem{}, err
		}
		if rowValue.Type == graphValueTypeRelation {
			var relations []string
			if json.Unmarshal(rowValue.Value, &relations) != nil {
				return workspaceImportStagedItem{}, workspaceImportInputError()
			}
			for index, relation := range relations {
				relations[index], err = workspaceImportArchiveReference(db, relation, workspaceExportItemRow)
				if err != nil {
					return workspaceImportStagedItem{}, err
				}
			}
			rowValue.Value, _ = json.Marshal(relations)
		}
		if rowValue.Type == graphValueTypePerson {
			var people any
			if json.Unmarshal(rowValue.Value, &people) != nil {
				return workspaceImportStagedItem{}, workspaceImportInputError()
			}
			if people, err = workspaceImportArchivePersonValue(db, people); err != nil {
				return workspaceImportStagedItem{}, err
			}
			rowValue.Value, _ = json.Marshal(people)
		}
		if rowValue.Type == graphValueTypeVerification {
			if rowValue.Value, err = workspaceImportArchiveVerificationValue(db, rowValue.Value); err != nil {
				return workspaceImportStagedItem{}, err
			}
		}
		rowValue.Value, err = rewriteWorkspaceImportArchiveJSON(db, rowValue.Value)
		if err != nil {
			return workspaceImportStagedItem{}, err
		}
		if rowValue.Spans, err = rewriteWorkspaceImportArchiveSpans(db, rowValue.Spans); err != nil {
			return workspaceImportStagedItem{}, err
		}
		row.Values[mappedProperty] = rowValue
	}
	// A row keeps only the values someone set: one whose title was left or
	// made empty (a button's or an automation's new page, a cleared title)
	// has none, and comes in as it was, empty.
	return workspaceImportStagedItem{PageID: pageID, RowPresentation: presentation, Operation: &graphOperation{
		Kind: graphOperationKindUpsertRow, Row: row,
	}}, nil
}

func workspaceImportArchiveBlockOperation(db *sql.DB, mode, sourceID, pageID, encoded string) (workspaceImportStagedItem, error) {
	value := archiveBlockValue{}
	baseMode, _, validMode := workspaceImportArchiveBlockMode(mode)
	if json.Unmarshal([]byte(encoded), &value) != nil || !validMode {
		return workspaceImportStagedItem{}, workspaceImportInputError()
	}
	if value.BodyPosition != nil && (*value.BodyPosition < 0 || value.ParentID != nil) {
		return workspaceImportStagedItem{}, workspaceImportInputError()
	}
	id, err := workspaceImportArchiveReference(db, value.ID, workspaceExportItemBlock)
	if err != nil {
		return workspaceImportStagedItem{}, err
	}
	var parent *string
	if baseMode == "full" && value.ParentID != nil {
		mapped, err := workspaceImportArchiveReference(db, *value.ParentID, workspaceExportItemBlock)
		if err != nil {
			return workspaceImportStagedItem{}, err
		}
		parent = &mapped
	}
	var afterID *string
	start := false
	if baseMode == "full" {
		parentID := ""
		if value.ParentID != nil {
			parentID = *value.ParentID
		}
		before, err := workspaceImportArchiveBlockBefore(db, workspaceExportItemBlock, mode,
			workspaceImportArchiveBlockPlace{HostID: value.PageID, ParentID: parentID, Position: value.Position, SourceID: value.ID})
		if err != nil {
			return workspaceImportStagedItem{}, err
		}
		if start = before == ""; !start {
			mapped, err := workspaceImportArchiveReference(db, before, workspaceExportItemBlock)
			if err != nil {
				return workspaceImportStagedItem{}, err
			}
			afterID = &mapped
		}
	}
	if value.Content, err = workspaceImportArchiveShownView(db, value.Type, value.ID, value.Content); err != nil {
		return workspaceImportStagedItem{}, err
	}
	content, err := rewriteWorkspaceImportArchiveJSON(db, value.Content)
	if err != nil {
		return workspaceImportStagedItem{}, err
	}
	if _, selected, err := workspaceImportArchiveLinkedViewSelection(db, value, id); err != nil {
		return workspaceImportStagedItem{}, err
	} else if selected != "" {
		if content, err = workspaceImportArchiveLinkedBlockContent(content, selected); err != nil {
			return workspaceImportStagedItem{}, err
		}
	}
	// A database holding its own source may also show sources other
	// databases hold, on pages sorted after its own; it comes in with its own
	// first, and with the others once every database holding a source has.
	if mode == "root_source" {
		if content, err = workspaceImportArchiveWithoutLinkedMembers(db, value.ID, value.Content, content); err != nil {
			return workspaceImportStagedItem{}, err
		}
	}
	text, delta := "", json.RawMessage(nil)
	if baseMode == "full" {
		if text, delta, err = workspaceImportArchiveBlockText(db, sourceID); err != nil {
			return workspaceImportStagedItem{}, err
		}
	}
	databaseTimes, err := workspaceImportArchiveBlockTimes(db, baseMode, value, id)
	if err != nil {
		return workspaceImportStagedItem{}, err
	}
	blockAuthors, err := workspaceImportArchiveBlockAuthors(db, baseMode, value.archiveBlockPeople, id)
	if err != nil {
		return workspaceImportStagedItem{}, err
	}
	return workspaceImportStagedItem{
		PageID: pageID, Text: text, TextDelta: delta, Start: start, BodyPosition: value.BodyPosition,
		DatabaseTimes: databaseTimes, BlockAuthors: blockAuthors, Operation: &graphOperation{
			Kind:  graphOperationKindUpsertBlock,
			Block: &graphBlock{ID: id, ParentID: parent, AfterID: afterID, Position: value.Position, Type: value.Type, Content: content},
		},
	}, nil
}

// workspaceImportArchiveWithoutLinkedMembers is a database block's content,
// archived as given, without the sources it shows from other databases: one
// showing a view of theirs, which comes in with them, shows its own source's
// first view until it does.
func workspaceImportArchiveWithoutLinkedMembers(db *sql.DB, blockID string, archived, content json.RawMessage) (json.RawMessage, error) {
	database, err := parseDatabaseContainerBlockContent(archived)
	if err != nil {
		return nil, workspaceImportInputError()
	}
	if len(database.LinkedMembers) == 0 {
		return content, nil
	}
	fields := map[string]any{}
	if json.Unmarshal(content, &fields) != nil {
		return nil, workspaceImportInputError()
	}
	delete(fields, "linkedMembers")
	linked, err := workspaceImportArchiveViewIDs(db, workspaceImportArchiveViewContainer+` = ?`, blockID)
	if err != nil {
		return nil, err
	}
	if slices.Contains(linked, database.ViewID) {
		own, err := workspaceImportArchiveViewIDs(db,
			`json_extract(value_json, '$.dataSourceId') = ? AND `+workspaceImportArchiveViewContainer+` = ''`, database.DataSourceID)
		if err != nil {
			return nil, err
		}
		delete(fields, "viewId")
		if len(own) > 0 {
			if fields["viewId"], err = workspaceImportArchiveReference(db, own[0], workspaceExportItemView); err != nil {
				return nil, err
			}
		}
	}
	encoded, err := json.Marshal(fields)
	if err != nil {
		return nil, workspaceImportInputError()
	}
	return encoded, nil
}

func workspaceImportArchiveBlockMode(mode string) (base string, sourceOnly bool, valid bool) {
	switch mode {
	case "root_source":
		return "root", true, true
	case "root_remaining":
		return "root", false, true
	case "full_source":
		return "full", true, true
	case "full_remaining":
		return "full", false, true
	default:
		return "", false, false
	}
}

// workspaceImportArchivePresentationIcon remaps a portable row or data-source
// icon to the imported file or custom emoji — or the emoji's picture
// (workspace_archive_custom_emoji_icon.go) — and normalizes an absent icon.
func workspaceImportArchivePresentationIcon(
	db *sql.DB, icon, iconType string, customEmoji *archiveCustomEmojiPicture,
) (string, string, error) {
	var err error
	if iconType == "image" && strings.HasPrefix(icon, workspaceImportArchiveFileMarkerPrefix) {
		if icon, err = workspaceImportArchiveMarkedFileReference(db, icon); err != nil {
			return "", "", err
		}
	}
	if iconType == "custom_emoji" {
		if icon, iconType, err = workspaceImportArchiveCustomEmojiIcon(db, icon, customEmoji); err != nil {
			return "", "", err
		}
	}
	if !validWorkspaceImportArchivePageIcon(icon, iconType) {
		return "", "", workspaceImportInputError()
	}
	if iconType == "" {
		iconType = "none"
	}
	return icon, iconType, nil
}

// workspaceImportArchiveRowHostPage is the imported page that holds the
// database of an archived database page or template, or the database page holding it,
// up to a page however deep; a cycle ends as an input error.
func workspaceImportArchiveRowHostPage(db *sql.DB, rowSourceID string) (string, error) {
	hostSourceID := rowSourceID
	for seen := map[string]bool{}; !seen[hostSourceID]; {
		seen[hostSourceID] = true
		if err := db.QueryRow(`SELECT page_id FROM entities WHERE kind IN (?, ?) AND source_id = ?`, // dropped read: a read of the archive's own file: one that fails is the archive's, refused as its input
			workspaceExportItemRow, workspaceExportItemTemplate, hostSourceID).Scan(&hostSourceID); err != nil {
			return "", workspaceImportInputError()
		}
		if page, err := workspaceImportArchiveReference(db, hostSourceID, workspaceExportItemPage); err == nil { // dropped read: a read of the archive's own file: one that fails is the archive's, read as no page there
			return page, nil
		}
	}
	return "", workspaceImportInputError()
}

// workspaceImportArchiveRowSubPages are the imported sub-pages of an archived
// database page, in the archive's order.
func workspaceImportArchiveRowSubPages(db *sql.DB, rowSourceID string) ([]string, error) {
	rows, err := db.Query(`SELECT source_id FROM entities WHERE kind = ? AND parent_id = ? ORDER BY sequence`,
		workspaceExportItemPage, rowSourceID)
	if err != nil {
		return nil, workspaceImportStorageError(err)
	}
	defer rows.Close()
	sources := []string{}
	for rows.Next() {
		var source string
		if rows.Scan(&source) != nil {
			return nil, workspaceImportInputError()
		}
		sources = append(sources, source)
	}
	if err := rows.Err(); err != nil {
		return nil, workspaceImportStorageError(err)
	}
	pages := make([]string, 0, len(sources))
	for _, source := range sources {
		page, err := workspaceImportArchiveReference(db, source, workspaceExportItemPage)
		if err != nil {
			return nil, err
		}
		pages = append(pages, page)
	}
	return pages, nil
}
