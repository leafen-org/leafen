package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"math"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// How a picture, video or PDF stands in Notion, which Notion's API doesn't
// give a connection: the reader (notion_migration_formats_reader.js) reads
// each one's block format — its block's width (block_width), its height, a
// picture's shape (block_aspect_ratio), whether it spans the page or the
// column (block_full_width, block_page_width) and its alignment
// (block_alignment) — and the move gives the block the size Leafen keeps
// for it (notionBlockSize) by one rule, notionMigrationMediaFormat.size: as
// the run makes the block or its empty place takes its file, when the
// reading came first, else when the run matches the reading. Without a
// reading each takes the size an upload in Leafen's editor takes, as before.
// What the reading didn't size isn't listed among what the run left at
// Leafen's defaults (notion_migration_formats_left.go): the file still comes
// whole, at an upload's size.

// notionMigrationMediaFormat is a picture's, video's, PDF's or embed's
// format as the reader reads it, by its Notion block's id, a video's or an
// embed's link's kind where Notion read it (Linked,
// notion_migration_formats_media_linked.go) and whether an embed's side
// handles were dragged (Dragged, notion_migration_formats_media_embed.go).
type notionMigrationMediaFormat struct {
	Type    string  `json:"type"`
	Width   float64 `json:"width,omitempty"`
	Height  float64 `json:"height,omitempty"`
	Ratio   float64 `json:"ratio,omitempty"`
	Full    bool    `json:"full,omitempty"`
	Page    bool    `json:"page,omitempty"`
	Align   string  `json:"align,omitempty"`
	Linked  string  `json:"linked,omitempty"`
	Dragged bool    `json:"dragged,omitempty"`
}

// The box Notion's editor gives a video or a PDF put in the page, and a PDF's
// height in it, which Leafen's editor gives one too.
const (
	notionEditorMediaBox  = 708
	notionEditorPDFHeight = 320
)

func notionMigrationMediaFramed(blockType string) bool {
	return blockType == graphBlockTypeImage || blockType == graphBlockTypeVideo || blockType == graphBlockTypePDF
}

// size is the size a block of blockType takes for its Notion format, as
// Notion draws it (seen 2026-12-03 at 1440, dpr 1, in two tabs):
//   - no width and spanning nothing, as Notion's API makes one, uploaded or
//     linked: the size an upload the block API makes takes
//     (newNotionAPIBlockSize) — a picture at its own size at the column's
//     start (320, 600; one of 1600 as wide as the column, 704), a video
//     across the column, a PDF's pages 500 high;
//   - the box Notion's editor gives one put in the page: none of its own, as
//     Leafen's editor draws one so — a picture's block 16px narrower than the
//     picture (320 → 304, drawn 288 in the middle), a video's and a PDF's 708,
//     the PDF 320 high;
//   - one spanning the column (block_page_width, as a picture wider than the
//     column put in the page, 1600 → 704): a picture across it, a video or a
//     PDF across it too; across the page (block_full_width): full width;
//   - any other width, as its side handles left it, made through the API or
//     not (600 dragged to 240, drawn 224 in the middle): that block width
//     (sizedWidth), a PDF its height too;
//
// and its alignment where one was chosen — a picture at its own size set to
// the right still stands at the column's start, as Leafen draws one.
func (format notionMigrationMediaFormat) size(blockType string) notionBlockSize {
	size := notionBlockSize{}
	if oneOf(format.Align, "left", "center", "right") {
		size.Align = format.Align
	}
	switch {
	case format.Full:
		size.FullWidth = true
	case format.Page && blockType == graphBlockTypeImage:
		size.Width = 100
	case format.Page:
		size.ColumnWide = true
	case format.Width > 16:
		if !format.editorBox(blockType) {
			size.SizedWidth = math.Min(format.Width, maxGraphImagePixelSide)
		}
	default:
		return newNotionAPIBlockSize(blockType, size, true)
	}
	if blockType == graphBlockTypePDF && format.Height != notionEditorPDFHeight &&
		format.Height >= minGraphBlockBoxHeight && format.Height <= maxGraphBlockBoxHeight {
		size.Height = format.Height
	}
	return size
}

// editorBox says whether a width is the one Notion's editor gave a block put
// in the page: a video's or a PDF's 708, a picture's 16px less than the
// picture, which its height and shape give.
func (format notionMigrationMediaFormat) editorBox(blockType string) bool {
	if blockType != graphBlockTypeImage {
		return format.Width == notionEditorMediaBox
	}
	return format.Height > 0 && format.Ratio > 0 && math.Abs(format.Height/format.Ratio-16-format.Width) < 1
}

// notionMigrationMediaSizeKeys are a block content's size keys
// (notionBlockSize): one holding any keeps the size it has.
var notionMigrationMediaSizeKeys = []string{"width", "sizedWidth", "fullWidth", "height", "align", "naturalSize", "columnWide", "blockWidth"}

// sizeNotionMigrationMedia gives a block's content the size its Notion format
// reads as, unless it has a size of its own already — one someone gave it in
// Leafen since the run made it, or one this rule gave it —, and says
// whether the content changed.
func sizeNotionMigrationMedia(blockType string, content map[string]any, format notionMigrationMediaFormat) bool {
	if format.Linked != "" {
		return linkNotionMigrationMedia(blockType, content, format)
	}
	if blockType == graphBlockTypeEmbed {
		return sizeNotionMigrationEmbed(content, format)
	}
	if format.Type != blockType || !notionMigrationMediaFramed(blockType) {
		return false
	}
	for _, key := range notionMigrationMediaSizeKeys {
		if _, kept := content[key]; kept {
			return false
		}
	}
	before := len(content)
	format.size(blockType).into(content)
	return len(content) != before
}

// keepNotionMigrationMediaFormats keeps a reading's pictures, videos, PDFs
// and embeds by their Notion ids, every one: a reading holding more than
// Leafen takes is refused whole, saying so (notionMigrationFormatsRefusal),
// never kept in part as though it were all.
func keepNotionMigrationMediaFormats(app core.App, migrationID, workspaceID string, media map[string]notionMigrationMediaFormat) (int, error) {
	kept := 0
	for id, format := range media {
		if !notionMigrationMediaFramed(format.Type) && format.Type != graphBlockTypeEmbed {
			continue
		}
		if err := storeNotionMigrationFormat(app, migrationID, workspaceID, "media", canonicalNotionID(id), format); err != nil {
			return kept, err
		}
		kept++
	}
	return kept, nil
}

// notionMigrationMediaContent is the content of a picture, video, PDF or
// embed of a file the run makes, or whose empty place takes its file, with
// the size its reading says, when one came.
func notionMigrationMediaContent(app core.App, migrationID, sourceID, blockType string, content json.RawMessage) (json.RawMessage, error) {
	if migrationID == "" || !notionMigrationMediaFramed(blockType) && blockType != graphBlockTypeEmbed {
		return content, nil
	}
	var value string
	err := app.DB().NewQuery(`SELECT [[value]] FROM {{leafen_notion_migration_formats}}
		WHERE [[migration_id]]={:id} AND [[kind]]='media' AND [[notion_id]]={:notionId}`).
		Bind(dbx.Params{"id": migrationID, "notionId": canonicalNotionID(sourceID)}).Row(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return content, nil
	}
	if err != nil {
		return nil, err
	}
	format, fields := notionMigrationMediaFormat{}, map[string]any{}
	if json.Unmarshal([]byte(value), &format) != nil || json.Unmarshal(content, &fields) != nil ||
		!sizeNotionMigrationMedia(blockType, fields, format) {
		return content, nil
	}
	return json.Marshal(fields)
}

// media gives a block the run made before the reading came the size its
// Notion format reads as. An empty place takes it with its file
// (notionMigrationMediaContent).
func (matcher *notionMigrationFormatsMatcher) media(notionID string, format notionMigrationMediaFormat) error {
	blockID, err := matcher.mapped(notionID, "block")
	if err != nil || blockID == "" {
		return err
	}
	stored, found, err := loadStoredNotionBlock(matcher.app, blockID)
	if err != nil || !found || emptyFileBlockContent(stored.Content) {
		return err
	}
	content := map[string]any{}
	if json.Unmarshal([]byte(stored.Content), &content) != nil || !sizeNotionMigrationMedia(stored.Type, content, format) {
		return nil
	}
	encoded, err := json.Marshal(content)
	if err != nil {
		return err
	}
	return ignoreNotionMigrationFormatConflict(
		writeNotionMigrationBlock(matcher.app, matcher.job, matcher.payload, stored, stored.Type, encoded, matcher.batches))
}
