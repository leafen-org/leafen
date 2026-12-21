package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An ID given where a database's goes that names a page or a block the
// connection reaches is refused as Notion's API refuses it, saying what the
// ID is (seen 2026-11-29 on Notion, synthetic pages, every version): a
// database read, change or 2022-06-28 query, and a 2022-06-28 relation's
// database_id, answer 400 "is a page, not a database" — or "is a block" —
// in each version's words (notionNamedInstead.databaseRefusal); a page's
// parent database_id the same at every version (parentRefusal); a page read
// given a block's ID says it is a block (notionNotFoundNamedInstead). A
// database page is a page here as there. Other crossings Notion answers as
// an object not found, here too: a page or block where a data source goes,
// a data source where a database, page or block goes, a block changed as a
// page or its property read, a page or block as a page's parent page_id or
// a data source's database_id. An ID in capitals, dashed, is one Notion
// finds nothing by, and an ID the connection doesn't reach stays an object
// not found, so no one learns what it can't see.

// notionNamedInstead is the page or block an ID names, with the ID it
// answers to and, for a block, its type as the API shows it.
type notionNamedInstead struct {
	Kind      string
	ID        string
	BlockType string
}

// notionDatabaseVersionAskedKey marks a request asked at 2022-06-28, which
// the version door serves through 2025-09-03's requests
// (serveNotionAtDatabaseVersion).
type notionDatabaseVersionAskedKey struct{}

// notionAskedAtDatabaseVersion reports whether the request, or the one the
// version door serves it for, was asked at 2022-06-28.
func notionAskedAtDatabaseVersion(event *core.RequestEvent) bool {
	asked, _ := event.Request.Context().Value(notionDatabaseVersionAskedKey{}).(bool)
	return asked
}

// databaseRefusal is the refusal of the ID asked for as a database, in the
// words of the version asked at.
func (named notionNamedInstead) databaseRefusal(atDatabaseVersion bool) string {
	if !atDatabaseVersion {
		return named.parentRefusal()
	}
	if named.Kind == "page" {
		return "Provided ID " + named.ID + " is a page, not a database: read it with the retrieve page API."
	}
	return "Provided ID " + named.ID + " is a block, not a database: read it with the retrieve block API."
}

// parentRefusal is the refusal of the ID given as a page's parent
// database_id, the same at every version.
func (named notionNamedInstead) parentRefusal() string {
	if named.Kind == "page" {
		return "Provided database_id " + named.ID + " is a page, not a database: use the pages API, or give the database's own ID."
	}
	return "Provided database_id " + named.ID + " is a " + named.BlockType +
		" block, not a database: use the blocks API, or give the database's own ID."
}

// notionNotFoundNamedInstead turns a not-found answer to an object its
// address asks for — a database read or changed, or a page read — into the
// refusal saying the ID names a page or a block instead, when it names one
// the connection reaches and no database. Every road that reads a database
// by its ID in the address — at 2022-06-28 a query and a relation's
// database_id too, which the version door reads so — is answered here.
func notionNotFoundNamedInstead(event *core.RequestEvent) (string, bool) {
	parts := strings.Split(strings.Trim(event.Request.URL.Path, "/"), "/")
	method := event.Request.Method
	if len(parts) != 3 || "/"+parts[0] != notionAPIRoot ||
		!(parts[1] == "databases" && (method == http.MethodGet || method == http.MethodPatch)) &&
			!(parts[1] == "pages" && method == http.MethodGet) {
		return "", false
	}
	identity, ok, err := notionPublicAPIBearerFromRequest(event)
	if err != nil || !ok {
		return "", false
	}
	given := parts[2]
	if _, err := resolveNotionObjectIdentity(event.App, notionObjectIdentityDatabase, given); err == nil {
		return "", false
	}
	asDatabase := parts[1] == "databases"
	named, found, err := notionNamedInsteadOf(event.App, identity, given, asDatabase)
	// dropped read: words of a refusal only; unread, the not-found answer is told
	if err != nil || !found {
		return "", false
	}
	if asDatabase {
		return named.databaseRefusal(notionAskedAtDatabaseVersion(event)), true
	}
	if named.Kind != "block" {
		return "", false
	}
	return "Provided ID " + named.ID + " is a block, not a page: read it with the retrieve block API.", true
}

// notionNamedInsteadOf reads the page — when pages count — or else the block
// an ID names, if the connection may read it.
func notionNamedInsteadOf(
	app core.App, identity notionOAuthBearerIdentity, given string, pages bool,
) (notionNamedInstead, bool, error) {
	given = strings.TrimSpace(given)
	if given == "" || strings.ToLower(given) != given && strings.Contains(given, "-") {
		return notionNamedInstead{}, false, nil
	}
	if pageID, err := resolveNotionPageRecordID(app, given); err == nil {
		if !pages {
			return notionNamedInstead{}, false, nil
		}
		page, err := authorizePage(app, identity.PrincipalID, pageID, permissionWorkspaceRead)
		// dropped read: words of a refusal only; unread, the general one is told
		if err != nil || page.Workspace.WorkspaceID != identity.WorkspaceID || !notionOAuthIdentityAllowsPage(app, identity, page) {
			return notionNamedInstead{}, false, nil
		}
		shown, err := notionPagePublicID(app, pageID)
		return notionNamedInstead{Kind: "page", ID: shown}, err == nil, err
	}
	return notionBlockNamedInstead(app, identity, given)
}

// notionBlockNamedInstead reads the block an ID names, if the connection
// may read its page.
func notionBlockNamedInstead(app core.App, identity notionOAuthBearerIdentity, given string) (notionNamedInstead, bool, error) {
	blockID, ok := resolveNotionBlockID(app, given)
	if !ok {
		return notionNamedInstead{}, false, nil
	}
	block := storedNotionBlock{}
	err := app.DB().NewQuery(`
		SELECT [[id]],[[owner]],[[workspace_id]],[[page_id]],[[parent_id]],[[position]],
			[[type]],[[content]],[[created_by]],[[last_edited_by]],[[created]],[[updated]]
		FROM {{leafen_blocks}} WHERE [[id]]={:id} LIMIT 1
	`).Bind(dbx.Params{"id": blockID}).One(&block)
	if errors.Is(err, sql.ErrNoRows) || err == nil && block.WorkspaceID != identity.WorkspaceID {
		return notionNamedInstead{}, false, nil
	}
	if err != nil {
		return notionNamedInstead{}, false, err
	}
	page, err := authorizePageBody(app, identity.PrincipalID, block.PageID, permissionWorkspaceRead)
	// dropped read: words of a refusal only; unread, the general one is told
	if err != nil || page.Workspace.WorkspaceID != identity.WorkspaceID || block.Owner != page.Workspace.OwnerID ||
		!notionOAuthIdentityAllowsPage(app, identity, page) {
		return notionNamedInstead{}, false, nil
	}
	// A block standing in for a page (a wiki's link) answers as that page,
	// which the page's own ID names; given its own, it is none.
	if _, isPage, err := notionPageBlockStandIn(app, identity, block); err != nil || isPage {
		return notionNamedInstead{}, false, err
	}
	content := map[string]any{}
	_ = json.Unmarshal([]byte(block.Content), &content)
	blockType, _ := notionBlockPayload(block.Type, content, "")
	shown, err := notionBlockPublicID(app, block.WorkspaceID, block.ID)
	return notionNamedInstead{Kind: "block", ID: shown, BlockType: blockType}, err == nil, err
}
