package app

import "math"

// An embed's size, which Notion's API doesn't give a connection, is in its
// Notion format as the reader (notion_migration_formats_reader.js) reads it:
//   - one the block API made keeps the box that API gives an embed —
//     block_width 400, block_height 320, and no word of the page's or the
//     column's width —, whose link Notion read or not;
//   - one page Markdown, an import or the editor made spans the column
//     (block_page_width), 320 high;
//   - one whose side handles were dragged keeps both block_full_width and
//     block_page_width ("dragged"): across the page, across the column, or
//     neither, at the block width the drag left (block_width) — one whose
//     link Notion read keeps both from the start, and its box is its width
//     (notion_migration_formats_media_linked.go);
//   - a frame's foot dragged keeps its height (block_height) alone, the box
//     or the column as it was.
//
// The move gives the embed the size Leafen keeps for each by one rule,
// notionMigrationMediaFormat.embedSize: the block API's box as Leafen's block
// API gives it (blockWidth, sizeNewNotionAPIEmbed), and what Leafen's own
// handles keep for a drag — the page's width (fullWidth), none for the
// column's, or the block's width (sizedWidth), with the frame's height —, a
// height other than the frame's own kept too. A block sized in Leafen since
// the run made it keeps its own. Without a reading an embed spans the
// column, as before.

// notionMigrationEmbedFrameHeight is an embed's frame's own height, its
// block_height where none was dragged, as Leafen's editor draws one with no
// height kept.
const notionMigrationEmbedFrameHeight = 320

// embedSize is the size an embed takes for its Notion format.
func (format notionMigrationMediaFormat) embedSize() notionBlockSize {
	size := notionBlockSize{}
	if oneOf(format.Align, "left", "center", "right") {
		size.Align = format.Align
	}
	switch {
	case format.Full:
		size.FullWidth = true
	case format.Page:
	case format.Dragged && format.Width > 16:
		size.SizedWidth = math.Min(math.Round(format.Width), maxGraphImagePixelSide)
	case !format.Dragged && format.Width > 16:
		size.BlockWidth = math.Min(math.Round(format.Width), maxGraphImagePixelSide)
	}
	// A drag keeps the frame's height as Leafen's handles do; else only one
	// other than the frame's own.
	height := math.Round(format.Height)
	if height >= minGraphBlockBoxHeight && height <= maxGraphBlockBoxHeight &&
		(format.Full || format.Dragged || height != notionMigrationEmbedFrameHeight) {
		size.Height = height
	}
	return size
}

// sizeNotionMigrationEmbed gives an embed's content the size its Notion
// format reads as, unless it has a size of its own already, and says whether
// the content changed.
func sizeNotionMigrationEmbed(content map[string]any, format notionMigrationMediaFormat) bool {
	if format.Type != graphBlockTypeEmbed {
		return false
	}
	for _, key := range notionMigrationMediaSizeKeys {
		if _, kept := content[key]; kept {
			return false
		}
	}
	before := len(content)
	format.embedSize().into(content)
	return len(content) != before
}
