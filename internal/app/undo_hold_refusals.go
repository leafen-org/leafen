package app

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// What is refused about a page a held way back holds (undo_holds.go) says so,
// whichever road refused it and in whatever words: why, what is kept safe and
// what frees it (pageBusyMessage). Any other hold lasts a moment, and a road
// that words its refusal its own way gets past it by the same request a
// little later; this one lasts a day and more, and told "a page can't be
// created here", "this account can't change it" or "another change was being
// saved; try again", a person looked for a permission they have, and an
// agent tried again and again. The one question is heldBackAt: is what was
// asked for — a page, a database item, a data source, a database, its block
// or a view — on a page held so, that this person may open? It is asked of a
// request that failed alone, and costs one look where none is held.
//
// A road that finds no part of the database, as the parts of one being taken
// back stand on both pages, says the same.

// heldBackPage is a page a held way back holds, and the hold.
type heldBackPage struct{ pageID, busy string }

// heldBackAt is the page a held way back holds that the object id names is
// on, and the hold, told to whoever may open that page; "" for none.
func heldBackAt(app core.App, principalID, id string) (pageID, busy string) {
	for _, held := range heldBackPagesAt(app, principalID, id) {
		return held.pageID, held.busy
	}
	return "", ""
}

// heldBackPagesAt are every such page: the object itself first, where it is
// one, then the pages it is on.
func heldBackPagesAt(app core.App, principalID, id string) []heldBackPage {
	if principalID == "" || strings.TrimSpace(id) == "" {
		return nil
	}
	var holds int
	// dropped read: words only; unread, nothing is said to be held
	if err := app.DB().NewQuery(`SELECT EXISTS(SELECT 1 FROM {{leafen_undo_holds}} WHERE [[let_go_at]]=0)`).Row(&holds); err != nil || holds == 0 {
		return nil
	}
	if itemClosedApartFromHold(app, principalID, id) {
		return nil
	}
	found := []heldBackPage{}
	for _, page := range pagesOfObject(app, id) {
		if held, reason := pageWriteHeld(app, principalID, page); pageHoldLeavesReading(reason) {
			found = append(found, heldBackPage{held, reason})
		}
	}
	return found
}

// pagesOfObject are the pages an object's ID may name or be on: a page or a
// database item by its own ID, first, then the page a data source, a
// database, a view, a block or an item is on — what stands on the other page
// of its database's way back is on none of that page's readers' (undo_hold_apart.go).
func pagesOfObject(app core.App, id string) []string {
	id = strings.TrimSpace(id)
	pages := []string{}
	// dropped read: words only; unread, it is asked as a page's or an item's own ID
	_ = app.DB().NewQuery(`
		SELECT ` + dataSourceReadPageSQL + ` FROM {{leafen_data_sources}} WHERE [[id]]={:id}
		UNION SELECT [[page_id]] FROM {{leafen_database_containers}} WHERE [[id]]={:id}
		UNION SELECT ` + databaseViewReadPageSQL("{{leafen_database_views}}") + ` FROM {{leafen_database_views}} WHERE [[id]]={:id}
		UNION SELECT [[page_id]] FROM {{leafen_blocks}} WHERE [[id]]={:id}
		UNION SELECT ` + databaseReadPageSQL("{{leafen_database_rows}}.[[data_source_id]]", "{{leafen_database_rows}}.[[page_id]]") + `
			FROM {{leafen_database_rows}} WHERE [[id]]={:id}
	`).Bind(dbx.Params{"id": id}).Column(&pages)
	return append([]string{id}, pages...)
}

// heldBackRoad is heldBackAt for what a failed request's address names, on
// one refused as not found, as not permitted or as a place that takes no
// page. A road that reads is told so of a database's parts alone: the page
// itself is open to read, so what it refuses there it refuses on its own.
func heldBackRoad(event *core.RequestEvent, status int, code string) (pageID, busy string) {
	if event == nil || event.Request == nil || event.Auth == nil {
		return "", ""
	}
	switch code {
	case errorCodePageFavoriteNotFound, errorCodePageDuplicationNotFound, errorCodePageWorkspaceMoveConflict, errorCodePageWorkspaceMoveNotFound:
	default:
		if !heldPageRefusal(status, code) && !databasePartNotFound(status, code) {
			return "", ""
		}
	}
	app, principalID, reads := event.App, event.Auth.Id, requestReads(event.Request)
	names := []string{"dataSourceId", "databaseId", "containerId", "rowId", "pageId", "room", "sourcePageId"}
	if strings.HasPrefix(event.Request.URL.Path, apiRoot+"/pages/") {
		names = append(names, "id")
	}
	for index, name := range names {
		id := event.Request.PathValue(name)
		pageID, busy := heldBackAt(app, principalID, id)
		if busy == "" {
			continue
		}
		ofDatabase := index < 3 || databasePartNotFound(status, code)
		if reads && !ofDatabase ||
			!reads && !heldBackFrom(app, principalID, id, pageID, busy, failureRoadRole(event.Request)) {
			return "", ""
		}
		return pageID, busy
	}
	return "", ""
}

// itemClosedApartFromHold says a database item is closed to the person, held
// or not: that it is there, on a page they open, is nothing to tell them.
func itemClosedApartFromHold(app core.App, principalID, id string) bool {
	item, err := isDatabaseRowPageRoom(app, id)
	// dropped read: words only; unread, the refusal is told as it was
	return err != nil || item && roleApartFromHold(app, principalID, id) == pageAccessRoleNone
}

// heldBackFrom says a held way back is what keeps a person from a change
// that takes role on the page pageID it holds, or on the object id there:
// one who may read there but not change it is refused for that, now and once
// the hold is over. A database there shared alone gives its own.
func heldBackFrom(app core.App, principalID, id, pageID, busy string, role pageAccessRole) bool {
	// dropped read: words only; unread, it is asked as a part of a database
	if _, err := findRecordRemembered(app, pagesCollection, id); err == nil {
		return roleApartFromHold(app, principalID, id) >= role
	}
	return roleApartFromHold(app, principalID, pageID) >= role || heldBackToldTo(app, principalID, pageID, busy)
}

// heldBackFromOthers says a way back holding a database of the page alone
// isn't what keeps a person from a change of the page: they may not edit it
// once it is back either, so they hear that, not to wait.
func heldBackFromOthers(app core.App, principalID, pageID, busy string) bool {
	return busy == pageBusyDatabaseMovingBack && roleApartFromHold(app, principalID, pageID) < pageAccessRoleEdit
}

// roleApartFromHold is the role a person has on a page, a database item or a
// database's template once no operation holds it, for the words of a refusal.
func roleApartFromHold(app core.App, principalID, id string) pageAccessRole {
	page, err := findRecordRemembered(app, pagesCollection, id)
	// dropped read: words only; unread, the refusal is told as it was
	if err != nil {
		return pageAccessRoleNone
	}
	var authorization pageAuthorization
	switch {
	case page.GetBool("database_template"):
		// Its body opens to those who may edit it alone, as one in the trash is theirs to bring back.
		authorization, err = pageAccessDespiteHold(authorizeDatabaseTemplateBody(app, principalID, id, pageAccessRoleView))
		if authorization.AccessRole < pageAccessRoleEdit {
			return pageAccessRoleNone
		}
	case isDatabaseRowPageRecord(page):
		authorization, err = pageAccessDespiteHold(authorizeRowPageRecord(app, principalID, page, pageAccessRoleView))
	default:
		authorization, err = pageAccessDespiteHold(authorizePageAccessRole(app, principalID, id, pageAccessRoleView))
	}
	// dropped read: words only; unread, the refusal is told as it was
	if err != nil {
		return pageAccessRoleNone
	}
	return authorization.AccessRole
}

// databasePartNotFound is a road not finding a part of a database — its
// settings, a property, an automation, its items — where its parts may stand
// on the held way back's other page.
func databasePartNotFound(status int, code string) bool {
	if status != http.StatusNotFound {
		return false
	}
	switch code {
	case errorCodePropertyNotFound, errorCodeInteractiveAutomationNotFound, errorCodeRowSendNotFound, errorCodeBlockMoveNotFound:
		return true
	case errorCodeDatabaseMutationNotFound:
		return false // a deletion's job, no part
	}
	return strings.HasPrefix(code, "LEAFEN_DATABASE_") && strings.HasSuffix(code, "_NOT_FOUND")
}

// notionHeldBack is heldBackAt for a request to the Notion-compatible API
// refused as holding a page, or as not finding what it asks for: the words
// its conflict says, "" for none.
func notionHeldBack(event *core.RequestEvent, status int, cause error) string {
	if reason := pageHeldRefusal(cause); pageHoldLeavesReading(reason) || reason == pageBusyReplacing || reason == pageBusyAdding {
		return pageBusyMessage(reason)
	}
	if status != http.StatusNotFound && status != http.StatusConflict {
		return ""
	}
	identity, ok, err := notionPublicAPIBearerFromRequest(event)
	// dropped read: words only; unread, the refusal is told as it was
	if err != nil || !ok {
		return ""
	}
	asked := notionObjectAsked(event)
	id := asked.ID
	switch asked.Kind {
	case "page", "block":
		if pageID, err := resolveNotionParentPageRecordID(event.App, id); err == nil {
			id = pageID
		} else if blockID, found := resolveNotionBlockID(event.App, id); found {
			id = blockID
		}
	case notionObjectIdentityDatabase, notionObjectIdentityDataSource, notionObjectIdentityView:
		if named, err := resolveNotionObjectIdentity(event.App, asked.Kind, id); err == nil {
			id = named.InternalID
		}
	default:
		return ""
	}
	for _, held := range heldBackPagesAt(event.App, identity.PrincipalID, id) {
		if notionPageHeld(event.App, identity, held.pageID) != "" &&
			(requestReads(event.Request) || heldBackFrom(event.App, identity.PrincipalID, id, held.pageID, held.busy, pageAccessRoleComment)) {
			return pageBusyMessage(held.busy)
		}
	}
	return ""
}

// mcpHeldRefusalCodes are the codes of a tool's failure, and of a refusal
// that a page being held may be behind, whatever holds it: said as a page not
// there or as a permission lacked, an agent asked its person for access they
// have (mcp_page_held.go).
var mcpHeldRefusalCodes = map[string]bool{
	errorCodeMCPScopeDenied: true, errorCodePageNotFound: true, errorCodeBlockNotFound: true, errorCodeMCPToolFailed: true,
	errorCodePageUpdateFailed: true,
}

// mcpHeldBackCodes are those a held way back alone is said for besides: a
// refusal of what the call gave, one of a page changed since it was read, and
// a change that waits for its person's yes — asked for one that can't be made
// for a day, they would say yes to nothing.
var mcpHeldBackCodes = map[string]bool{
	errorCodeMCPToolInvalid: true, errorCodeCursorConflict: true, errorCodeMCPConfirmationRequired: true,
}

// mcpHeldNamed is a tool's refusal (text) as the page held, when what its
// call names is on one: a tool that changes nothing keeps its refusal of what
// it was given (LEAFEN_MCP_TOOL_INVALID), which a page read alone isn't behind.
func mcpHeldNamed(ctx context.Context, app core.App, call *mcp.CallToolRequest, readOnly func() map[string]bool, text string) string {
	code, _, _ := strings.Cut(strings.TrimSpace(text), ":")
	if !mcpHeldRefusalCodes[code] && !mcpHeldBackCodes[code] {
		return text
	}
	authority, err := mcpAuthorityFromContext(ctx)
	if err != nil {
		return text
	}
	var given any
	if json.Unmarshal(call.Params.Arguments, &given) != nil {
		return text
	}
	for _, written := range mcpNamedIDs(given, "", nil) {
		id := mcpLocalID(app, written)
		if _, rest, scheme := strings.Cut(id, "://"); scheme {
			id = strings.Trim(rest, "/")
		}
		for _, page := range pagesOfObject(app, id) {
			held, _ := pageWriteHeld(app, authority.PrincipalID, page)
			busy := mcpPageHeld(app, authority, held)
			if busy == "" || !mcpHeldRefusalCodes[code] && !pageHoldLeavesReading(busy) {
				continue
			}
			// The least an agent's change takes is to comment.
			if pageHoldLeavesReading(busy) && !readOnly()[call.Params.Name] &&
				!heldBackFrom(app, authority.PrincipalID, page, held, busy, pageAccessRoleComment) {
				continue
			}
			if code == errorCodeMCPToolInvalid && readOnly()[call.Params.Name] {
				return text
			}
			return mcpPageBusy(busy).Error()
		}
	}
	return text
}

// mcpNamedIDsMost is how many of the IDs a call names are asked about.
const mcpNamedIDsMost = 40

// mcpNamedIDs are the IDs and addresses a tool's arguments name what it works
// on by: the values under "id", "page", "…_id", "…_ids" and "…_urls", inside
// its parent and new parent too, never its content.
func mcpNamedIDs(value any, key string, ids []string) []string {
	if len(ids) >= mcpNamedIDsMost {
		return ids
	}
	names := key == "id" || key == "page" || strings.HasSuffix(key, "_id") || strings.HasSuffix(key, "_ids") || strings.HasSuffix(key, "_urls")
	switch value := value.(type) {
	case string:
		if names && mcpWrittenAsReference(value) {
			ids = append(ids, value)
		}
	case []any:
		for _, each := range value {
			ids = mcpNamedIDs(each, key, ids)
		}
	case map[string]any:
		for name, each := range value {
			if name != "properties" && name != "pages" {
				ids = mcpNamedIDs(each, name, ids)
			}
		}
	}
	return ids
}
