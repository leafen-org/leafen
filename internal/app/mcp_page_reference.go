package app

import (
	"context"
	"net/url"
	"regexp"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Every MCP argument that names a page, a database, a data source or a view
// reads it here, one way for all of them: its ID, with its dashes or
// without them, the public API's ID of it, its address here, or one of
// Notion's addresses of it (mcpReferenceID, mcpLocalID) — written as fetch
// writes it too, inside {{ }} (mcpAddressUnwrapped).

// mcpAddressUnwrapped is an address without the {{ }} fetch writes around
// one in its text — <database url="{{…}}">, <data-source url=
// "{{collection://…}}">, <view url="{{view://…}}">, a dashboard widget's
// viewUrl — which every reader takes as the address inside, as an agent
// hands back what fetch wrote (2026-12-07: fetch, the data source queries
// and notion-create-view refused all three as written).
func mcpAddressUnwrapped(raw string) string {
	raw = strings.TrimSpace(raw)
	if inner, opened := strings.CutPrefix(raw, "{{"); opened {
		if inner, closed := strings.CutSuffix(inner, "}}"); closed {
			return strings.TrimSpace(inner)
		}
	}
	return raw
}

// mcpReferenceID reads the ID a reference names, as written: an ID; a
// /pages/ link as fetch and Markdown write one; a page's web address here,
// /p/ID or /p/Title-ID as the public API names a page (notionPageObjectURL),
// from any origin; or one of Notion's own (notion.so, app.notion.com, a
// notion.site: /ID, /Title-ID, /workspace/Title-ID, /p/ID), as Notion's
// tools read a page's address (seen 2026-11-22: notion-search's page_url
// took https://www.notion.so/Title-ID, https://app.notion.com/p/ID and the
// ID with or without its dashes alike). collection://, view:// and
// database:// URLs stay as they are.
func mcpReferenceID(raw string) string {
	part, slugged := mcpReferencePart(raw)
	if slugged {
		return mcpSlugAddressID(part)
	}
	return part
}

// mcpReferencePart is what mcpReferenceID reads before it takes a slugged
// address's title off, and whether it may (mcpSlugAddressID): an ID alone
// or after /p/ or /pages/ may be Title-ID.
func mcpReferencePart(raw string) (string, bool) {
	raw = mcpAddressUnwrapped(raw)
	if strings.Contains(raw, "://") && !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		return raw, false
	}
	// A template's older address is its database's page with the template
	// open; it names the template (mcpPageAddress).
	if _, query, found := strings.Cut(raw, "?"); found {
		if values, err := url.ParseQuery(query); err == nil && values.Get(mcpTemplateAddressParam) != "" {
			return values.Get(mcpTemplateAddressParam), false
		}
	}
	for _, prefix := range []string{mcpPageURLPrefix, pagePathPrefix} {
		// After /pages/, a word of the pages names no page (pagesWord).
		if at := strings.LastIndex(raw, prefix); at >= 0 && (prefix == pagePathPrefix || !pagesWord(raw[at+len(prefix):])) {
			id := raw[at+len(prefix):]
			if end := strings.IndexAny(id, "?#"); end >= 0 {
				id = id[:end]
			}
			return strings.TrimRight(id, "/"), true
		}
	}
	if parsed, err := url.Parse(raw); err == nil && notionWebAddress(parsed) {
		if pageID, _, named := notionAddressPageIDs(strings.TrimRight(parsed.Path, "/"), "", true); named {
			return pageID, false
		}
	}
	return raw, true
}

// mcpSlugAddressPattern is an address's last part that names a page after
// its title: Title-, then its ID's 32 hexadecimal digits.
var mcpSlugAddressPattern = regexp.MustCompile(`^.+-([0-9a-fA-F]{32})$`)

// mcpSlugAddressID is the ID an address's last part names: after its
// title, Title-ID; as written, any other.
func mcpSlugAddressID(part string) string {
	if match := mcpSlugAddressPattern.FindStringSubmatch(part); match != nil {
		return match[1]
	}
	return part
}

// mcpLocalID reads an ID as mcpReferenceID does, and an ID the public API
// gave — a page's, a database page's, a data source's or a database's UUID,
// with or without dashes — as the MCP tools name the same object, as
// Notion's hosted MCP takes its API's IDs (2026-11-03 audit: they were
// refused as "this account can't open it"). A database's, data source's or
// view's own ID written without its dashes names it too: fetch writes a database's
// address so, /p/ and 32 hexadecimal digits (notionMentionURL), and fetch,
// create-view and the rest refused the addresses fetch gave as "can't open
// it" (2026-11-13). Any other ID stays as it is.
func mcpLocalID(app core.App, raw string) string {
	if own, ok := mcpOwnSlugShapedID(app, raw); ok {
		return own
	}
	id := mcpReferenceID(raw)
	// A collection:// URL may carry a data source's API ID.
	if dataSourceID, ok := parseMCPDataSourceURL(id); ok {
		if identity, err := resolveNotionObjectIdentity(app, notionObjectIdentityDataSource, dataSourceID); err == nil {
			return mcpDataSourceURLPrefix + identity.InternalID
		}
		if dashed, ok := normalizeNotionUUIDRequest(dataSourceID); ok && dashed != dataSourceID {
			// dropped read: reads an id only; unread, it goes on as written and what reads it answers for itself
			if _, err := loadMCPDataSourceLocationToRead(app, dashed); err == nil {
				return mcpDataSourceURLPrefix + dashed
			}
		}
		return id
	}
	// A view's address, as fetch writes it too, by its own ID (mcp_view_reference.go).
	if viewID, viewed := mcpViewAddress(id); viewed {
		return mcpViewURLPrefix + mcpLocalViewID(app, viewID)
	}
	dashed, ok := normalizeNotionUUIDRequest(id)
	if !ok {
		return id
	}
	if pageID, err := resolveNotionPageRecordID(app, id); err == nil {
		return pageID
	}
	if identity, err := resolveNotionObjectIdentity(app, notionObjectIdentityRowPage, id); err == nil {
		return identity.InternalID
	}
	if identity, err := resolveNotionObjectIdentity(app, notionObjectIdentityDataSource, id); err == nil {
		return mcpDataSourceURLPrefix + identity.InternalID
	}
	if identity, err := resolveNotionObjectIdentity(app, notionObjectIdentityDatabase, id); err == nil {
		return identity.InternalID
	}
	if dashed != id {
		if mcpDatabaseContainerExistsToRead(app, dashed) {
			return dashed
		}
		// dropped read: reads an id only; unread, it goes on as written and what reads it answers for itself
		if _, err := loadMCPDataSourceLocationToRead(app, dashed); err == nil {
			return mcpDataSourceURLPrefix + dashed
		}
		if _, err := loadMCPViewLocationToRead(app, dashed); err == nil {
			return dashed
		}
	}
	return id
}

// mcpServiceAddress reads an address a tool was given as one of a mounted
// service's beside the documents — by any origin, or by its path alone —
// while the service answers: one of the service's links (Service.Links,
// service_agent_links.go), with the call of the tool that reads it, or any
// other address under its path, for a service with tools of its own. A
// page's address is never one: the documents keep no route under a path
// kept for services (servicePrefixes).
func mcpServiceAddress(ctx context.Context, written string) (Service, serviceLinkFound, bool) {
	address, err := url.Parse(mcpAddressUnwrapped(written))
	if err != nil || !keptForService(address.Path) || address.Scheme != "" && address.Scheme != "http" && address.Scheme != "https" {
		return Service{}, serviceLinkFound{}, false
	}
	if found, ok := serviceLinkMatch(address); ok && serviceAnswers(ctx, found.service) {
		return found.service, found, true
	}
	service, mounted := serviceOfRoute(address.Path)
	if !mounted || len(service.ToolGroups) == 0 || !serviceAnswers(ctx, service) {
		return Service{}, serviceLinkFound{}, false
	}
	return service, serviceLinkFound{}, true
}
