package app

import (
	"cmp"
	"net/url"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
)

// The native API takes an object by the IDs the MCP tools and the
// Notion-compatible API give it, as one object has one ID there (a
// database, its page and its block share one; the ID notion-fetch gave a
// full-page database reached no native route before):
//
//   - a UUID without its dashes, as every address names one (/p/<32 hex>,
//     notionMentionID), is the UUID with them;
//   - a database's own ID (databaseOwnPublicID), or the identity made for the
//     API it answered with before, names the page it is on in a /pages/{id}
//     route: a full-page database's page for every route, as that page is
//     the database, and so a wiki's page for its wiki's database — the ID
//     search gives the wiki by, a wiki being a database — and the page
//     holding a database in a page for its /pages/{id}/databases/… routes —
//     the rest of that page's routes act on the whole page, which the
//     database's ID doesn't name;
//   - a data source's or a view's identity made for the API is its own ID;
//     a data source's place takes every ID the tools give for it, a
//     database's that shows one data source too
//     (native_api_data_source_id_aliases.go);
//   - a database in the trash, /workspaces/{workspaceId}/deleted-databases/
//     {blockId}/…, is named as the trash lists it, and a source its database
//     keeps in the trash where it stands by its own ID
//     (deleted_database_containers.go): there a data source's identity made
//     for the API is that ID as well, so its restore and its deletion for
//     good take the ID the Notion-compatible API gave the data source, not
//     only the trash's (they said it wasn't in the trash before). A
//     database's own ID is its block's, so nothing else there changes.
//
// A path naming a page by its own ID is left as it is, and the key and
// session checks after this see the ID the route takes. A JSON body's own
// fields of the same names are resolved the same way
// (native_api_body_id_aliases.go), and a person's ID in the path, the query
// or the body as the Leafen ID (native_api_person_id_aliases.go).

// nativeIDAliasWildcards are the route wildcards that name an object by an
// ID an MCP tool or the Notion-compatible API gives.
var nativeIDAliasWildcards = map[string]string{
	"id": "", "pageId": "", "sourcePageId": "", "blockId": "", "rowId": "",
	"databaseId": notionObjectIdentityDatabase, "containerId": notionObjectIdentityDatabase,
	"dataSourceId": notionObjectIdentityDataSource, "viewId": notionObjectIdentityView,
}

func registerNativeIDAliases(event *core.ServeEvent) {
	event.Router.Bind(&hook.Handler[*core.RequestEvent]{
		Id: "leafenNativeIDAliases", Priority: apis.DefaultLoadAuthTokenMiddlewarePriority, Func: resolveNativeIDAliases,
	})
	// An agent's field its operation doesn't read, once its key is known (api_agent_unknown_fields.go).
	registerAgentUnknownFieldRefusal(event)
	// Its answers name what it gave by the IDs it gave (native_api_id_answers.go).
	registerNativeIDAnswers(event)
}

func resolveNativeIDAliases(event *core.RequestEvent) error {
	request := event.Request
	pattern := request.Pattern
	if _, path, method := strings.Cut(pattern, " "); method {
		pattern = path
	}
	if !strings.HasPrefix(request.URL.Path, apiRoot+"/") || !strings.HasPrefix(pattern, apiRoot+"/") {
		return event.Next()
	}
	// And in the query and the body (native_api_body_id_aliases.go).
	resolveNativeQueryIDAliases(event)
	resolveNativeBodyIDAliases(event)
	patternSegments := strings.Split(strings.Trim(pattern, "/"), "/")
	// The path's segments as the router matched them: an address the tools
	// give (collection://…, view://…) is one segment, its slashes escaped.
	escapedSegments := strings.Split(strings.Trim(request.URL.EscapedPath(), "/"), "/")
	if len(patternSegments) != len(escapedSegments) {
		return event.Next()
	}
	pathSegments := make([]string, len(escapedSegments))
	for index, segment := range escapedSegments {
		pathSegments[index] = segment
		if unescaped, err := url.PathUnescape(segment); err == nil {
			pathSegments[index] = unescaped
		}
	}
	// apiRoot's own segments come first: api, leafen, v1.
	rootSegments := len(strings.Split(strings.Trim(apiRoot, "/"), "/"))
	changed := false
	for index, segment := range patternSegments {
		name, wildcard := strings.CutPrefix(segment, "{")
		name = strings.TrimSuffix(name, "}")
		kind, aliased := nativeIDAliasWildcards[name]
		person := nativePersonIDWildcards[name]
		if !wildcard || !aliased && !person {
			continue
		}
		value := nativeIDWithDashes(pathSegments[index])
		switch {
		case person:
			value = nativePersonID(pathSegments[index])
		case index == rootSegments+1 && patternSegments[rootSegments] == "pages":
			underDatabases := index+1 < len(patternSegments) && patternSegments[index+1] == "databases"
			value = nativeDatabasePage(event.App, value, underDatabases)
		case nativeDataSourceIDWildcards[name]:
			value = nativePathDataSourceID(event.App, pathSegments[index])
		case name == "viewId":
			value = nativeOwnID(event.App, kind, nativeIDWithDashes(nativeViewID(pathSegments[index])))
		case name == "blockId" && index > 0 && patternSegments[index-1] == "deleted-databases":
			value = nativeOwnID(event.App, notionObjectIdentityDataSource, value)
		case kind != "":
			value = nativeOwnID(event.App, kind, value)
		}
		if value != pathSegments[index] {
			// A refusal and the answer name it as sent (api_error_target.go,
			// native_api_id_answers.go); a person's ID is the Leafen ID either way.
			apiKeepSentPathValue(event, name)
			if !person {
				keepNativeIDSent(event, value, pathSegments[index])
			}
			request.SetPathValue(name, value)
			pathSegments[index], escapedSegments[index] = value, url.PathEscape(value)
			changed = true
		}
	}
	if changed {
		// The segments left as sent keep their escapes.
		request.URL.Path = "/" + strings.Join(pathSegments, "/")
		request.URL.RawPath = "/" + strings.Join(escapedSegments, "/")
	}
	return event.Next()
}

// nativeIDWithDashes is a UUID written without its dashes, as an address
// names one, with them; any other ID as it is.
func nativeIDWithDashes(value string) string {
	if len(value) != 32 {
		return value
	}
	dashed, uuid := normalizeNotionUUIDRequest(strings.ToLower(value))
	if !uuid {
		return value
	}
	return dashed
}

// nativeDatabasePage is the page a /pages/{id} route takes for an ID: the
// page itself, or the page a database its ID names is on (see above).
func nativeDatabasePage(app core.App, id string, underDatabases bool) string {
	if _, uuid := normalizeNotionUUIDRequest(id); !uuid && !isWikiDatabaseBlockID(id) {
		// A data source's collection://… names the page it is on for the
		// page's database routes, as its bare ID does (below).
		if _, address := parseMCPDataSourceURL(id); address && underDatabases {
			return cmp.Or(nativeDataSourcePage(app, id), nativePathDataSourceID(app, id))
		}
		return id
	}
	containerID := nativeOwnID(app, notionObjectIdentityDatabase, id)
	holder := struct {
		PageID string `db:"page_id"`
		Kind   string `db:"kind"`
		Wiki   bool   `db:"is_wiki"`
	}{}
	err := app.DB().NewQuery(`
		SELECT [[container]].[[page_id]], [[page]].[[kind]], [[page]].[[is_wiki]]
		FROM {{leafen_database_containers}} AS [[container]]
		JOIN {{leafen_pages}} AS [[page]] ON [[page]].[[id]] = [[container]].[[page_id]]
		WHERE [[container]].[[id]] = {:container}
			AND NOT EXISTS (SELECT 1 FROM {{leafen_pages}} WHERE [[id]] = {:id})
	`).Bind(dbx.Params{"container": containerID, "id": id}).One(&holder)
	if err != nil || holder.PageID == "" {
		// A data source names the page it is on for the page's database
		// routes (native_api_data_source_id_aliases.go).
		if underDatabases {
			// dropped read: reads an id only; unread, it goes on as written and the route reading it answers for itself
			if _, err := app.FindRecordById(pagesCollection, id); err != nil {
				if pageID := nativeDataSourcePage(app, id); pageID != "" {
					return pageID
				}
			}
		}
		return id
	}
	if holder.Kind == pageKindDatabase || underDatabases || holder.Wiki && nativeWikiDatabase(app, containerID) {
		return holder.PageID
	}
	return id
}

// nativeWikiDatabase says whether a database on a wiki's page is its wiki's
// own, not another database the page holds.
func nativeWikiDatabase(app core.App, containerID string) bool {
	sourceID, ok := mcpLocalDataSourceID(app, containerID)
	if !ok {
		return false
	}
	wiki := false
	// dropped read: an address's alias only; unread, the ID goes on as written, for the route to answer
	_, _ = queryRow(app.DB().NewQuery(`SELECT [[wiki]] FROM {{leafen_data_sources}} WHERE [[id]] = {:id}`).
		Bind(dbx.Params{"id": sourceID}), &wiki)
	return wiki
}

// nativeOwnID is the object's own ID for an identity made for the API
// (UUIDv8) that names one of a kind; any other ID as it is.
func nativeOwnID(app core.App, kind, id string) string {
	if len(id) != 36 || id[14] != '8' {
		return id
	}
	identity, err := resolveNotionObjectIdentity(app, kind, id)
	if err != nil || identity.InternalID == "" {
		return id
	}
	return identity.InternalID
}
