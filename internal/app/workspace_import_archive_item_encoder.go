package app

import (
	"database/sql"
	"encoding/json"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

// The archive item encoder turns staged pages and graph operations into
// import items in archive order and hands each one to the chunk writer.

func appendWorkspaceImportArchivePages(w *workspaceImportArchiveChunkWriter, db *sql.DB) (string, int, error) {
	// Parents first (workspace_import_archive_page_order.go).
	order, err := workspaceImportArchivePageOrder(db)
	if err != nil {
		return "", 0, err
	}
	title := "Leafen archive"
	count := 0
	for _, sequence := range order {
		var encoded string
		if err := db.QueryRow(`SELECT value_json FROM entities WHERE kind = ? AND sequence = ?`,
			workspaceExportItemPage, sequence).Scan(&encoded); err != nil {
			return "", 0, workspaceImportStorageError(err)
		}
		item, candidateTitle, err := workspaceImportArchivePageItem(db, encoded, float64(sequence))
		if err != nil {
			return "", 0, err
		}
		if count == 0 && candidateTitle != "" {
			title = candidateTitle
		}
		if err := w.append(item); err != nil {
			return "", 0, err
		}
		count++
	}
	if count == 0 {
		return "", 0, workspaceImportInputError()
	}
	return title, count, nil
}

func workspaceImportArchivePageItem(
	db *sql.DB,
	encoded string,
	fallbackPosition float64,
) (workspaceImportStagedItem, string, error) {
	value := archivePageValue{}
	if json.Unmarshal([]byte(encoded), &value) != nil {
		return workspaceImportStagedItem{}, "", workspaceImportInputError()
	}
	parentID := ""
	var err error
	if value.ParentID != "" {
		parentID, err = workspaceImportArchiveReference(db, value.ParentID, workspaceExportItemPage)
		if err != nil {
			// A database page's sub-page is made under the page holding its
			// database, before the database page is, and moves under it once
			// it is.
			parentID, err = workspaceImportArchiveRowHostPage(db, value.ParentID)
		}
		if err != nil {
			return workspaceImportStagedItem{}, "", err
		}
	}
	id, err := workspaceImportArchiveReference(db, value.ID, workspaceExportItemPage)
	if err != nil {
		return workspaceImportStagedItem{}, "", err
	}
	if value.IconType == "image" && strings.HasPrefix(value.Icon, workspaceImportArchiveFileMarkerPrefix) {
		value.Icon, err = workspaceImportArchiveMarkedFileReference(db, value.Icon)
		if err != nil {
			return workspaceImportStagedItem{}, "", err
		}
	}
	if value.IconType == "custom_emoji" {
		value.Icon, value.IconType, err = workspaceImportArchiveCustomEmojiIcon(db, value.Icon, value.CustomEmoji)
		if err != nil {
			return workspaceImportStagedItem{}, "", err
		}
	}
	if strings.HasPrefix(value.Cover, workspaceImportArchiveFileMarkerPrefix) {
		value.Cover, err = workspaceImportArchiveMarkedFileReference(db, value.Cover)
		if err != nil {
			return workspaceImportStagedItem{}, "", err
		}
	}
	if !validWorkspaceImportArchivePage(value) {
		return workspaceImportStagedItem{}, "", workspaceImportInputError()
	}
	position := fallbackPosition
	if value.Position != nil {
		position = *value.Position
	}
	var hasYgo bool
	if err := db.QueryRow(`SELECT EXISTS(SELECT 1 FROM ygo_pages WHERE page_id = ?)`, value.ID).Scan(&hasYgo); err != nil {
		return workspaceImportStagedItem{}, "", workspaceImportStorageError(err)
	}
	var teamspace *workspaceImportStagedTeamspace
	if value.ParentID == "" {
		if teamspace, err = workspaceImportArchivePageTeamspace(db, value.TeamspaceID); err != nil {
			return workspaceImportStagedItem{}, "", err
		}
	}
	// A page a full-page database left as a signpost leads to the database's
	// imported block, the database's own ID, when the archive holds it; else
	// it comes in as a page in the trash.
	// A moved workspace's page keeps who made and last changed it and its
	// reactions where the people were paired, one not paired by name.
	authors, err := workspaceImportArchivePageAuthorsOf(db, value)
	if err != nil {
		return workspaceImportStagedItem{}, "", err
	}
	if err := workspaceImportArchiveReactions(db, value.Reactions); err != nil {
		return workspaceImportStagedItem{}, "", err
	}
	titleSpans, err := archivedPageTitleSpans(db, value.Title, value.TitleSpans)
	if err != nil {
		return workspaceImportStagedItem{}, "", err
	}
	verification, err := workspaceImportArchiveVerification(db, value.Verification)
	if err != nil {
		return workspaceImportStagedItem{}, "", err
	}
	movedDatabase := ""
	if value.MovedDatabase != nil && *value.MovedDatabase != "" && value.InTrash {
		if block, err := workspaceImportArchiveReference(db, *value.MovedDatabase, workspaceExportItemBlock); err == nil { // dropped read: a read of the archive's own file: one that fails is the archive's, read as no moved database
			movedDatabase = block
		}
	}
	return workspaceImportStagedItem{PageID: id, Page: &workspaceImportStagedPage{
		ID: id, TeamspaceID: value.TeamspaceID, ParentID: parentID,
		Position: position, BodyPosition: value.BodyPosition, Title: value.Title, TitleSpans: titleSpans, Content: value.Content,
		Icon: value.Icon, IconType: value.IconType, Cover: value.Cover,
		CoverPosition: value.CoverPosition, Font: normalizedPageFont(value.Font),
		SmallText:              value.SmallText != nil && *value.SmallText,
		FullWidth:              value.FullWidth != nil && *value.FullWidth,
		BacklinksDisplay:       normalizedPageCustomizationDisplay(value.BacklinksDisplay),
		PageCommentsDisplay:    normalizedPageCustomizationDisplay(value.PageCommentsDisplay),
		TableOfContentsDisplay: normalizedPageTableOfContentsDisplay(value.TableOfContentsDisplay), InlineCommentsDisplay: normalizedPageInlineCommentsDisplay(value.InlineCommentsDisplay),
		Kind: archivePageKind(value.Kind), MovedDatabase: movedDatabase, workspaceImportPageAnchor: workspaceImportArchivePageAnchor(db, value),
		InTrash: value.InTrash, TrashedAt: value.TrashedAt, ArchivedAt: value.ArchivedAt,
		IsLocked: value.IsLocked != nil && *value.IsLocked,
		Root:     value.ParentID == "", HasYgo: hasYgo, Teamspace: teamspace,
		Reactions: value.Reactions, workspaceImportArchiveAuthors: authors, EditedAt: workspaceImportArchiveEditedAt(value.UpdatedAt), MadeAt: workspaceImportArchiveEditedAt(value.CreatedAt),
		Verification: verification, archiveBroughtIn: value.archiveBroughtIn,
	}}, strings.TrimSpace(value.Title), nil
}

// workspaceImportArchiveEditedAt is an archived page's last edit time as a
// page keeps it, or none for a time that can't be read.
func workspaceImportArchiveEditedAt(raw string) string {
	edited, err := types.ParseDateTime(strings.TrimSpace(raw))
	if err != nil || edited.IsZero() || edited.Time().After(time.Now().Add(time.Minute)) {
		return ""
	}
	return edited.String()
}

func validWorkspaceImportArchivePage(value archivePageValue) bool {
	if strings.TrimSpace(value.ID) != value.ID || value.ID == "" || len(value.ID) > maxGraphIdentifierLength ||
		strings.TrimSpace(value.TeamspaceID) != value.TeamspaceID || len(value.TeamspaceID) > maxWorkspacePermissionIdentifierLength ||
		strings.TrimSpace(value.ParentID) != value.ParentID || len(value.ParentID) > maxGraphIdentifierLength ||
		value.ParentID == value.ID || utf8.RuneCountInString(value.Title) > maxGraphTitleRunes || len(value.Content) > 2_000_000 ||
		!validWorkspaceImportArchivePageIcon(value.Icon, value.IconType) ||
		utf8.RuneCountInString(value.Cover) > maxPageCoverRunes || value.CoverPosition < 0 || value.CoverPosition > 100 ||
		// Empty is the default, as every reader takes it: a database item's
		// page keeps these so, also once it was taken out of its database.
		(value.Font != nil && *value.Font != "" && !validPageFont(*value.Font)) ||
		(value.BacklinksDisplay != nil && *value.BacklinksDisplay != "" && !validPageCustomizationDisplay(*value.BacklinksDisplay)) ||
		(value.PageCommentsDisplay != nil && *value.PageCommentsDisplay != "" && !validPageCustomizationDisplay(*value.PageCommentsDisplay)) ||
		(value.TableOfContentsDisplay != nil && *value.TableOfContentsDisplay != "" && !validPageTableOfContentsDisplay(*value.TableOfContentsDisplay)) ||
		(value.InlineCommentsDisplay != nil && *value.InlineCommentsDisplay != "" && !validPageInlineCommentsDisplay(*value.InlineCommentsDisplay)) ||
		// A page an older archive kept without its kind is a page.
		(value.Kind != nil && *value.Kind != "" && *value.Kind != pageKindPage && *value.Kind != pageKindDatabase) ||
		(value.Position != nil && (math.IsNaN(*value.Position) || math.IsInf(*value.Position, 0))) ||
		(value.BodyPosition != nil && *value.BodyPosition < 0) ||
		!validWorkspaceImportCommentReactions(value.Reactions) {
		return false
	}
	if value.TrashedAt != nil {
		trashedAt := strings.TrimSpace(*value.TrashedAt)
		if !value.InTrash || trashedAt != *value.TrashedAt || len(trashedAt) > 64 {
			return false
		}
		if _, err := time.Parse(time.RFC3339Nano, trashedAt); err != nil {
			return false
		}
	}
	return value.ArchivedAt == nil || validWorkspaceImportArchivedAt(*value.ArchivedAt)
}

// validWorkspaceImportArchivedAt accepts the archive time an export keeps
// for an archived page or row page.
func validWorkspaceImportArchivedAt(archivedAt string) bool {
	if archivedAt == "" || strings.TrimSpace(archivedAt) != archivedAt || len(archivedAt) > 64 {
		return false
	}
	_, err := time.Parse(time.RFC3339Nano, archivedAt)
	return err == nil
}

// archivePageKind keeps an archived page's kind; an archive from before
// kinds were kept has none.
func archivePageKind(kind *string) string {
	if kind == nil {
		return ""
	}
	return *kind
}

func validWorkspaceImportArchivePageIcon(icon, iconType string) bool {
	if utf8.RuneCountInString(icon) > maxPageIconRunes || utf8.RuneCountInString(iconType) > maxPageIconType {
		return false
	}
	if icon == "" {
		return iconType == "" || iconType == "none"
	}
	return validStoredPresentationIcon(icon, iconType)
}

// appendWorkspaceImportArchiveOperations writes a pass of an archive read
// whole, by the filter and items an archive prepared as it uploads takes
// (workspace_import_archive_prepare_transform.go).
func appendWorkspaceImportArchiveOperations(
	w *workspaceImportArchiveChunkWriter, db *sql.DB, pass workspaceImportArchiveTransformPass,
) error {
	passFilter, err := workspaceImportArchivePassFilter(pass)
	if err != nil {
		return err
	}
	levelFilter, levelArgs := workspaceImportArchiveLevelFilter(pass)
	order := "page_id, sequence"
	if workspaceImportArchivePlacingPass(pass) {
		host, _ := workspaceImportArchiveBlockHost(pass.kind)
		order = host + ", parent_id, position, source_id"
	}
	rows, err := db.Query(`SELECT sequence, source_id, page_id, value_json FROM entities WHERE kind = ?`+
		passFilter+levelFilter+` ORDER BY `+order, append([]any{pass.kind}, levelArgs...)...)
	if err != nil {
		return workspaceImportStorageError(err)
	}
	defer rows.Close()
	for rows.Next() {
		row := workspaceImportArchiveTransformRow{}
		if rows.Scan(&row.sequence, &row.sourceID, &row.pageID, &row.encoded) != nil {
			return workspaceImportInputError()
		}
		items, _, err := workspaceImportArchiveTransformItems(db, pass, row)
		if err != nil {
			return err
		}
		for _, item := range items {
			if err := w.append(item); err != nil {
				return err
			}
		}
	}
	if err := rows.Err(); err != nil {
		return workspaceImportStorageError(err)
	}
	return nil
}

// workspaceImportArchiveBlockType reads an archived block's type.
func workspaceImportArchiveBlockType(encoded string) (string, error) {
	block := struct {
		Type string `json:"type"`
	}{}
	if json.Unmarshal([]byte(encoded), &block) != nil {
		return "", workspaceImportInputError()
	}
	return block.Type, nil
}

// workspaceImportArchiveTableRowItems are a table's rows, each under the
// table, in their order, to come right after it — a page's table or one in a
// database row's page.
func workspaceImportArchiveTableRowItems(
	db *sql.DB, kind, mode, tableSourceID, pageID, tableID string,
) ([]workspaceImportStagedItem, error) {
	rows, err := db.Query(`
		SELECT source_id, value_json FROM entities INDEXED BY entities_kind_parent
		WHERE kind = ? AND parent_id = ? ORDER BY position, source_id
	`, kind, tableSourceID)
	if err != nil {
		return nil, workspaceImportStorageError(err)
	}
	type tableRow struct{ sourceID, encoded string }
	found := []tableRow{}
	for rows.Next() {
		var row tableRow
		if rows.Scan(&row.sourceID, &row.encoded) != nil {
			rows.Close()
			return nil, workspaceImportInputError()
		}
		found = append(found, row)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, workspaceImportStorageError(err)
	}
	rows.Close()
	items := make([]workspaceImportStagedItem, 0, len(found))
	for _, row := range found {
		var item workspaceImportStagedItem
		if kind == workspaceExportItemRowPageBlock {
			item, err = workspaceImportArchiveRowBlockOperation(db, mode, row.encoded)
		} else {
			item, err = workspaceImportArchiveOperation(db, kind, mode, row.sourceID, pageID, row.encoded)
		}
		if err != nil {
			return nil, err
		}
		if item.Operation == nil || item.Operation.Block == nil || item.Operation.Block.Type != graphBlockTypeTableRow {
			return nil, workspaceImportInputError()
		}
		parent := tableID
		item.Operation.Block.ParentID = &parent
		items = append(items, item)
	}
	return items, nil
}

// workspaceImportArchiveRowInTable tells whether an archived row stands in a
// table.
func workspaceImportArchiveRowInTable(db *sql.DB, kind, sourceID string) (bool, error) {
	var inTable bool
	if err := db.QueryRow(`
		SELECT EXISTS (
			SELECT 1 FROM entities AS held JOIN entities AS holder ON holder.kind = held.kind AND holder.source_id = held.parent_id
			WHERE held.kind = ? AND held.source_id = ? AND json_extract(holder.value_json, '$.type') = ?
		)
	`, kind, sourceID, graphBlockTypeTable).Scan(&inTable); err != nil {
		return false, workspaceImportStorageError(err)
	}
	return inTable, nil
}

// workspaceImportArchiveRootTableMode reports a pass that makes a page's
// blocks without their places: a table comes with its rows in it there, as a
// table can't be without rows nor a row outside its table.
func workspaceImportArchiveRootTableMode(kind, mode string) bool {
	return (kind == workspaceExportItemBlock || kind == workspaceExportItemRowPageBlock) &&
		(mode == "root_source" || mode == "root_remaining")
}

func workspaceImportArchiveOperation(
	db *sql.DB,
	kind, mode, sourceID, pageID, encoded string,
) (workspaceImportStagedItem, error) {
	switch kind {
	case workspaceExportItemDataSource:
		value := archiveDataSourceValue{}
		if json.Unmarshal([]byte(encoded), &value) != nil {
			return workspaceImportStagedItem{}, workspaceImportInputError()
		}
		id, err := workspaceImportArchiveReference(db, value.ID, workspaceExportItemDataSource)
		if err != nil {
			return workspaceImportStagedItem{}, err
		}
		icon, iconType, err := workspaceImportArchivePresentationIcon(db, value.Icon, value.IconType, value.CustomEmoji)
		if err != nil {
			return workspaceImportStagedItem{}, err
		}
		wiki, err := workspaceImportArchiveWikiSource(db, value)
		if err != nil {
			return workspaceImportStagedItem{}, err
		}
		taskSettings, err := workspaceImportArchiveTaskSettings(db, value)
		if err != nil {
			return workspaceImportStagedItem{}, err
		}
		// A database's cover comes in as a page's does.
		cover, coverPosition := value.Cover, 50
		if value.CoverPosition != nil {
			coverPosition = *value.CoverPosition
		}
		if utf8.RuneCountInString(cover) > maxPageCoverRunes || coverPosition < 0 || coverPosition > 100 {
			return workspaceImportStagedItem{}, workspaceImportInputError()
		}
		if strings.HasPrefix(cover, workspaceImportArchiveFileMarkerPrefix) {
			if cover, err = workspaceImportArchiveMarkedFileReference(db, cover); err != nil {
				return workspaceImportStagedItem{}, err
			}
		}
		// What its name and description mention are the pages and people here.
		if value.TitleSpans, err = rewriteWorkspaceImportArchiveSpans(db, value.TitleSpans); err != nil {
			return workspaceImportStagedItem{}, err
		}
		if value.DescriptionSpans, err = rewriteWorkspaceImportArchiveSpans(db, value.DescriptionSpans); err != nil {
			return workspaceImportStagedItem{}, err
		}
		description, descriptionHidden := value.Description, value.DescriptionHidden
		verification, err := workspaceImportArchiveVerification(db, value.Verification)
		if err != nil {
			return workspaceImportStagedItem{}, err
		}
		identity, times := importedDataSourceStarterIdentity(value.StarterIdentity), workspaceImportArchiveTimesOf(value.CreatedAt, value.UpdatedAt)
		return workspaceImportStagedItem{PageID: pageID, WikiSource: wiki, TaskSettings: taskSettings, StarterIdentity: identity,
			SourceTimes: times, SourceVerification: verification, Operation: &graphOperation{
				Kind: graphOperationKindUpsertDataSource,
				DataSource: &graphDataSource{
					ID: id, Title: value.Title, TitleSpans: value.TitleSpans, Icon: &icon, IconType: &iconType,
					Description: &description, DescriptionSpans: value.DescriptionSpans, DescriptionHidden: &descriptionHidden,
					Cover: &cover, CoverPosition: &coverPosition,
				},
			}}, nil
	case workspaceExportItemProperty:
		value := archivePropertyValue{}
		if json.Unmarshal([]byte(encoded), &value) != nil {
			return workspaceImportStagedItem{}, workspaceImportInputError()
		}
		id, err := workspaceImportArchiveReference(db, value.ID, workspaceExportItemProperty)
		if err != nil {
			return workspaceImportStagedItem{}, err
		}
		source, err := workspaceImportArchiveReference(db, value.DataSourceID, workspaceExportItemDataSource)
		if err != nil {
			return workspaceImportStagedItem{}, err
		}
		config, err := rewriteWorkspaceImportArchiveJSON(db, value.Config)
		if err != nil {
			return workspaceImportStagedItem{}, err
		}
		if value.DeletedAt != nil && !validWorkspaceImportArchivedAt(*value.DeletedAt) {
			return workspaceImportStagedItem{}, workspaceImportInputError()
		}
		return workspaceImportStagedItem{PageID: pageID, PropertyDeletedAt: value.DeletedAt, PropertyUndone: value.Undone, Operation: &graphOperation{
			Kind:     graphOperationKindUpsertProperty,
			Property: &graphProperty{ID: id, DataSourceID: source, Type: value.Type, Name: value.Name, Position: value.Position, Config: config},
		}}, nil
	case workspaceExportItemView:
		value := archiveViewValue{}
		if json.Unmarshal([]byte(encoded), &value) != nil {
			return workspaceImportStagedItem{}, workspaceImportInputError()
		}
		id, err := workspaceImportArchiveReference(db, value.ID, workspaceExportItemView)
		if err != nil {
			return workspaceImportStagedItem{}, err
		}
		source, err := workspaceImportArchiveReference(db, value.DataSourceID, workspaceExportItemDataSource)
		if err != nil {
			return workspaceImportStagedItem{}, err
		}
		config, err := rewriteWorkspaceImportArchiveJSON(db, value.Config)
		if err == nil {
			config, err = broughtFormViewConfig(value.Type, config)
		}
		if err != nil {
			return workspaceImportStagedItem{}, err
		}
		return workspaceImportStagedItem{PageID: pageID, Operation: &graphOperation{
			Kind: graphOperationKindUpsertView,
			View: &graphDatabaseView{ID: id, DataSourceID: source, Type: value.Type, Name: value.Name, Position: value.Position, Config: config},
		}}, nil
	case workspaceExportItemRow:
		return workspaceImportArchiveRowOperation(db, mode, pageID, encoded)
	case workspaceExportItemBlock:
		return workspaceImportArchiveBlockOperation(db, mode, sourceID, pageID, encoded)
	default:
		return workspaceImportStagedItem{}, workspaceImportInputError()
	}
}
