package app

import (
	"database/sql"
	"errors"
	"maps"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// An object's API identity (a data source's collection:// ID, a comment's or
// a file upload's ID) is made from its workspace and its own ID
// (notionCompatibleObjectID), so an object moved to another workspace
// (page_workspace_move.go), or with its workspace to another server
// (workspace_move_identities.go), would answer with a new one there. It keeps
// the one it had instead, which agents and their instructions name: the
// identity it was given first, in the workspace it was in. That identity
// still resolves to it (resolveNotionObjectIdentity checks it against the
// workspace it was made in, and tells the one the object is in now), and no
// other object names the same ID. Told with the workspace it was made in, a
// moved object was not found by the public API, which asks whether it is in
// its token's workspace, while an agent read it by the same ID.

// notionObjectTables are where the objects of each kind are, with the
// columns of their ID and their workspace: those that stand first, then
// those kept once deleted, or without the record that stands.
var notionObjectTables = map[string][]struct{ table, id, workspace string }{
	notionObjectIdentityDatabase:   {{"leafen_database_containers", "id", "workspace_id"}, {"leafen_deleted_databases", "block_id", "workspace_id"}},
	notionObjectIdentityDataSource: {{"leafen_data_sources", "id", "workspace_id"}},
	notionObjectIdentityView:       {{"leafen_database_views", "id", "workspace_id"}},
	notionObjectIdentityRowPage:    {{"leafen_pages", "id", "workspace"}},
	notionObjectIdentityRowBlock:   {{"leafen_blocks", "id", "workspace_id"}},
	notionObjectIdentityBlock:      {{"leafen_blocks", "id", "workspace_id"}},
	notionObjectIdentityComment:    {{"leafen_comments", "id", "workspace_id"}},
	notionObjectIdentityFileUpload: {{"leafen_file_uploads", "upload_id", "workspace_id"}, {"leafen_files", "id", "workspace"}},
}

// notionObjectWorkspaceSQL is the workspace the object of a kind that id
// names is in now, NULL for one that is gone.
func notionObjectWorkspaceSQL(objectKind, id string) string {
	found := []string{}
	for _, at := range notionObjectTables[objectKind] {
		found = append(found, "(SELECT [["+at.workspace+"]] FROM {{"+at.table+"}} WHERE [["+at.id+"]] = "+id+")")
	}
	return "COALESCE(" + strings.Join(append(found, "NULL"), ", ") + ")"
}

// notionIdentityElsewhereSQL holds for an identity whose object is in another
// workspace by now than the one it was made in. It outlives that one's
// deletion, as one brought from another server has none here to begin with,
// and names nothing once its object is gone too.
func notionIdentityElsewhereSQL(identity string) string {
	kinds := []string{}
	for _, kind := range slices.Sorted(maps.Keys(notionObjectTables)) {
		kinds = append(kinds, "WHEN '"+kind+"' THEN "+notionObjectWorkspaceSQL(kind, identity+".[[internal_id]]"))
	}
	return "COALESCE(CASE " + identity + ".[[object_kind]] " + strings.Join(kinds, " ") + " END, " + identity + ".[[workspace_id]]) != " + identity + ".[[workspace_id]]"
}

// movedNotionObjectIdentity is the identity an object was given in another
// workspace than the one it is in now, the first if several; ok is false
// for one that has none elsewhere.
func movedNotionObjectIdentity(app core.App, objectKind, workspaceID, internalID string) (string, bool, error) {
	kept := ""
	err := app.DB().NewQuery(`
		SELECT [[public_id]] FROM {{leafen_notion_object_identities}}
			INDEXED BY [[idx_leafen_notion_object_identities_moved]]
		WHERE [[internal_id]] = {:internalId} AND [[object_kind]] = {:objectKind} AND [[workspace_id]] != {:workspaceId}
		ORDER BY [[created]], [[public_id]] LIMIT 1
	`).Bind(dbx.Params{"internalId": internalID, "objectKind": objectKind, "workspaceId": workspaceID}).Row(&kept)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return kept, err == nil, err
}
