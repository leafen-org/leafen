package app

import (
	"net/url"
	"strings"
)

// notionMarkdownPageLinkTarget is the app's link that a path in a page
// Markdown write names, or "" for a path that names no page: Notion's
// address of a page in its app (/ID, /Title-ID, /p/ID, /name/ID), kept at
// the app's address as Notion's write keeps it (notionMarkdownAppAddress),
// or the app's own (/p/ID, or for the MCP, /pages/ID, as it names a page)
// by an ID a page could have (notionMarkdownOwnPageRef), kept as the app's
// link to that page. The app's own anchor (#block-ID) names its block there
// too, not the page itself (appAnchorBlockID); any other is left off, as
// Notion's write leaves it (seen 2026-11-11). A path in the app's form with
// no page's ID in it ("/p/abc#x", "/pages/abc") is the path as written, as
// Notion's write keeps a path of its app that names no page. The public
// API's Markdown reads /pages/ID as /p/ID, which reads back as the server's
// address of the page (notionAPITextLink). The app's own address of a page
// here, leafen://page/ID, is its path in the app (/p/ID), its anchor kept, as
// the app's paste reads it (markdownPasteSyntax.ts) and Notion's Markdown
// reads its app's own address of a page (seen 2026-11-23, "v2":
// "[a](notion://www.notion.so/ID#block)" links
// https://app.notion.com/p/ID#block).
func notionMarkdownPageLinkTarget(raw string, mcp bool) string {
	address, parsed, inApp := notionMarkdownAppPath(raw, mcp)
	if !inApp {
		return ""
	}
	if kept, named := notionMarkdownAppAddress(address); named {
		return kept
	}
	own := notionMarkdownPageLinkID(address)
	if own == "" || !notionMarkdownOwnPageRef(own) {
		return ""
	}
	page := pagePathPrefix + own
	if pageID, _, named := notionAddressPageIDs("/"+own, "", false); named {
		page = notionAppPageLink(pageID, "")
	}
	return page + notionMarkdownOwnAnchor(parsed.Fragment, own)
}

// notionMarkdownAppPath is a relative address as a path in the app, the
// app's own address of a page (leafen://page/ID) its path (/p/ID), and the
// path parsed; false for any other. /pages/ID is the root's (pagesLinkAtRoot)
// but in the MCP's Markdown, which names a page here by it.
func notionMarkdownAppPath(raw string, mcp bool) (string, *url.URL, bool) {
	address := strings.TrimSpace(raw)
	if rest, own := leafenPageSchemeRest(address); own {
		address = pagePathPrefix + rest
	}
	if !mcp {
		address = pagesLinkAtRoot(address)
	}
	parsed, err := url.Parse(address)
	if err != nil || !strings.HasPrefix(address, "/") || strings.HasPrefix(address, "//") {
		return "", nil, false
	}
	return address, parsed, true
}

// notionMarkdownOwnAnchor is the app's anchor, #block- and the block's ID,
// for the block a path's fragment names by Notion's ID (#ID) or the app's
// (#block-ID); "" for none, or for the page itself.
func notionMarkdownOwnAnchor(fragment, pageID string) string {
	if notionAddressBlockPattern.MatchString(fragment) && !sameAddressID(fragment, pageID) {
		return "#block-" + notionLinkedID(fragment)
	}
	if block := appAnchorBlockID(fragment, pageID); block != "" {
		return "#block-" + block
	}
	return ""
}

// wholePageLink is the app's link, /p/ and the ID with the block its anchor
// names (notionMarkdownOwnAnchor), that a path in the app names by its last
// part (/ID, /p/ID, the MCP's /pages/ID) where the part ends in a UUID's 32
// hexadecimal digits after more and a page or a database here has it whole
// (pageLinkPartWhole), as every page link here is read: one of this
// server's own IDs ends so (starter-<32 hex>, a template's database and
// rows). false for any other path, for a site that knows nothing (Known)
// and where the look fails, read as Notion's Markdown reads it — by its
// digits, a title's slug before them left off (notionMarkdownAppAddress).
func (site *notionMarkdownSitePages) wholePageLink(raw string, mcp bool) (string, bool) {
	if site == nil || site.Known == nil {
		return "", false
	}
	_, parsed, inApp := notionMarkdownAppPath(raw, mcp)
	if !inApp {
		return "", false
	}
	parts := strings.Split(strings.TrimPrefix(strings.TrimRight(parsed.Path, "/"), "/"), "/")
	if len(parts) == 2 && (parts[0] == "p" || mcp && parts[0] == "pages" && !pagesWord(parts[1])) {
		parts = parts[1:]
	}
	if len(parts) != 1 || !workspaceImportReferenceIDPattern.MatchString(parts[0]) {
		return "", false
	}
	if whole, err := pageLinkPartWhole(parts[0], site.Known); err != nil || !whole {
		return "", false
	}
	return pagePathPrefix + parts[0] + notionMarkdownOwnAnchor(parsed.Fragment, parts[0]), true
}

// pageLinkTarget is a path's link as notionMarkdownPageLinkTarget reads it,
// one naming a page or a database here whole its link (wholePageLink).
func (site *notionMarkdownSitePages) pageLinkTarget(raw string, mcp bool) string {
	if whole, named := site.wholePageLink(raw, mcp); named {
		return whole
	}
	return notionMarkdownPageLinkTarget(raw, mcp)
}

// notionMarkdownReadLinkTarget is an address as Notion's Markdown links it, a
// [text](address) link's or a link preview's source, the site its writer's
// (nil for none): a path naming a page or a database here whole as its link
// (wholePageLink); one of Notion's naming a page by its ID as a write keeps
// it (notionMarkdownWrittenAddress); for the MCP (InternalIDs), one of the
// forms it names a page by too (notionMarkdownPageLinkTarget).
func notionMarkdownReadLinkTarget(raw string, site *notionMarkdownSitePages) string {
	mcp := site != nil && site.InternalIDs
	if whole, named := site.wholePageLink(raw, mcp); named {
		return whole
	}
	if kept, named := notionMarkdownWrittenAddress(raw); named {
		return kept
	}
	if target := workspaceImportLinkTarget(raw); target != "" {
		return target
	}
	if target := notionMarkdownPageLinkTarget(raw, mcp); target != "" {
		return target
	}
	return notionMarkdownSchemelessLinkTarget(raw)
}

// leafenPageSchemeRest is what follows leafen://page/, in any case, in the
// app's own address of a page (the page's ID and any anchor); false for any
// other address.
func leafenPageSchemeRest(address string) (string, bool) {
	const scheme = "leafen://page/"
	if len(address) <= len(scheme) || !strings.EqualFold(address[:len(scheme)], scheme) {
		return "", false
	}
	return address[len(scheme):], true
}
