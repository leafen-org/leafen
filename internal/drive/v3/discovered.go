package v3

import (
	"context"
)

// What the organization may find, and each target audience of it: an item
// shared with all in it to be found by a search, not only opened by its link
// (allowFileDiscovery), and all in a folder shared so. A search finds it for each of them; no list
// shows it, as Google's don't, until the person opens it or is given it.
// The domains it is asked of are the sight's: none for a guest, who finds
// nothing so.

// foundByAll says a permission row p lets everyone in one of the domains ?,
// a JSON list, find its item.
const foundByAll = `p.type = 'domain' AND p.allow_file_discovery = 1 AND p.domain IN (SELECT value FROM json_each(?)) AND (p.expiration_time IS NULL OR p.expiration_time > ?)`

// discoveredFolders are the folders whose items the organization may find:
// those shared so, and every folder in these whose access isn't limited.
func discoveredFolders(ctx context.Context, q querier, domains string) ([]string, error) {
	if domains == "[]" {
		return nil, nil
	}
	return idsOf(ctx, q, `WITH RECURSIVE open(id) AS (
		SELECT p.file_id FROM permissions p INDEXED BY permissions_found JOIN files f ON f.id = p.file_id
			WHERE `+foundByAll+` AND f.mime_type = 'application/vnd.google-apps.folder'
		UNION SELECT c.id FROM open JOIN files c INDEXED BY files_folders ON c.parent_id = open.id
			WHERE c.mime_type = 'application/vnd.google-apps.folder' AND c.inherited_permissions_disabled = 0)
		SELECT id FROM open`, domains, Now())
}

// discoveredParts are the places of the items the organization may find, for
// a search by name, which reads the drive and not the index.
func discoveredParts(ctx context.Context, q querier, person member, domains string) ([]part, error) {
	if domains == "[]" {
		return nil, nil
	}
	folders, err := discoveredFolders(ctx, q, domains)
	if err != nil {
		return nil, err
	}
	me := person.UserID
	return []part{
		{from: `FROM permissions p INDEXED BY permissions_found CROSS JOIN files f ON f.id = p.file_id` + state + ` WHERE ` + foundByAll + ` AND f.owner_id IS NOT ?`,
			args: []any{me, domains, Now(), me}},
		{from: `FROM json_each(?) t CROSS JOIN files f INDEXED BY files_parent ON f.parent_id = t.value` + state + ` WHERE f.inherited_permissions_disabled = 0 AND f.owner_id IS NOT ?`,
			args: []any{listed(folders), me, me}},
	}, nil
}
