package v3

// The names WebDAV shows a folder's items by (dav.go): an item's own, with
// a slash made an underscore, and the second and later of one name, ignoring
// case, numbered after it, as Finder needs; and finding an item by such a
// name without reading the whole folder.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// davChild is an item in a folder under the name it shows, names that meet
// in a folder told apart as Finder needs.
type davChild struct {
	name string
	item *file
	role string
}

func (api *API) davChildren(ctx context.Context, q querier, person member, folder string) ([]davChild, error) {
	loose, err := api.davLoose(ctx, q, person, folder)
	if err != nil {
		return nil, err
	}
	return api.davHeld(ctx, q, person, folder, loose)
}

// davHeld are a folder's children, and the items given as JSON (loose) beside them.
func (api *API) davHeld(ctx context.Context, q querier, person member, folder, loose string) ([]davChild, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, created_time FROM files WHERE parent_id = ?1 AND trashed = 0 AND mime_type <> ?2
		UNION SELECT id, created_time FROM files WHERE id IN (SELECT value FROM json_each(?3)) AND trashed = 0 AND mime_type <> ?2
		ORDER BY created_time, id`, folder, ShortcutType, loose)
	if err != nil {
		return nil, err
	}
	return api.davRows(ctx, q, person, rows)
}

// davLoose are the items the top of My Drive shows besides what is in it, as
// JSON: what the person owns in a folder they don't see (looseOf), which their
// My Drive lists too. Any other folder shows what it holds alone.
func (api *API) davLoose(ctx context.Context, q querier, person member, folder string) (string, error) {
	if folder != person.rootFolderID {
		return "[]", nil
	}
	groups, err := api.groupsOf(ctx, q, person)
	if err != nil {
		return "", err
	}
	open, err := idsOf(ctx, q, openFolders, person.UserID, groups, Now())
	if err != nil {
		return "", err
	}
	loose, err := api.looseOf(ctx, q, person, open)
	return listed(loose), err
}

// davLooseNamed are those of davLoose whose name, as WebDAV shows it and
// ignoring case, is one of keys (lowered): what the person owns in others'
// folders read by its name, and the folder of each asked alone whether they
// see into it (seesInto) — not every folder they see, whose tree may be tens
// of thousands, for each path a disk asks. folds says SQLite folds the keys'
// case; where it can't, the person's items are named here.
func (api *API) davLooseNamed(ctx context.Context, q querier, person member, folder string, keys []string, folds bool) (string, error) {
	if folder != person.rootFolderID {
		return "[]", nil
	}
	query := `SELECT f.id, f.parent_id, f.name FROM guests g JOIN files f ON f.id = g.file_id
		WHERE g.owner_id = ?1 AND f.trashed = 0 AND f.mime_type <> ?2`
	if folds {
		query += ` AND ` + davShownLower("f.name") + ` IN (SELECT value FROM json_each(?3))`
	}
	rows, err := q.QueryContext(ctx, query, person.UserID, ShortcutType, listed(keys))
	if err != nil {
		return "", err
	}
	var kept []keptAway
	for rows.Next() {
		var one keptAway
		var name string
		if err := rows.Scan(&one.id, &one.parent, &name); err != nil {
			rows.Close()
			return "", err
		}
		if folds || slices.Contains(keys, strings.ToLower(davShown(name))) {
			kept = append(kept, one)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return "", err
	}
	if len(kept) == 0 {
		return "[]", nil
	}
	groups, err := api.groupsOf(ctx, q, person)
	if err != nil {
		return "", err
	}
	now, sees := Now(), map[string]bool{}
	loose, err := api.looseAmong(ctx, q, person, kept, func(folder string) (bool, error) {
		seen, read := sees[folder]
		if !read {
			if err := q.QueryRowContext(ctx, seesInto, person.UserID, groups, now, folder).Scan(&seen); err != nil {
				return false, err
			}
			sees[folder] = seen
		}
		return seen, nil
	})
	return listed(loose), err
}

// davShown is the name WebDAV shows an item by: its own, a slash made an
// underscore, and none an underscore.
func davShown(name string) string {
	shown := strings.NewReplacer("/", "_", "\\", "_").Replace(name)
	if shown == "" {
		return "_"
	}
	return shown
}

// davShownLower is davShown in SQL, of a column, lowered as SQLite lowers
// (ASCII alone).
func davShownLower(column string) string {
	return `lower(CASE WHEN ` + column + ` = '' THEN '_' ELSE replace(replace(` + column + `, '/', '_'), '\', '_') END)`
}

// davRows are the children rows list, by their IDs and when each was made.
func (api *API) davRows(ctx context.Context, q querier, person member, rows *sql.Rows) ([]davChild, error) {
	var ids []string
	for rows.Next() {
		var id, made string
		if err := rows.Scan(&id, &made); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return api.davNamed(ctx, q, person, ids)
}

// davNamed are a folder's children, given in its order, under the names
// they show: a name with a slash its own, and the second and later items of
// one name, ignoring case, numbered after it.
func (api *API) davNamed(ctx context.Context, q querier, person member, ids []string) ([]davChild, error) {
	seen := map[string]int{}
	var children []davChild
	for _, id := range ids {
		item, role, err := api.find(ctx, q, person, id, "reader")
		if errors.Is(err, errNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		name := davShown(item.Name)
		lower := strings.ToLower(name)
		if seen[lower] > 0 {
			extension := path.Ext(name)
			name = fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, extension), seen[lower]+1, extension)
		}
		seen[lower]++
		children = append(children, davChild{name: name, item: item, role: role})
	}
	return children, nil
}

// numbered is a name told apart from others of its name, "report (2).docx":
// the name it was, and the number.
var numbered = regexp.MustCompile(`^(.*) \((\d+)\)(\.[^.]*)?$`)

// davChildrenNamed are the children of a folder one of which may show as
// name, under the names they show: those whose own name is name, and those
// of the name a numbered name ("report (2).docx") was made from, which
// alone decide each other's numbers, in the folder's order — so finding one
// item of a path reads its few namesakes, not every item of the folder with
// its permissions, nor, at the top of My Drive, every folder the person sees
// into. A name with letters whose case SQLite doesn't fold (beyond ASCII) is
// looked for among all the folder's children, as davChildren names them.
func (api *API) davChildrenNamed(ctx context.Context, q querier, person member, folder, name string) ([]davChild, error) {
	keys := []string{strings.ToLower(name)}
	if parts := numbered.FindStringSubmatch(name); parts != nil {
		keys = append(keys, strings.ToLower(parts[1]+parts[3]))
	}
	for _, letter := range name {
		if letter > unicode.MaxASCII && unicode.ToLower(letter) != unicode.ToUpper(letter) {
			loose, err := api.davLooseNamed(ctx, q, person, folder, keys, false)
			if err != nil {
				return nil, err
			}
			return api.davHeld(ctx, q, person, folder, loose)
		}
	}
	loose, err := api.davLooseNamed(ctx, q, person, folder, keys, true)
	if err != nil {
		return nil, err
	}
	called := ` AND trashed = 0 AND mime_type <> ?2 AND ` + davShownLower("name") + ` IN (SELECT value FROM json_each(?4))`
	rows, err := q.QueryContext(ctx, `SELECT id, created_time FROM files WHERE parent_id = ?1`+called+`
		UNION SELECT id, created_time FROM files WHERE id IN (SELECT value FROM json_each(?3))`+called+`
		ORDER BY created_time, id`, folder, ShortcutType, loose, listed(keys))
	if err != nil {
		return nil, err
	}
	return api.davRows(ctx, q, person, rows)
}

// davDrives are the shared drives the person is a member of, by name.
func (api *API) davDrives(ctx context.Context, q querier, person member) ([]davChild, error) {
	rows, err := q.QueryContext(ctx, `SELECT id FROM drives WHERE organization_id = ? AND app_id IS NULL AND deleted_time IS NULL ORDER BY name COLLATE NOCASE, id`,
		person.organizationID)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	var drives []davChild
	seen := map[string]int{}
	for _, id := range ids {
		item, role, err := api.find(ctx, q, person, id, "reader")
		if errors.Is(err, errNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		name := item.Name
		if seen[strings.ToLower(name)] > 0 {
			name = fmt.Sprintf("%s (%d)", name, seen[strings.ToLower(name)]+1)
		}
		seen[strings.ToLower(item.Name)]++
		drives = append(drives, davChild{name: name, item: item, role: role})
	}
	return drives, nil
}

func named(names []string, name string) bool {
	for _, candidate := range names {
		if strings.EqualFold(candidate, name) {
			return true
		}
	}
	return false
}
