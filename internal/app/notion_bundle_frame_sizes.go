package app

import (
	"encoding/json"
	"maps"
	"slices"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A bundle's pictures, videos, PDFs and files come to the migration as wide,
// as high and where on the line their workspace draws them. Leafen's Notion
// API tells none of it, as Notion's doesn't, and the migration makes what it
// reads: a picture drawn 300 wide in the notes a tool brought, or in a Leafen
// file brought into a workspace that has pages, came across the whole column
// (2026-12-28). From Notion itself they come by the person's own reading
// (notion_migration_formats_media.go).

// notionBundleSizeKey is where a bundle's answer tells a block's size, which
// notionProviderObject reads.
const notionBundleSizeKey = "leafen_size"

// frameSizes gives the file blocks in a bundle's answer, still named by their
// Leafen IDs, the sizes their contents have.
func (ids notionBundleIDs) frameSizes(value any) error {
	blocks := map[string][]map[string]any{}
	notionBundleObjects(value, func(object map[string]any) {
		id, _ := object["id"].(string)
		blockType, _ := object["type"].(string)
		if id == "" || object["object"] != "block" || !notionMigrationMediaFramed(blockType) &&
			!oneOf(blockType, graphBlockTypeFile, graphBlockTypeAudio, graphBlockTypeEmbed) {
			return
		}
		if stored, ok := resolveNotionBlockID(ids.app, id); ok {
			blocks[stored] = append(blocks[stored], object)
		}
	})
	stored := make([]string, 0, len(blocks))
	for id := range blocks {
		stored = append(stored, id)
	}
	return notionBundleIDBatch(stored, func(placeholders string, params dbx.Params) error {
		rows := []struct {
			ID      string `db:"id"`
			Content string `db:"content"`
		}{}
		if err := ids.app.DB().NewQuery(`SELECT [[id]], [[content]] FROM {{leafen_blocks}}
			WHERE [[id]] IN (` + placeholders + `)`).Bind(params).All(&rows); err != nil {
			return err
		}
		for _, row := range rows {
			content := map[string]any{}
			if json.Unmarshal([]byte(row.Content), &content) != nil {
				continue
			}
			size := map[string]any{}
			if notionBlockSizeOf(content).into(size); len(size) == 0 {
				continue
			}
			for _, object := range blocks[row.ID] {
				object[notionBundleSizeKey] = size
			}
		}
		return nil
	})
}

// asMade is what its source tells of a file block made of blockType: an embed
// that came as its file (notion_bundle_left_places.go) is a line, which has no
// frame to be the size of (2026-12-30: a page's HTML embed drawn 300 high was
// refused as a file of that height, and left out).
func (metadata notionFileSourceMetadata) asMade(blockType string) notionFileSourceMetadata {
	if metadata.Block != graphBlockTypeEmbed || blockType == graphBlockTypeEmbed {
		return metadata
	}
	settings := map[string]any{}
	for _, key := range []string{"captionVisible", "color"} {
		if value, told := metadata.Settings[key]; told {
			settings[key] = value
		}
	}
	metadata.Size, metadata.Settings = nil, settings
	return metadata
}

// drawn is a new file block's content with the size its source tells, and what
// else a bundle keeps of it (notion_bundle_block_settings.go).
func (metadata notionFileSourceMetadata) drawn(content json.RawMessage) (json.RawMessage, error) {
	if metadata.Size == nil && len(metadata.Settings) == 0 {
		return content, nil
	}
	fields := map[string]any{}
	if err := json.Unmarshal(content, &fields); err != nil {
		return nil, err
	}
	if metadata.Size != nil {
		metadata.Size.into(fields)
	}
	maps.Copy(fields, metadata.Settings)
	return json.Marshal(fields)
}

// toldOf is what a run again is told more of a file block somebody changed since
// (tellNotionMigrationBlockMore): its settings, and its size where the block
// has none.
func (metadata notionFileSourceMetadata) toldOf(stored string, told *notionBundleTold) map[string]any {
	now, content := map[string]any{}, map[string]any{}
	maps.Copy(now, metadata.Settings)
	if metadata.Size == nil || json.Unmarshal([]byte(stored), &content) != nil ||
		slices.ContainsFunc(notionMigrationMediaSizeKeys, func(key string) bool { return content[key] != nil }) {
		return now
	}
	size := map[string]any{}
	metadata.Size.into(size)
	told.Keys = slices.AppendSeq(slices.Clone(told.Keys), maps.Keys(size))
	maps.Copy(now, size)
	return now
}

// resizeNotionMigrationFile gives the content of a file block a run made
// before the size its source tells now: in place of the one the run left it,
// or where it has none; one somebody changed in Leafen since keeps its own,
// and the block is told as theirs.
func resizeNotionMigrationFile(
	app core.App, migrationID, sourceID string, stored storedNotionBlock, metadata notionFileSourceMetadata, content map[string]any,
) (theirs bool, err error) {
	if metadata.Size == nil {
		return false, nil
	}
	sized := false
	for _, key := range notionMigrationMediaSizeKeys {
		_, has := content[key]
		sized = sized || has
	}
	if sized {
		left, err := notionMigrationLedgerState(app, migrationID, sourceID, "block")
		if err != nil {
			return false, err
		}
		document, err := loadNotionYgoDocument(app, stored.PageID, map[string]*notionYgoDocument{})
		if err != nil {
			return false, err
		}
		if untouched, err := notionMigrationBlockAsLeft(stored, document, left); err != nil || !untouched {
			return err == nil, err
		}
		for _, key := range notionMigrationMediaSizeKeys {
			delete(content, key)
		}
	}
	metadata.Size.into(content)
	return false, nil
}
