package app

import (
	"database/sql"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A file the Notion import couldn't copy — Notion no longer gives it, or it
// isn't a file Leafen keeps — keeps its place on its page, as a file a ZIP's
// page uses that couldn't be uploaded does (workspace_import_missing_files.go):
// an empty block of its kind named after it, which a person can put the file
// into, and which "copy again" (notion_import_file_recovery.go) and a run
// again that copies it fill where it stands. The import still counts the
// file as left out, with its page, until then; the place isn't counted as a
// block made, since the file is what the block is for.

// notionCopiedFileContent is the content of a file block holding the file a
// task copied: an embed of a file Notion kept stays an embed where one can
// show it.
func notionCopiedFileContent(
	app core.App, job storedJob, task storedNotionFileTask, metadata notionFileSourceMetadata, kind string,
	caption []graphTextSpan,
) (json.RawMessage, string, error) {
	if task.Status != "copied" || task.FileID == "" {
		return nil, "", errors.New(errorCodeNotionImportFileCopyRequired)
	}
	file, err := app.FindRecordById(filesCollection, task.FileID)
	if storageFailure(err) {
		return nil, "", err
	}
	if err != nil || !workspaceFileRecordBelongsTo(file, job.WorkspaceID) {
		return nil, "", errors.New(errorCodeNotionImportFileCopyRequired)
	}
	blockType := kind
	if metadata.Block == graphBlockTypeEmbed && !(metadata.Brought && notionBundleHTMLType(file.GetString("content_type"))) &&
		notionManagedFileContentCompatible(graphBlockTypeEmbed, canonicalGraphFileContent(file)) {
		blockType = graphBlockTypeEmbed
	}
	content, err := json.Marshal(map[string]any{
		"fileId": file.Id, "name": file.GetString("original_name"),
		"size": int64(file.GetFloat("size")), "contentType": file.GetString("content_type"),
		"sha256": file.GetString("sha256"), "caption": caption,
	})
	return content, blockType, err
}

// notionFilePlaceWaiting says whether a block an import made is still the
// empty place of a file it couldn't copy: no file and no link in it.
func notionFilePlaceWaiting(app core.App, blockID string) (bool, error) {
	stored, found, err := loadStoredNotionBlock(app, blockID)
	if err != nil || !found {
		return false, err
	}
	if _, file := graphManagedFileBlockTypes[stored.Type]; !file && stored.Type != graphBlockTypePDF && stored.Type != graphBlockTypeEmbed {
		return false, nil
	}
	return emptyFileBlockContent(stored.Content), nil
}

// applyNotionFileAgain is a file source whose block a run made before: an
// empty place takes the file this run, or a "copy again", copied, and stays
// while the file is still missing; any other block is rewritten by its
// source (rewriteNotionMigrationFileBlock). As applyNotionFile, it answers
// whether a block now holds the file, the file was left out, and the block
// changed.
func applyNotionFileAgain(
	app core.App, job storedJob, payload notionImportJobPayload, source storedNotionSource, blockID string,
	structuralDocuments map[string]*structuralMutationBatch,
) (bool, bool, bool, error) {
	waiting, err := notionFilePlaceWaiting(app, blockID)
	if err != nil {
		return false, false, false, err
	}
	metadata, err := decodeNotionFileSourceMetadata(source.Text)
	if err != nil {
		return false, false, false, err
	}
	task, err := storedNotionFileTask{}, error(nil)
	if waiting && metadata.ExternalURL == "" {
		task, err = loadNotionFileTask(app, job.ID, source.SourceID)
	}
	if !waiting || metadata.ExternalURL != "" || errors.Is(err, sql.ErrNoRows) || task.Status == "omitted" {
		// Its caption follows the source; an empty place stays empty.
		changed, rewriteErr := rewriteNotionMigrationFileBlock(app, job, payload, source, blockID, structuralDocuments)
		return false, waiting && task.Status == "omitted", changed, rewriteErr
	}
	if err != nil {
		return false, false, false, err
	}
	caption, err := notionSourceTextGraphSpans(metadata.Caption)
	if err != nil {
		return false, false, false, err
	}
	content, blockType, err := notionCopiedFileContent(app, job, task, metadata, source.Kind, caption)
	if err == nil {
		// With its size as Notion keeps it, when a reading came (notion_migration_formats_media.go).
		content, err = notionMigrationMediaContent(app, payload.MigrationID, source.SourceID, blockType, content)
	}
	if err == nil {
		content, err = metadata.asMade(blockType).drawn(content)
	}
	if err != nil {
		return false, false, false, err
	}
	stored, found, err := loadStoredNotionBlock(app, blockID)
	if err != nil || !found {
		return false, false, false, err
	}
	if err := writeNotionMigrationBlock(app, job, payload, stored, blockType, content, structuralDocuments); err != nil {
		return false, false, false, err
	}
	// A run's end says how it left the block; a "copy again" after the run
	// leaves the ledger as the run did.
	if payload.MigrationID != "" && job.Status != durableJobStatusCompleted {
		if err := keepNotionMigrationBlockRewritten(app, payload.MigrationID, source, blockID, stored.PageID); err != nil {
			return false, false, false, err
		}
	}
	return true, false, true, nil
}
