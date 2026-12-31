package app

import (
	"net/url"
	"strings"
)

// A copy's links name its copies as its mentions do: a link to a copied
// sub-page, row or database — with a block's anchor too — becomes /p/ and
// the copy's ID, the anchor the copied block's, in the body and in a
// database's text cell alike; a link to a page outside the copied page
// keeps its address. The copy's link is a link in the app, whatever the
// original's form, so the public API reads every copied link relative —
// the page alone and at a block alike, written in its JSON (/ID) or its
// Markdown — where the original's Markdown link reads its app's full
// address, and its query is gone. Here a link naming, by an address of
// this server's — the
// app's /p/ID or the title before the ID, the API's /pages/ID,
// leafen://page/ID, whatever host before them — a page, a row page or a
// database the copy carries becomes the app's own link to the copy, /p/ and
// its ID, at the copied block (#block-ID) where its anchor names one, as a
// link the app or the API's JSON writes is kept (notionAppPageLink); so it
// reads as one of those does, relative (notionAPITextLink), and not as a
// Markdown link kept at the app's address, which reads with this server's
// address before it. Any other link stays as written. A copied page's
// mention names the copied block of its anchor the same way. The rule holds
// wherever a copy carries text: a body's text (remapPageDuplicationTextDelta),
// a database's cells, titles and descriptions and a template's cells
// (remapPageDuplicationSpans), a block's own rich text
// (rewritePageDuplicationReferences), a copied row page's body and a copied
// database's renamed mentions. The link's ID is read as the server reads a
// page link's (pageLinkPartKnown), what the copy carries telling what is
// here: whole first, so a template's database or row (starter-<32 hex>) is
// its own, then by the ID's digits.

// pageDuplicationLinkPart is the last part of a link's address on this
// server, "" for a link that names nothing here, and the block its anchor
// names.
func pageDuplicationLinkPart(link string) (string, string) {
	address := strings.TrimSpace(link)
	if len(address) > len("leafen://page/") && strings.EqualFold(address[:len("leafen://page/")], "leafen://page/") {
		_, fragment, _ := strings.Cut(address, "#")
		return linkedPagePart(address), mcpLinkedBlockID(fragment)
	}
	return mcpInternalPagePart(address)
}

// collectPageDuplicationLink adds what a link may name to the pages and
// blocks a copy maps: each ID its part may name as a page and as a
// database's block, and its anchor's block.
func collectPageDuplicationLink(link string, pageIDs, blockIDs map[string]struct{}) {
	part, blockID := pageDuplicationLinkPart(link)
	if part == "" {
		return
	}
	readings, _ := pageLinkPartReadings(part)
	for _, id := range readings {
		pageIDs[id] = struct{}{}
		blockIDs[id] = struct{}{}
	}
	if blockID != "" {
		blockIDs[blockID] = struct{}{}
	}
}

// pageDuplicationLinkCopy is a link pointed at the copies of what it names
// (pages: of pages and row pages; blocks: of blocks, a database by its
// block), or "" for one naming nothing the copy carries.
func pageDuplicationLinkCopy(link string, pages, blocks map[string]string) string {
	part, blockID := pageDuplicationLinkPart(link)
	// A link to a comment leads to the page it was left on, as its mention does.
	if part == "" || notionMarkdownCommentAnchor(link) != "" {
		return ""
	}
	pageID, err := pageLinkPartKnown(part, func(id string) (bool, error) { return pages[id] != "" || blocks[id] != "", nil })
	if err != nil || pageID == "" {
		return ""
	}
	target := pages[pageID]
	if target == "" {
		target = blocks[pageID]
	}
	if target == "" {
		return ""
	}
	address := pagePathPrefix + target
	if blockID == "" {
		return address
	}
	if copied := blocks[blockID]; copied != "" {
		return address + "#block-" + copied
	}
	// An anchor naming a block the copy doesn't carry stays as written.
	fragment := ""
	if parsed, err := url.Parse(strings.TrimSpace(link)); err == nil {
		fragment = parsed.Fragment
	}
	return address + "#" + fragment
}

// collectPageDuplicationTextTargets adds what a run of text names — its
// mention's page, database and anchor block, its link's page and anchor — to
// the IDs a copy maps: pages to its page and row copies, the rest to its
// block copies.
func collectPageDuplicationTextTargets(attributes map[string]any, pageIDs, blockIDs map[string]struct{}) {
	if id, ok := pageDuplicationString(attributes["pageId"]); ok {
		pageIDs[id] = struct{}{}
	}
	if id, ok := pageDuplicationString(attributes["databaseId"]); ok {
		blockIDs[id] = struct{}{}
	}
	if id, ok := pageDuplicationString(attributes["blockId"]); ok {
		blockIDs[id] = struct{}{}
	}
	if link, ok := pageDuplicationString(attributes["link"]); ok {
		collectPageDuplicationLink(link, pageIDs, blockIDs)
	}
}

// pageDuplicationTextCopyAttributes are the attributes of a run of text that
// change in the copy — a mention or a link naming what the copy carries,
// named by its copy — or nil when none does.
func pageDuplicationTextCopyAttributes(attributes map[string]any, pages, blocks map[string]string) map[string]any {
	changed := map[string]any{}
	anchor, _ := pageDuplicationString(attributes["blockId"])
	// A mention of a comment on the page copied leads to it still, on the page
	// it was left on: a copy carries no comments.
	_, comment := mentionedCommentID(anchor)
	if pageID, ok := pageDuplicationString(attributes["pageId"]); ok && pages[pageID] != "" && !comment {
		changed["pageId"] = pages[pageID]
		if blockID, ok := pageDuplicationString(attributes["blockId"]); ok && blocks[blockID] != "" {
			changed["blockId"] = blocks[blockID]
		}
	}
	if databaseID, ok := pageDuplicationString(attributes["databaseId"]); ok && blocks[databaseID] != "" {
		changed["databaseId"] = blocks[databaseID]
	}
	if link, ok := pageDuplicationString(attributes["link"]); ok {
		if copied := pageDuplicationLinkCopy(link, pages, blocks); copied != "" {
			changed["link"] = copied
		}
	}
	if len(changed) == 0 {
		return nil
	}
	return changed
}

// collectPageDuplicationSpanTargets and pageDuplicationSpanCopy are the
// same rule for text kept as spans (a cell, a title, a description).
func collectPageDuplicationSpanTargets(spans []graphTextSpan, pageIDs, blockIDs map[string]struct{}) {
	for _, span := range spans {
		collectPageDuplicationTextTargets(map[string]any{
			"pageId": span.PageID, "databaseId": span.DatabaseID, "blockId": span.BlockID, "link": span.Link,
		}, pageIDs, blockIDs)
	}
}

func pageDuplicationSpanCopy(spans []graphTextSpan, pages, blocks map[string]string) {
	for index := range spans {
		span := &spans[index]
		changed := pageDuplicationTextCopyAttributes(map[string]any{
			"pageId": span.PageID, "databaseId": span.DatabaseID, "blockId": span.BlockID, "link": span.Link,
		}, pages, blocks)
		if value, ok := changed["pageId"].(string); ok {
			span.PageID = value
		}
		if value, ok := changed["blockId"].(string); ok {
			span.BlockID = value
		}
		if value, ok := changed["databaseId"].(string); ok {
			span.DatabaseID = value
		}
		if value, ok := changed["link"].(string); ok {
			span.Link = value
		}
	}
}
