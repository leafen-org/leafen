package app

import (
	"database/sql"
	"encoding/json"
	"errors"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a block shows that the editor reads once from where it points and
// keeps on it — a bookmark's page, its name, description, icon, picture and
// site (bookmarkMetadata.ts), a picture's pixel size (MediaBlockContent.tsx),
// a streamed video's shape (streamedVideoShape.ts) and the Maps page a Google
// Maps short link leads to (useGoogleMapsShortLink.ts) — is kept by the
// first person who may edit the page to show the block, often only by
// opening it: a block a Notion move brought, one made through the
// Notion-compatible API or MCP, one kept before the editor read these. That
// is no one's edit of the page, as opening a page is none
// (2026-12-01: an outside tester's moved pages read as edited just now when
// only opened). A change keeping nothing else (graphChangeOnlyFillsBlocks) is
// Leafen's own upkeep: the page's last edited time and editor stay, the
// workspace's updates list no edit, no app hears of it, and the page's history
// keeps it as Leafen's version (contentGraphMutationHooks.LeafenOwn).

// graphBlockFillKeys are, by block type, the content keys such a read keeps.
var graphBlockFillKeys = map[string]map[string]bool{
	graphBlockTypeBookmark: {"title": true, "description": true, "iconUrl": true, "imageUrl": true, "provider": true, "metadataUrl": true},
	graphBlockTypeImage:    {"pixelWidth": true, "pixelHeight": true},
	graphBlockTypeVideo:    {"videoWidth": true, "videoHeight": true, "metadataUrl": true},
	graphBlockTypeEmbed:    {"mapUrl": true, "metadataUrl": true},
}

// graphChangeOnlyFillsBlocks reports whether a change only keeps on blocks
// already on the page what the editor read for them: each operation a
// block's upsert in its place, changing no content key but those its type
// reads, with no text, title or page change beside it.
func graphChangeOnlyFillsBlocks(app core.App, pageID string, input graphMutationInput, words, typing []byte, lifted map[string]graphLiftedText) (bool, error) {
	if len(input.Operations) == 0 || len(words) > 0 || len(typing) > 0 || len(lifted) > 0 || input.PageTitle != nil ||
		len(input.TextUpdates) > 0 || input.PageKind != nil || input.ReplacesPage != nil || len(input.RowTemplates) > 0 || len(input.InTurn) > 0 {
		return false, nil
	}
	for _, operation := range input.Operations {
		block := operation.Block
		if operation.Kind != graphOperationKindUpsertBlock || block == nil || block.AfterID != nil || block.RestorePageConversion {
			return false, nil
		}
		keys := graphBlockFillKeys[block.Type]
		if keys == nil {
			return false, nil
		}
		stored := struct {
			ParentID string `db:"parent_id"`
			Position string `db:"position"`
			Type     string `db:"type"`
			Content  string `db:"content"`
		}{}
		err := app.DB().NewQuery(`
			SELECT COALESCE([[parent_id]],'') AS [[parent_id]],[[position]],[[type]],[[content]] FROM {{leafen_blocks}}
			WHERE [[id]]={:id} AND [[page_id]]={:pageId}
		`).Bind(dbx.Params{"id": block.ID, "pageId": pageID}).One(&stored)
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		parent := ""
		if block.ParentID != nil {
			parent = *block.ParentID
		}
		if stored.Type != block.Type || stored.ParentID != parent || stored.Position != block.Position {
			return false, nil
		}
		// What the change writes is what differs from what its writer saw
		// (resolveGraphBlockContentUpdates), else from what is stored.
		base := []byte(block.BaseContent)
		if len(base) == 0 {
			base = []byte(stored.Content)
		}
		before, after := map[string]any{}, map[string]any{}
		if json.Unmarshal(base, &before) != nil || json.Unmarshal(block.Content, &after) != nil {
			return false, nil
		}
		for _, side := range []map[string]any{before, after} {
			for key := range side {
				if !keys[key] && !graphViewValuesEqual(graphViewMergeValue(before, key), graphViewMergeValue(after, key)) {
					return false, nil
				}
			}
		}
	}
	return true, nil
}
