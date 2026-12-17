package v3

// The names WebDAV shows a folder's items by (dav.go): an item's own, with
// a slash made an underscore, and the second and later of one name, ignoring
// case, numbered after it, as Finder needs; and finding an item by such a
// name without reading the whole folder.

import (
	"context"
	"errors"
	"fmt"
	"path"
	"regexp"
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
	rows, err := q.QueryContext(ctx, `SELECT id FROM files WHERE parent_id = ? AND trashed = 0 AND mime_type <> ? ORDER BY created_time, id`,
		folder, ShortcutType)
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
		name := strings.NewReplacer("/", "_", "\\", "_").Replace(item.Name)
		if name == "" {
			name = "_"
		}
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
// its permissions. A name with letters whose case SQLite doesn't fold
// (beyond ASCII) is looked for among all the folder's children, as
// davChildren names them.
func (api *API) davChildrenNamed(ctx context.Context, q querier, person member, folder, name string) ([]davChild, error) {
	for _, letter := range name {
		if letter > unicode.MaxASCII && unicode.ToLower(letter) != unicode.ToUpper(letter) {
			return api.davChildren(ctx, q, person, folder)
		}
	}
	keys := []any{strings.ToLower(name)}
	if parts := numbered.FindStringSubmatch(name); parts != nil {
		keys = append(keys, strings.ToLower(parts[1]+parts[3]))
	}
	rows, err := q.QueryContext(ctx, `SELECT id FROM files WHERE parent_id = ? AND trashed = 0 AND mime_type <> ?
		AND lower(CASE WHEN name = '' THEN '_' ELSE replace(replace(name, '/', '_'), '\', '_') END) IN (?`+strings.Repeat(", ?", len(keys)-1)+`)
		ORDER BY created_time, id`, append([]any{folder, ShortcutType}, keys...)...)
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
	return api.davNamed(ctx, q, person, ids)
}

// davDrives are the shared drives the person is a member of, by name.
func (api *API) davDrives(ctx context.Context, q querier, person member) ([]davChild, error) {
	rows, err := q.QueryContext(ctx, `SELECT id FROM drives WHERE organization_id = ? AND deleted_time IS NULL ORDER BY name COLLATE NOCASE, id`,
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
