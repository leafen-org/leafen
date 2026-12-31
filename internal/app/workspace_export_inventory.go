package app

import (
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/reearth/ygo/crdt"
)

var workspaceExportFileRecordIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{15}$`)

const (
	workspaceExportItemPage              = "page"
	workspaceExportItemBlock             = "block"
	workspaceExportItemDataSource        = "dataSource"
	workspaceExportItemView              = "view"
	workspaceExportItemProperty          = "property"
	workspaceExportItemRow               = "row"
	workspaceExportItemYgo               = "ygoDocument"
	workspaceExportItemComment           = "comment"
	workspaceExportItemTemplate          = "template"
	workspaceExportItemDatabaseContainer = "databaseContainer"
	workspaceExportItemBlockTrash        = "blockTrash"
	workspaceExportItemCustomEmoji       = "customEmoji"
	workspaceExportItemRowPageBlock      = "rowPageBlock"
	workspaceExportItemRowBlockTrash     = "rowBlockTrash"
	workspaceExportItemTeamspace         = "teamspace"
)

type storedWorkspaceExportInventoryItem struct {
	Kind    string `db:"kind"`
	SortKey string `db:"sort_key"`
	PageID  string `db:"page_id"`
	Payload string `db:"payload"`
}

type workspaceExportInventoryItem struct {
	Kind  string         `json:"kind"`
	Value map[string]any `json:"value"`
}

type workspaceExportFileSnapshot struct {
	RecordID    string `db:"record_id" json:"recordId"`
	StorageKey  string `db:"storage_key" json:"storageKey"`
	Name        string `db:"name" json:"name"`
	ContentType string `db:"content_type" json:"contentType"`
	Bytes       int64  `db:"bytes" json:"bytes"`
	SHA256      string `db:"sha256" json:"sha256"`
	Scope       string `db:"scope" json:"scope"`
}

type workspaceExportInventoryChunk struct {
	Items []workspaceExportInventoryItem `json:"items"`
	Files []workspaceExportFileSnapshot  `json:"files"`
	// OmittedFiles counts the files its pages name that are still arriving or
	// gone, OmittedFilePages the first of those pages.
	OmittedFiles     int      `json:"omittedFiles,omitzero"`
	OmittedFilePages []string `json:"omittedFilePages,omitempty"`
	// Read are the items the window read, by kind (workspace_export_whole.go),
	// Blocks its blocks by the pages they came from, and EndsInBlocks says its
	// last item is one, whose page may go on (workspace_export_page_whole.go).
	Read         map[string]int              `json:"-"`
	Blocks       []workspaceExportPageBlocks `json:"-"`
	EndsInBlocks bool                        `json:"-"`
}

func loadWorkspaceExportInventory(
	app core.App,
	authorization workspaceAuthorization,
	cursor string,
	limit int,
) (workspaceExportInventoryChunk, string, bool, error) {
	return loadWorkspaceExportInventoryForJob(
		app, authorization, storedJob{},
		workspaceExportJobPayload{Scope: workspaceExportScope{Kind: workspaceExportScopeWorkspace}},
		cursor, limit,
	)
}

// loadWorkspaceExportInventoryForJob reads the export's next window. An
// archive's window may hold nothing once what names a database out of sight
// is left out (workspace_export_gone_links.go); the one after it goes on.
func loadWorkspaceExportInventoryForJob(
	app core.App,
	authorization workspaceAuthorization,
	job storedJob,
	payload workspaceExportJobPayload,
	cursor string,
	limit int,
) (workspaceExportInventoryChunk, string, bool, error) {
	read, blocks := map[string]int{}, []workspaceExportPageBlocks{}
	for {
		chunk, next, done, err := loadWorkspaceExportInventoryWindowForJob(app, authorization, job, payload, cursor, limit)
		for kind, count := range chunk.Read {
			read[kind] += count
		}
		blocks = append(blocks, chunk.Blocks...)
		chunk.Read, chunk.Blocks = read, blocks
		if err != nil || done || len(chunk.Items) > 0 || next == cursor {
			return chunk, next, done, err
		}
		cursor = next
	}
}

func loadWorkspaceExportInventoryWindowForJob(
	app core.App,
	authorization workspaceAuthorization,
	job storedJob,
	payload workspaceExportJobPayload,
	cursor string,
	limit int,
) (workspaceExportInventoryChunk, string, bool, error) {
	var stored []storedWorkspaceExportInventoryItem
	var done bool
	var err error
	if payload.Scope.Kind == workspaceExportScopeWorkspace {
		stored, done, err = loadWorkspaceExportInventoryWindow(
			app, authorization, newWorkspaceExportPageFilter(job, payload), cursor, limit,
		)
	} else {
		stored, done, err = loadWorkspaceExportScopedInventoryWindow(app, authorization, job, payload, cursor, limit)
	}
	if err != nil {
		return workspaceExportInventoryChunk{}, "", false, err
	}
	stored, documents, byteBounded, err := materializeWorkspaceExportYgoRowsWithinBudget(app, stored, payload.whole())
	if err != nil {
		return workspaceExportInventoryChunk{}, "", false, err
	}
	if byteBounded {
		done = false
	}
	items := make([]workspaceExportInventoryItem, 0, len(stored))
	rowIDsByPage := map[string][]string{}
	rowDocuments := map[string]*crdt.Doc{}
	blocks := []workspaceExportPageBlocks{}
	for index, row := range stored {
		value := documents[index]
		if value == nil {
			value = map[string]any{}
			if err := json.Unmarshal([]byte(row.Payload), &value); err != nil {
				return workspaceExportInventoryChunk{}, "", false, err
			}
		}
		if row.Kind == workspaceExportItemRowPageBlock {
			if err := fillWorkspaceExportRowPageBlockText(app, value, rowDocuments); err != nil {
				return workspaceExportInventoryChunk{}, "", false, err
			}
		}
		if row.Kind == workspaceExportItemRow {
			rowID, _ := value["id"].(string)
			rowIDsByPage[row.PageID] = append(rowIDsByPage[row.PageID], rowID)
		}
		if row.Kind == workspaceExportItemBlock || row.Kind == workspaceExportItemRowPageBlock {
			pageID := firstNonempty(mapString(value, "rowId"), row.PageID)
			if last := len(blocks) - 1; last >= 0 && blocks[last].PageID == pageID && blocks[last].Kind == row.Kind {
				blocks[last].Count++
			} else {
				blocks = append(blocks, workspaceExportPageBlocks{Kind: row.Kind, PageID: pageID, Count: 1})
			}
		}
		items = append(items, workspaceExportInventoryItem{Kind: row.Kind, Value: value})
	}
	if err := attachWorkspaceExportRowValues(app, authorization.OwnerID, items, rowIDsByPage); err != nil {
		return workspaceExportInventoryChunk{}, "", false, err
	}
	archive := payload.Format == workspaceExportFormatNativeArchive || payload.Format == workspaceExportFormatPageNativeArchive
	if items, err = withoutWorkspaceExportGoneLinks(app, authorization.WorkspaceID, archive, items); err != nil {
		return workspaceExportInventoryChunk{}, "", false, err
	}
	if archive {
		if err := attachWorkspaceExportPageLayouts(app, authorization.WorkspaceID, items); err != nil {
			return workspaceExportInventoryChunk{}, "", false, err
		}
		if err := attachWorkspaceExportDatabaseSettings(app, authorization.WorkspaceID, items); err != nil {
			return workspaceExportInventoryChunk{}, "", false, err
		}
	}
	if payload.Format == workspaceExportFormatPageNativeArchive {
		if err := attachWorkspaceExportCustomEmojiPictures(app, authorization.WorkspaceID, items); err != nil {
			return workspaceExportInventoryChunk{}, "", false, err
		}
	}
	if !payload.whole() {
		if items, err = standingWorkspaceExportItems(app, job.Owner, items); err != nil {
			return workspaceExportInventoryChunk{}, "", false, err
		}
	}
	named := items
	if archive {
		shut, err := heldAsArchived(app, job.Owner, authorization.WorkspaceID, items)
		if err != nil {
			return workspaceExportInventoryChunk{}, "", false, err
		}
		named = slices.Concat(items, shut)
	}
	files, omitted, omittedPages, err := snapshotWorkspaceExportFiles(app, authorization.WorkspaceID, named)
	if err != nil {
		return workspaceExportInventoryChunk{}, "", false, err
	}
	// A workspace emoji whose picture stayed out is none.
	items = slices.DeleteFunc(items, func(item workspaceExportInventoryItem) bool {
		return item.Kind == workspaceExportItemCustomEmoji && item.Value["fileId"] == nil
	})
	nextCursor, read, endsInBlocks := cursor, map[string]int{}, false
	if len(stored) > 0 {
		last := stored[len(stored)-1]
		nextCursor = last.SortKey
		endsInBlocks = last.Kind == workspaceExportItemBlock || last.Kind == workspaceExportItemRowPageBlock
	}
	for _, row := range stored {
		read[row.Kind]++
	}
	return workspaceExportInventoryChunk{
		Items: items, Files: files, OmittedFiles: omitted, OmittedFilePages: omittedPages,
		Read: read, Blocks: blocks, EndsInBlocks: endsInBlocks,
	}, nextCursor, done, nil
}

// materializeWorkspaceExportYgoRowsWithinBudget reads the text documents of
// the window's document rows, each as its value (documents, by the row's
// place; nil for other rows), and a template's body, as long as the window
// stays within a chunk. A document's value is made as it is read, not written
// out and read back: a page's state was held in hexadecimal three times more
// besides — the line made of the value, that line's copy as bytes and the
// value read back from them (2026-12-22: exporting a page of 35 MB stored took
// in 2.05 GB, 1.79 GB so). One of an archive a person exports is as it stands,
// without what was deleted from it (whole, workspace_export_archive_standing.go).
func materializeWorkspaceExportYgoRowsWithinBudget(
	app core.App,
	rows []storedWorkspaceExportInventoryItem,
	whole bool,
) ([]storedWorkspaceExportInventoryItem, []map[string]any, bool, error) {
	documents := make([]map[string]any, len(rows))
	estimatedBytes := 0
	for index := range rows {
		if index > 0 && estimatedBytes >= workspaceExportChunkTargetBytes {
			return rows[:index], documents[:index], true, nil
		}
		nextBytes := len(rows[index].Kind) + 32
		if rows[index].Kind == workspaceExportItemYgo {
			// A page whose text is more than the server takes whole on its own
			// stops the export, saying so (ygo_document_reach.go): read and
			// written out, it held about nine times its stored size, and the
			// export, taken up again at each start, ended the server each time.
			for _, stream := range []ygoStreamTables{ygoCollaborationStream, ygoStructuralStream} {
				if beyond, err := ygoDocumentBeyondReach(app, stream, rows[index].PageID); err != nil {
					return nil, nil, false, err
				} else if beyond {
					return nil, nil, false, newWorkspaceExportFailure(errorCodeWorkspaceExportDocumentTooLarge)
				}
			}
			states, err := workspaceExportYgoStates(app, rows[index].PageID, whole)
			if err != nil {
				return nil, nil, false, err
			}
			value := map[string]any{
				"pageId": rows[index].PageID, "formatVersion": float64(ygoDocumentFormatVersion),
			}
			nextBytes += len(rows[index].PageID) + 96
			for field, state := range states {
				value[field] = hex.EncodeToString(state)
				nextBytes += 2 * len(state)
			}
			documents[index] = value
		} else {
			if rows[index].Kind == workspaceExportItemTemplate {
				payload, err := workspaceExportTemplatePayloadWithBody(app, rows[index].Payload)
				if err != nil {
					return nil, nil, false, err
				}
				rows[index].Payload = payload
			}
			nextBytes += len(rows[index].Payload)
		}
		if index > 0 && estimatedBytes+nextBytes > workspaceExportChunkTargetBytes {
			rows[index].Payload = ""
			return rows[:index], documents[:index], true, nil
		}
		estimatedBytes += nextBytes
	}
	return rows, documents, false, nil
}

// workspaceExportYgoStates are the states of a page's text and structure
// documents, those it has, by the field each goes in: all that is stored of
// them (whole), or as they stand.
func workspaceExportYgoStates(app core.App, pageID string, whole bool) (map[string][]byte, error) {
	if !whole {
		return standingYgoStates(app, pageID)
	}
	states := map[string][]byte{}
	if text, found, err := loadMaterializedYgoDocument(app, pageID); err != nil {
		return nil, err
	} else if found {
		states["stateHex"] = text.State
	}
	if structural, found, err := loadMaterializedYgoStructuralDocument(app, pageID); err != nil {
		return nil, err
	} else if found {
		states["structuralStateHex"] = structural.State
	}
	return states, nil
}

func attachWorkspaceExportRowValues(
	app core.App,
	owner string,
	items []workspaceExportInventoryItem,
	rowIDsByPage map[string][]string,
) error {
	valuesByRow := map[string]map[string]any{}
	for pageID, rowIDs := range rowIDsByPage {
		values, err := loadGraphRowValuesAhead(app, owner, pageID, rowIDs)
		if err != nil {
			return err
		}
		for _, value := range values {
			decoded := any(nil)
			if err := json.Unmarshal([]byte(value.Value), &decoded); err != nil {
				return err
			}
			if valuesByRow[value.RowID] == nil {
				valuesByRow[value.RowID] = map[string]any{}
			}
			cell := map[string]any{"type": value.Type, "value": decoded}
			// A text value's formatting goes with it, as the archive and the
			// document writers read JSON.
			if spans := databaseStoredSpans(value.Spans); len(spans) > 0 {
				decodedSpans := any(nil)
				if json.Unmarshal([]byte(value.Spans), &decodedSpans) == nil {
					cell["spans"] = decodedSpans
				}
			}
			valuesByRow[value.RowID][value.PropertyID] = cell
		}
	}
	for _, item := range items {
		if item.Kind == workspaceExportItemRow {
			rowID, _ := item.Value["id"].(string)
			item.Value["values"] = valuesByRow[rowID]
			if err := workspaceExportTemplateRowValues(app, item.Value); err != nil {
				return err
			}
		}
	}
	return nil
}

// workspaceExportOmittedPagesShown bounds the pages a finished export names
// for the files it left out.
const workspaceExportOmittedPagesShown = 20

// snapshotWorkspaceExportFiles are the files the items name, wherever they
// name them (workspace_file_names.go); how many of those stay out; and the
// first pages naming one that does.
func snapshotWorkspaceExportFiles(
	app core.App,
	workspaceID string,
	items []workspaceExportInventoryItem,
) ([]workspaceExportFileSnapshot, int, []string, error) {
	references, loose := map[string]string{}, map[string]bool{}
	for _, item := range items {
		mapWorkspaceFileNames(item.Value, func(name workspaceFileName) (string, bool) {
			fileID, managed := name.fileID()
			if !managed {
				return name.Text, true
			}
			scope := name.Scope
			if item.Kind == workspaceExportItemCustomEmoji {
				scope = "icons"
			}
			if _, met := loose[fileID]; !met {
				loose[fileID] = true
			}
			loose[fileID] = loose[fileID] && name.Loose && !name.addressed()
			if prior, met := references[fileID]; met && prior != scope {
				scope = "uploads"
			}
			references[fileID] = scope
			return name.Text, true
		})
	}
	ids := make([]string, 0, len(references))
	for id := range references {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	incompleteUploads, err := incompleteProductFileUploadIDs(app, ids)
	if err != nil {
		return nil, 0, nil, err
	}
	files := make([]workspaceExportFileSnapshot, 0, len(ids))
	omitted := map[string]struct{}{}
	for _, id := range ids {
		// A file still arriving, or gone since its page was written, stays out,
		// and the finished export says how many.
		if _, incomplete := incompleteUploads[id]; incomplete {
			omitted[id] = struct{}{}
			continue
		}
		record, err := app.FindRecordById(filesCollection, id)
		if errors.Is(err, sql.ErrNoRows) {
			// Words an icon alone holds are its own, not a file gone.
			if !loose[id] {
				omitted[id] = struct{}{}
			}
			continue
		}
		if err != nil {
			return nil, 0, nil, err
		}
		// Another workspace's file, left behind as its page came here, shows
		// nothing here.
		if !workspaceFileRecordBelongsTo(record, workspaceID) {
			if !loose[id] {
				omitted[id] = struct{}{}
			}
			continue
		}
		bytes := int64(record.GetFloat("size"))
		if bytes <= 0 {
			return nil, 0, nil, newWorkspaceExportFailure(errorCodeWorkspaceExportArtifactInvalid)
		}
		files = append(files, workspaceExportFileSnapshot{
			RecordID: id, StorageKey: record.BaseFilesPath() + "/" + record.GetString("blob"),
			Name: record.GetString("original_name"), ContentType: record.GetString("content_type"),
			Bytes: bytes, SHA256: record.GetString("sha256"), Scope: references[id],
		})
	}
	return files, len(omitted), dropWorkspaceExportFiles(items, omitted), nil
}

// dropWorkspaceExportFiles takes out of the items what names the files left
// out — an archive names no file it doesn't hold — and gives the first pages
// that named one.
func dropWorkspaceExportFiles(items []workspaceExportInventoryItem, omitted map[string]struct{}) []string {
	pageIDs := []string{}
	if len(omitted) == 0 {
		return pageIDs
	}
	for _, item := range items {
		pageID, _ := item.Value["pageId"].(string)
		if id, _ := item.Value["id"].(string); item.Kind == workspaceExportItemPage || item.Kind == workspaceExportItemRow {
			pageID = id
		}
		if dropWorkspaceFileNames(item.Value, omitted) && pageID != "" && !slices.Contains(pageIDs, pageID) &&
			len(pageIDs) < workspaceExportOmittedPagesShown {
			pageIDs = append(pageIDs, pageID)
		}
	}
	return pageIDs
}

func workspaceExportRevision(app core.App, workspaceID string) (int64, int, error) {
	var summary struct {
		Revision  int64 `db:"revision"`
		ItemCount int   `db:"item_count"`
	}
	err := app.DB().NewQuery(`
		SELECT [[revision]], [[item_count]] FROM {{leafen_workspace_content_revisions}}
		WHERE [[workspace_id]] = {:workspaceId}
	`).Bind(dbx.Params{"workspaceId": workspaceID}).One(&summary)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, fmt.Errorf("%s: missing workspace revision", errorCodeWorkspaceExportSourceChanged)
	}
	return summary.Revision, summary.ItemCount, err
}
