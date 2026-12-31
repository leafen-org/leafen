package app

import (
	"encoding/json"
	"fmt"
	"maps"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/google/uuid"
)

// applyNotionFile makes a file, image, PDF, video or audio block: true when
// it made one with its file, when the file was left out — its block then an
// empty place named after it (notion_import_file_place.go) — and when a run
// again changed one a run made before (rewriteNotionMigrationFileBlock). An
// empty place a run left that takes its file now is made whole and changed.
func applyNotionFile(
	app core.App,
	job storedJob,
	payload notionImportJobPayload,
	source storedNotionSource,
	structuralDocuments map[string]*structuralMutationBatch,
	mappings *notionApplyMappings,
) (bool, bool, bool, error) {
	if blockID, found := mappings.nativeID(source.SourceID, "block"); found {
		return applyNotionFileAgain(app, job, payload, source, blockID, structuralDocuments)
	}
	metadata, err := decodeNotionFileSourceMetadata(source.Text)
	if err != nil {
		return false, false, false, err
	}
	pageID, parentID, err := notionImportBlockParent(app, source, mappings)
	if err != nil {
		return false, false, false, err
	}
	caption, err := notionSourceTextGraphSpans(metadata.Caption)
	if err != nil {
		return false, false, false, err
	}
	content, blockType, omitted := []byte(nil), source.Kind, false
	if metadata.Empty {
		// An empty block waiting for its file or link, as one put in on the screen.
		empty := map[string]any{}
		if len(caption) > 0 {
			empty["caption"] = caption
		}
		maps.Copy(empty, metadata.Settings)
		content, err = json.Marshal(empty)
	} else if metadata.ExternalURL != "" {
		value := map[string]any{"url": metadata.ExternalURL, "caption": caption}
		if source.Kind == graphBlockTypeFile {
			value["source"], value["name"] = graphExternalFileSource, source.Title
		}
		content, err = json.Marshal(value)
	} else {
		task, loadErr := loadNotionFileTask(app, job.ID, source.SourceID)
		if loadErr != nil {
			return false, false, false, loadErr
		}
		if task.Status == "omitted" {
			// Its place stays, named after it, for the file copied again.
			content, omitted = missingFileBlockContent(source.Title, caption), true
		} else {
			content, blockType, err = notionCopiedFileContent(app, job, task, metadata, source.Kind, caption)
		}
	}
	if err == nil && !omitted && !metadata.Empty {
		// Its size as Notion keeps it, when the reading came first (notion_migration_formats_media.go).
		content, err = notionMigrationMediaContent(app, payload.MigrationID, source.SourceID, blockType, content)
		if err == nil {
			content, err = metadata.asMade(blockType).drawn(content)
		}
	}
	if err != nil {
		return false, false, false, err
	}
	blockID := uuid.NewString()
	batch, err := loadStructuralMutationBatch(app, pageID, structuralDocuments)
	if err != nil {
		return false, false, false, err
	}
	afterID, err := placeNotionImportBlock(app, job, payload, source, batch, parentID, blockID, mappings)
	if err != nil {
		return false, false, false, err
	}
	operations := []graphOperation{{
		Kind: graphOperationKindUpsertBlock,
		Block: &graphBlock{
			ID: blockID, ParentID: optionalNotionImportParentID(parentID), AfterID: afterID,
			Position: fmt.Sprintf("notion:%010d", source.Position),
			Type:     blockType, Content: content,
		},
	}}
	if err := applyNotionGraphOperations(
		app, batch, payload.AuthorityOwnerID, job.WorkspaceID, pageID, job.Owner, operations,
	); err != nil {
		return false, false, false, err
	}
	if err := mappings.insert(source.SourceID, blockID, "block"); err != nil {
		return false, false, false, err
	}
	return !omitted, omitted, false, nil
}
