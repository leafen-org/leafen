package app

import "math"

// A video or an embed whose link Notion read as the block was made — through
// its block API, which reads what a link is — keeps that in its Notion
// format, which Notion's API doesn't give a connection: its display source is
// the reader that drew it in the link's place (Notion's link reader for a
// picture or a sound, a document viewer for a PDF) where a block made from
// page Markdown keeps the link itself, and its width and height are the
// picture's, or the box a sound or a PDF was given. The formats reader
// (notion_migration_formats_reader.js) names such a block's link's kind —
// "picture", "sound" or "pdf" — and the move keeps on the block what the
// block API keeps on one whose link it reads (notion_block_link_read.go): the
// link's kind, the address it is for and a picture's size, an embed its box
// too. The editor draws it by them as it draws one the block API read (web
// videoLinkDrawnKind.ts). Without a reading, or for a block whose link Notion
// didn't read, the link alone decides how it is drawn, as before.

// notionMigrationLinkedTypes are the kinds the reader names, as the block
// keeps them.
var notionMigrationLinkedTypes = map[string]string{"picture": "image", "sound": "audio", "pdf": "pdf"}

// notionMigrationMediaLinked says whether a reading names the link's kind of
// a video or an embed.
func notionMigrationMediaLinked(format notionMigrationMediaFormat) bool {
	_, known := notionMigrationLinkedTypes[format.Linked]
	return known && (format.Type == graphBlockTypeVideo || format.Type == graphBlockTypeEmbed)
}

// linkNotionMigrationMedia keeps on a video's or an embed's content what its
// link is as its reading names it, unless the block has a size or a read of
// its own already — one someone gave it in Leafen since the run made it, or
// one this gave it — and says whether the content changed. A picture's size
// is its width and height, or its width and shape where its height isn't
// kept; one with neither isn't kept.
func linkNotionMigrationMedia(blockType string, content map[string]any, format notionMigrationMediaFormat) bool {
	if format.Type != blockType || !notionMigrationMediaLinked(format) {
		return false
	}
	address, _ := content["url"].(string)
	if _, file := content["fileId"]; file || !notionBlockLinkReadable(address) {
		return false
	}
	if _, read := content[notionBlockLinkedTypeKey]; read {
		return false
	}
	for _, key := range notionMigrationMediaSizeKeys {
		if _, kept := content[key]; kept {
			return false
		}
	}
	linked := notionMigrationLinkedTypes[format.Linked]
	if linked == "image" {
		width, height := math.Round(format.Width), math.Round(format.Height)
		if height <= 0 && format.Ratio > 0 {
			height = math.Round(format.Width * format.Ratio)
		}
		if width <= 0 || height <= 0 || width > maxGraphImagePixelSide || height > maxGraphImagePixelSide {
			return false
		}
		content["pixelWidth"], content["pixelHeight"] = int(width), int(height)
	}
	content[notionBlockLinkedTypeKey] = linked
	content[notionBlockLinkedURLKey] = address
	// An embed keeps its box: a picture's width, which its drawing takes
	// anyway, or the box a sound or a PDF was given, or the width its side
	// handles left it at, which its format keeps as it keeps the box (a read
	// link's format names the page's and the column's width either way); one
	// dragged across the page, what Leafen's handles keep for that
	// (notion_migration_formats_media_embed.go).
	if blockType == graphBlockTypeEmbed && format.Full {
		format.embedSize().into(content)
	} else if blockType == graphBlockTypeEmbed && format.Width > 16 {
		content["blockWidth"] = math.Min(math.Round(format.Width), maxGraphImagePixelSide)
	}
	return true
}
