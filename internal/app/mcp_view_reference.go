package app

import (
	"net/url"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Every MCP argument that names a view reads it here, one way for all of
// them, in every form Leafen gives a view's address: view://ID, as fetch,
// notion-create-view and notion-update-view answer; {{view://ID}}, as
// fetch's database text and a dashboard's widgets write it; the view's ID,
// as the tools' answers give it, with its dashes or without them, or the
// public API's ID of it (loadMCPViewLocationWhere); and a page's address
// with ?v=ID, as the screen's links name the view they open and Notion's
// addresses do. Each tool read some of them its own way, so a view one tool
// gave was "gone" or not a view to another (2026-12-07: notion-update-view
// took a view's address only once its front was cut off).

// mcpViewForms names the forms a view is named in, for a refusal of any other.
const mcpViewForms = "view://ID or {{view://ID}} as notion-fetch writes it, the view's ID, or a page's address with ?v=ID"

// mcpViewReference reads the view ID an argument names, as written; false
// for one in no form a view is named in.
func mcpViewReference(raw string) (string, bool) {
	raw = mcpAddressUnwrapped(raw)
	if id, addressed := strings.CutPrefix(raw, mcpViewURLPrefix); addressed {
		raw = strings.TrimSpace(id)
	} else if parsed, err := url.Parse(raw); err == nil && parsed.Query().Get("v") != "" {
		raw = strings.TrimSpace(parsed.Query().Get("v"))
	}
	return raw, raw != "" && len(raw) <= maxGraphBlockIdentifierLength && !strings.ContainsAny(raw, "/?#{}")
}

// mcpViewAddress reads a view's address, view://ID or {{view://ID}}, for a
// tool that takes any kind of address (mcpLocalID); false for anything else.
func mcpViewAddress(raw string) (string, bool) {
	if !strings.HasPrefix(mcpAddressUnwrapped(raw), mcpViewURLPrefix) {
		return "", false
	}
	id, ok := mcpViewReference(raw)
	return id, ok
}

// mcpLocalViewID is a view's own ID for one written without its dashes; any
// other stays as written, the public API's ID read where the view is loaded.
func mcpLocalViewID(app core.App, id string) string {
	if dashed, ok := normalizeNotionUUIDRequest(id); ok && dashed != id {
		// dropped read: reads an id only; unread, it goes on as written and the view's load answers for it
		if _, err := loadMCPViewLocationToRead(app, dashed); err == nil {
			return dashed
		}
	}
	return id
}

// mcpViewID is the view an argument named field names, by the ID its load
// reads; one in no form a view is named in is refused naming the forms.
func mcpViewID(app core.App, field, raw string) (string, error) {
	id, ok := mcpViewReference(raw)
	if !ok {
		return "", mcpInvalid("%s names a view as %s", field, mcpViewForms)
	}
	return mcpLocalViewID(app, id), nil
}

// mcpBareViewID is the view a bare ID names, for fetch, which takes any kind
// of ID: false where no view has it.
func mcpBareViewID(app core.App, id string) (string, bool) {
	if strings.Contains(id, "://") || strings.ContainsAny(id, "/?#{}") {
		return "", false
	}
	local := mcpLocalViewID(app, id)
	_, err := loadMCPViewLocationToRead(app, local) // dropped read: reads an id only; unread, fetch reads it as anything else
	return local, err == nil
}
