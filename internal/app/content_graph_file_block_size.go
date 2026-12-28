package app

import "strings"

// graphFileBlockSizes is which of its size keys a file block keeps, by its
// type and the file it holds: a width (width, sizedWidth, fullWidth) and an
// alignment for visual media, a height for a PDF or an embed, its own size
// (naturalSize, and withinOwnSize in the width another picture left) for a
// picture, its column (columnWide) for a video or a PDF,
// and the px box the block API gives an embed (blockWidth), none an HTML
// file's, which spans its column as an HTML block. The content graph refuses
// a width or height a block doesn't keep and leaves out the other keys, as
// the block API, which gives them (notionBlockSize), does.
type graphFileBlockSizes struct {
	Width, Height, Natural, Column, Box bool
}

func graphFileBlockSizesOf(blockType, contentType string) graphFileBlockSizes {
	mime := strings.ToLower(strings.SplitN(contentType, ";", 2)[0])
	return graphFileBlockSizes{
		Width: blockType == graphBlockTypeImage || blockType == graphBlockTypeVideo || blockType == graphBlockTypePDF ||
			blockType == graphBlockTypeEmbed || blockType == graphBlockTypeFile &&
			(strings.HasPrefix(mime, "image/") || strings.HasPrefix(mime, "video/") || mime == "application/pdf" || mime == "text/html"),
		Height:  blockType == graphBlockTypePDF || blockType == graphBlockTypeEmbed,
		Natural: blockType == graphBlockTypeImage,
		Column:  blockType == graphBlockTypeVideo || blockType == graphBlockTypePDF,
		Box:     blockType == graphBlockTypeEmbed && mime != "text/html",
	}
}
