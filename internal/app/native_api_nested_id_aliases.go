package app

import (
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A body's ID fields deeper than its top level take an object by the IDs
// the MCP tools and the Notion-compatible API give, as its top-level fields
// do (native_api_body_id_aliases.go): an answer names what an agent gave by
// the IDs it gave (native_api_id_answers.go), and the agent writes them
// back where the body nests them — a content graph change's
// operations[].property.dataSourceId, a view's, a row's or a deletion's
// dataSourceId, an inline database block's content, a relation's target, a
// button step's database — which were read only as Leafen's own and
// refused (2026-12-09). Deeper in, a field is also where a change names an
// object it makes, by an ID of the agent's own, so a nested value is taken
// as another object's own ID only when that object is there: an ID written
// with or without its dashes, collection://, view:// or an identity made for
// the API, naming one that exists, reads as its own ID; anything else, a
// new object's ID included, goes on as written. Each nested field resolves
// as the top-level field of the same name, and those that name the same
// kinds under other names as theirs; a button step's databaseId names its
// data source, and so also takes the forms that name a data source.

// nativeBodyNestedIDFields are the fields resolved below the top level, each
// with the top-level field it is resolved as.
var nativeBodyNestedIDFields = map[string]string{
	"pageId": "pageId", "sourcePageId": "sourcePageId", "rowId": "rowId", "blockId": "blockId",
	"databaseId": "databaseId", "containerId": "containerId", "sourceContainerId": "containerId",
	"dataSourceId": "dataSourceId", "relationDatabaseId": "dataSourceId", "relationDataSourceId": "dataSourceId",
	"targetDataSourceId": "dataSourceId", "viewId": "viewId",
}

// nativeBodyNestedIDListFields are the lists below the top level whose IDs
// are resolved, each with the field its IDs are resolved as.
var nativeBodyNestedIDListFields = map[string]string{
	"pageIds": "pageId", "dataSourceIds": "dataSourceId", "viewIds": "viewId",
}

// nativeNestedAliasFieldIDKept resolves a nested field's ID, keeping the form
// sent for the answer (keepNativeIDSent); each value is looked up once a
// request.
func nativeNestedAliasFieldIDKept(event *core.RequestEvent, seen map[string]string, name, value string) string {
	key := name + "\x00" + value
	if id, done := seen[key]; done {
		return id
	}
	id := nativeNestedAliasFieldID(event.App, name, value)
	keepNativeIDSent(event, id, value)
	seen[key] = id
	return id
}

// nativeNestedAliasFieldID is the own ID of an object a nested field of that
// name names in another form, the value as written otherwise.
func nativeNestedAliasFieldID(app core.App, name, value string) string {
	if strings.TrimSpace(value) == "" || len(value) > maxGraphBlockIdentifierLength+len(mcpDataSourceURLPrefix) {
		return value
	}
	if id := nativeAliasFieldID(app, name, value); id != value && nativeNestedIDThere(app, name, id) {
		return id
	}
	if name == "databaseId" {
		// A button step's database is its data source.
		if id := nativeDataSourceNamedAsOne(app, value); id != "" {
			return id
		}
	}
	return value
}

// nativeDataSourceNamedAsOne is the own ID of the data source a value names as
// a data source — collection://<ID> or its identity made for the API — and
// "" for any other value, a database's IDs included.
func nativeDataSourceNamedAsOne(app core.App, value string) string {
	written := strings.TrimSpace(value)
	collection := false
	if id, ok := parseMCPDataSourceURL(written); ok {
		written, collection = id, true
	}
	dashed := nativeIDWithDashes(strings.ToLower(written))
	if own := nativeOwnID(app, notionObjectIdentityDataSource, dashed); own != dashed && nativeDataSourceExists(app, own) {
		return own
	}
	if collection && nativeDataSourceExists(app, dashed) {
		return dashed
	}
	return ""
}

// nativeNestedIDThere says whether an object of the kind a field of that
// name resolves as has this own ID.
func nativeNestedIDThere(app core.App, name, id string) bool {
	if id == "" || len(id) > maxGraphBlockIdentifierLength {
		return false
	}
	query := ""
	switch name {
	case "dataSourceId":
		return nativeDataSourceExists(app, id)
	case "viewId":
		query = `SELECT COUNT(*) FROM {{leafen_database_views}} WHERE [[id]] = {:id}`
	case "databaseId", "containerId":
		query = `SELECT COUNT(*) FROM {{leafen_database_containers}} WHERE [[id]] = {:id}`
	case "pageId", "sourcePageId":
		query = `SELECT COUNT(*) FROM {{leafen_pages}} WHERE [[id]] = {:id}`
	case "blockId":
		query = `SELECT (SELECT COUNT(*) FROM {{leafen_blocks}} WHERE [[id]] = {:id}) + (SELECT COUNT(*) FROM {{leafen_pages}} WHERE [[id]] = {:id})`
	case "rowId":
		query = `SELECT (SELECT COUNT(*) FROM {{leafen_database_rows}} WHERE [[id]] = {:id}) + (SELECT COUNT(*) FROM {{leafen_pages}} WHERE [[id]] = {:id})`
	default:
		return false
	}
	found := 0
	err := app.DB().NewQuery(query).Bind(dbx.Params{"id": id}).Row(&found)
	// dropped read: reads an id only; unread, the value goes on as written and the route reading it answers for itself
	return err == nil && found > 0
}
