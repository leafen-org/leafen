package app

import (
	"encoding/json"
	"errors"
	"strings"
)

// stageNotionLinkBlock stages a bookmark or link preview with its content, or
// gives why it is left out of an ordinary page. A link preview stays a link
// preview; a block without a usable URL is left out, as other unsupported
// blocks are, and fails a blueprint: a link preview Notion gives with no
// link at all (a preview of what the reader can't see) as a block whose
// content Notion doesn't give, any other as one that couldn't be read.
func stageNotionLinkBlock(
	parentSourceID, parentKind string,
	blueprint bool,
	position int,
	block notionProviderObject,
) (stagedNotionSource, string, error) {
	content := map[string]any{}
	if block.Type == graphBlockTypeLinkPreview {
		content["url"] = strings.TrimSpace(block.LinkPreview.URL)
	} else {
		content["url"] = strings.TrimSpace(block.Bookmark.URL)
		captionSource, err := notionProviderRichTextSourceText(block.Bookmark.Caption, blueprint)
		if err != nil {
			return stagedNotionSource{}, "", err
		}
		caption, err := notionSourceTextGraphSpans(captionSource)
		if err != nil {
			return stagedNotionSource{}, "", err
		}
		if len(caption) > 0 {
			content["caption"] = caption
		}
	}
	// A bundle's bookmark never given its address stays the empty one it is.
	if content["url"] == "" && block.Type == graphBlockTypeBookmark && block.Kept != nil {
		delete(content, "url")
	} else if url := content["url"].(string); !validGraphExternalFileURL(url) {
		if blueprint {
			return stagedNotionSource{}, "", errors.New(errorCodeNotionImportProviderFailed)
		}
		if url == "" && block.Type == graphBlockTypeLinkPreview {
			return stagedNotionSource{}, notionImportIssueBlockNotGiven, nil
		}
		return stagedNotionSource{}, notionImportIssueInvalidBlock, nil
	}
	encoded, err := json.Marshal(content)
	if err != nil {
		return stagedNotionSource{}, "", err
	}
	return stagedNotionSource{
		SourceID: block.ID, Kind: block.Type, ParentSourceID: parentSourceID,
		ParentKind: parentKind, Position: position, Text: string(encoded), Blueprint: blueprint,
	}, "", nil
}
