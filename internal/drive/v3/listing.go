package v3

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
)

// A list reads what it shows, not what the server holds. Its items come
// from a few places (sight): a folder; or the person's own items, the shared
// drives they are in and what others' items they reach; or only what they
// keep something of — shared with them, starred. Each place is read by an
// index in the list's own order as far as the page goes, the places' first
// items are put together, and the page is cut from those; only then are the
// page's items read whole. An order no index keeps (by size, say) sorts the
// place's items, which are the person's own, by their IDs and that one
// value.

// listing is a files.list to read.
type listing struct {
	q      query
	order  []orderTerm
	folder string  // the folder listed, which the person may see; "" for none
	drive  string  // only this shared drive's items (corpora=drive)
	mine   bool    // no shared drive's items (without includeItemsFromAllDrives)
	places []place // apps' places, whose items alone it is of (place_list.go)
	size   int
	after  *anchor
	few    bool // its kinds have so few items that sorting them all is the least work
}

// statement is SQL being written, with its arguments in their order.
type statement struct {
	text strings.Builder
	args []any
}

func (made *statement) add(text string, args ...any) {
	made.text.WriteString(text)
	made.args = append(made.args, args...)
}

// state joins what the person keeps of each item, as s.
const state = ` LEFT JOIN file_user_state s ON s.file_id = f.id AND s.user_id = ?`

// part is one place a list's items come from: SQL from FROM on, naming the
// item f and the person's state s, its order when not the list's.
type part struct {
	from  string
	args  []any
	order string
	all   bool // every item of the place is wanted, not the first as far as the page goes
}

// listIDs are the IDs of a list's page, and one more when more follow.
func (api *API) listIDs(ctx context.Context, q querier, person member, list listing) ([]string, error) {
	if kinds := list.q.facts.kinds; kinds != nil && list.folder == "" && list.places == nil {
		groups, err := api.groupsOf(ctx, q, person)
		if err != nil {
			return nil, err
		}
		if list.few, err = fewOf(ctx, q, person, groups, kinds); err != nil {
			return nil, err
		}
	}
	parts, err := api.partsOf(ctx, q, person, list)
	if err != nil {
		return nil, err
	}
	// The last of several times needs each time's first items; an order by one
	// of the person's times has those that have it first, and reads the rest
	// only when they don't fill the page.
	first := keptFirst(person, list)
	if first != nil && list.order[0].key != "recency" {
		ids, err := list.read(ctx, q, person, first)
		if err != nil || len(ids) > list.size {
			return ids, err
		}
	}
	return list.read(ctx, q, person, append(parts, first...))
}

// fewMost is how many items of a kind are sorted rather than looked for
// among all the person opened or changed, by when they did.
const fewMost = 2000

// fewOf says whether the person, and the shared drives they are in, have
// few items of these kinds.
func fewOf(ctx context.Context, q querier, person member, groups string, kinds []string) (bool, error) {
	var count int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM (
		SELECT 1 FROM json_each(?1) k CROSS JOIN files f INDEXED BY files_owner_kind ON f.owner_id = ?2 AND f.mime_type = k.value
		UNION ALL SELECT 1 FROM (SELECT DISTINCT drive_id FROM permissions WHERE drive_id IS NOT NULL
				AND (user_id = ?2 OR group_id IN (SELECT value FROM json_each(?4)))) d
			CROSS JOIN json_each(?1) k CROSS JOIN files f INDEXED BY files_drive_kind ON f.drive_id = d.drive_id AND f.mime_type = k.value
		LIMIT ?3)`, listed(kinds), person.UserID, fewMost+1, groups).Scan(&count)
	return count <= fewMost, err
}

// read puts the parts' first items together and cuts the page.
func (list listing) read(ctx context.Context, q querier, person member, parts []part) ([]string, error) {
	if len(parts) == 0 {
		return nil, nil
	}
	var made statement
	past, pastArgs := list.past()
	order := list.orderSQL(list.order)
	made.add(`WITH found(id) AS (`)
	for at, one := range parts {
		if at > 0 {
			made.add(` UNION `)
		}
		own := one.order
		if own == "" {
			own = order
		}
		made.add(`SELECT id FROM (SELECT f.id AS id `+one.from, one.args...)
		made.add(` AND f.parent_id IS NOT NULL AND (`+list.q.sql+`)`, list.q.args...)
		made.add(past, pastArgs...)
		switch {
		case list.mine:
			made.add(` AND +f.drive_id IS NULL`)
		case list.drive != "":
			made.add(` AND +f.drive_id = ?`, list.drive)
		}
		if one.all {
			made.add(`)`)
		} else {
			made.add(` ORDER BY `+own+` LIMIT ?)`, list.size+1)
		}
	}
	made.add(`) SELECT f.id FROM found CROSS JOIN files f ON f.id = found.id`+state+` ORDER BY `+order+` LIMIT ?`,
		person.UserID, list.size+1)
	return idsOf(ctx, q, made.text.String(), made.args...)
}

// partsOf are the places a list's items come from.
func (api *API) partsOf(ctx context.Context, q querier, person member, list listing) ([]part, error) {
	me := person.UserID
	facts := list.q.facts
	if facts.found != "" {
		// What a search found, each already one the person may find.
		return []part{{from: `FROM json_each(?) t CROSS JOIN files f ON f.id = t.value` + state + ` WHERE 1`, args: []any{facts.found, me}, all: true}}, nil
	}
	if list.folder != "" {
		return list.folderParts(person), nil
	}
	if list.places != nil {
		return list.partsOfPlaces(person), nil
	}
	if facts.shared {
		return list.keptBy(person, "sharedWithMeTime"), nil
	}
	if facts.spam {
		return []part{{from: `FROM file_user_state s INDEXED BY file_user_state_spam CROSS JOIN files f ON f.id = s.file_id
			WHERE s.user_id = ? AND s.spam_time IS NOT NULL`, args: []any{me}}}, nil
	}
	if facts.starred {
		return []part{{from: `FROM file_user_state s INDEXED BY file_user_state_starred CROSS JOIN files f ON f.id = s.file_id
			WHERE s.user_id = ? AND s.starred = 1`, args: []any{me}}}, nil
	}
	// The first items by the files' own times; those by the person's come
	// beside them (keptFirst), so here, for an order by one of the person's,
	// only what they have no such time of, in what is left of the order.
	inOrder, without, modified := "", "", -1
	if list.few {
		// Sorted whole.
	} else if list.order[0] == (orderTerm{"recency", true}) {
		inOrder, modified = "f.modified_time DESC, f.id DESC", 0
	} else if columns := keptColumns(list.order[0]); columns != nil {
		inOrder, without = list.orderSQL(list.order[1:]), " AND s."+strings.Join(columns, " IS NULL AND s.")+" IS NULL"
		if len(list.order) > 1 && list.order[1].key == "modifiedTime" && list.after != nil && list.unkept() {
			modified = 1
		}
	} else if list.order[0].key == "modifiedTime" {
		modified = 0
	}
	// Each place read by the files' own times is read on from the anchor's.
	fromAnchor := func(args ...any) (string, []any) {
		if list.order[0].key == "trashedTime" && facts.binned {
			return list.from("f.trashed_time", 0, args)
		}
		if modified < 0 || facts.binned {
			return "", args
		}
		return list.from("f.modified_time", modified, args)
	}
	if facts.under != "" && !facts.binned && !facts.discover {
		// What is in a folder, at any depth, is read from the folders there.
		seen, err := api.sightOf(ctx, q, person)
		if err != nil {
			return nil, err
		}
		return []part{{from: `FROM (` + foldersDown + `) t CROSS JOIN files f INDEXED BY files_parent ON f.parent_id = t.id` + state + `
			WHERE (f.owner_id = ? OR f.parent_id IN (SELECT value FROM json_each(?)) OR f.id IN (SELECT value FROM json_each(?))
				OR f.drive_id IS NOT NULL AND f.drive_id IN (SELECT value FROM json_each(?)))`,
			args: []any{facts.under, me, me, listed(seen.folders), listed(seen.items), listed(seen.drives)}}}, nil
	}
	var parts []part
	if !facts.notMine && list.drive == "" {
		bound, args := fromAnchor(me, me)
		parts = append(parts, part{from: `FROM files f INDEXED BY ` + facts.index("files_owner") + state + ` WHERE f.owner_id = ?` + facts.trash() + without + bound,
			args: args, order: inOrder})
	}
	if facts.mine {
		return parts, nil
	}
	seen, err := api.sightOf(ctx, q, person)
	if err != nil {
		return nil, err
	}
	drives := seen.drives
	if list.drive != "" {
		drives = nil
		for _, id := range seen.drives {
			if id == list.drive {
				drives = []string{id}
			}
		}
	}
	if list.mine || facts.home {
		drives = nil
	}
	if len(drives) > drivesMost {
		parts = append(parts, part{from: `FROM json_each(?) t CROSS JOIN files f ON f.drive_id = t.value` + state + ` WHERE 1` + without,
			args: []any{listed(drives), me}, order: inOrder})
		drives = nil
	}
	for _, id := range drives {
		bound, args := fromAnchor(me, id)
		parts = append(parts, part{from: `FROM files f INDEXED BY ` + facts.index("files_drive") + state + ` WHERE f.drive_id = ?` + facts.trash() + without + bound,
			args: args, order: inOrder})
	}
	if facts.discover && list.drive == "" {
		// Sorted whole, as what is found by name is few.
		discovered, err := discoveredParts(ctx, q, person, seen.domains)
		if err != nil {
			return nil, err
		}
		for _, one := range discovered {
			one.from += without
			parts = append(parts, one)
		}
	}
	// Each is looked up by its ID or its folder, whatever else the query asks:
	// left to choose, SQLite read every item by a time's index once for each.
	parts = append(parts, part{from: `FROM json_each(?) t CROSS JOIN files f ON f.id = t.value` + state + ` WHERE f.owner_id IS NOT ?` + without,
		args: []any{listed(seen.items), me, me}, order: inOrder})
	if facts.home {
		// What others keep in the person's folders is among the items.
		return parts, nil
	}
	return append(parts, part{from: `FROM json_each(?) t CROSS JOIN files f INDEXED BY files_parent ON f.parent_id = t.value` + state + ` WHERE f.owner_id IS NOT ?` + without,
		args: []any{listed(seen.folders), me, me}, order: inOrder}), nil
}

// drivesMost is how many shared drives' items are each read in order; past
// it they are sorted together (SQLite joins at most 500 reads in one).
const drivesMost = 300

// amongFolders is what a list shows with the folders: one, or a shortcut to
// one. The indexes of a folder's items (files_in_by_name, files_in_by_time)
// keep it in these very words.
const amongFolders = `(f.mime_type = 'application/vnd.google-apps.folder' OR f.shortcut_target_type IS 'application/vnd.google-apps.folder')`

// folderParts are a folder's folders and its files, each kept in order by
// name and by when they changed; and in My Drive what else it shows (loose).
func (list listing) folderParts(person member) []part {
	me, facts := person.UserID, list.q.facts
	index, order, first := "files_in_by_time", list.order, 0
	if order[0].key == "folder" {
		order, first = order[1:], 1
	}
	column := ""
	switch {
	case len(order) > 0 && order[0].key == "name":
		index, column = "files_in_by_name", orderKeys["name"]
	case len(order) > 0 && order[0].key == latinName:
		index, column = "files_in_by_latin_name", orderKeys[latinName]
	case len(order) > 0 && order[0].key == "modifiedTime":
		column = "f.modified_time"
	}
	trashed := []int{0, 1}
	if facts.trashed != nil {
		trashed = []int{boolInt(*facts.trashed)}
	}
	var parts []part
	for _, inTrash := range trashed {
		for _, isFolder := range []int{1, 0} {
			if facts.folders && isFolder == 0 || facts.kinds != nil && !facts.folders && isFolder == 1 && !slices.Contains(facts.kinds, ShortcutType) {
				continue
			}
			bound, args := "", []any{me, list.folder}
			if column != "" && (first == 0 || list.after != nil && list.after.Values[0] == int64(1-isFolder)) {
				bound, args = list.from(column, first, args)
			}
			parts = append(parts, part{from: `FROM files f INDEXED BY ` + index + state + ` WHERE f.parent_id = ? AND f.trashed = ` + strconv.Itoa(inTrash) +
				` AND ` + amongFolders + ` = ` + strconv.Itoa(isFolder) + bound, args: args, order: list.orderSQL(order)})
		}
	}
	if (list.folder == person.rootFolderID || list.places != nil) && list.q.loose != "[]" && list.q.loose != "" {
		parts = append(parts, part{from: `FROM json_each(?) t CROSS JOIN files f ON f.id = t.value` + state + ` WHERE 1`, args: []any{list.q.loose, me}})
	}
	return parts
}

// keptTimes are the times a person keeps of an item, and the index that
// keeps their items by each.
var keptTimes = map[string][2]string{
	"viewedByMeTime":   {"viewed_by_me_time", "file_user_state_viewed"},
	"modifiedByMeTime": {"modified_by_me_time", "file_user_state_modified"},
	"sharedWithMeTime": {"shared_with_me_time", "file_user_state_shared"},
}

// keptFirst are the items a person keeps a time of, by that time, for an
// order that starts with it, last first; nil for any other order.
func keptFirst(person member, list listing) []part {
	facts := list.q.facts
	if list.few || list.folder != "" || list.places != nil || facts.found != "" || facts.shared || facts.starred || facts.spam || !list.order[0].descending {
		return nil
	}
	switch key := list.order[0].key; key {
	case "recency":
		return list.keptBy(person, "viewedByMeTime", "modifiedByMeTime", "sharedWithMeTime")
	case "usedByMeTime":
		return list.keptBy(person, "viewedByMeTime", "modifiedByMeTime")
	case "viewedByMeTime", "modifiedByMeTime", "sharedWithMeTime":
		return list.keptBy(person, key)
	}
	return nil
}

// keptColumns are the times of the person's an order's first key goes by,
// last first; nil for any other.
func keptColumns(first orderTerm) []string {
	if !first.descending {
		return nil
	}
	if first.key == "usedByMeTime" {
		return []string{keptTimes["viewedByMeTime"][0], keptTimes["modifiedByMeTime"][0]}
	}
	if column := keptTimes[first.key]; column[0] != "" {
		return []string{column[0]}
	}
	return nil
}

// unkept says whether the anchor stands among the items with no such time.
func (list listing) unkept() bool {
	value := list.after.Values[0]
	return value == nil || value == ""
}

// keptBy are the items a person keeps each of these times of: by that time,
// when the list's order is it or the last of several.
func (list listing) keptBy(person member, times ...string) []part {
	var parts []part
	first := list.order[0]
	for _, name := range times {
		column, order, bound, args := keptTimes[name], "", "", []any{person.UserID}
		if first.descending && (first.key == "recency" || first.key == "usedByMeTime" || first.key == name) {
			if list.after != nil && list.unkept() {
				// Past every item that has the time.
				continue
			}
			if first.key != name || len(list.order) == 1 {
				order = "s." + column[0] + " DESC, s.file_id DESC"
			}
			bound, args = list.from("s."+column[0], 0, args)
		}
		parts = append(parts, part{from: `FROM file_user_state s INDEXED BY ` + column[1] + ` CROSS JOIN files f ON f.id = s.file_id WHERE s.user_id = ? AND s.` +
			column[0] + ` IS NOT NULL` + bound, args: args, order: order})
	}
	return parts
}

func listed(ids []string) string {
	if ids == nil {
		return "[]"
	}
	text, _ := json.Marshal(ids)
	return string(text)
}

// items reads the items with these IDs whole, in that order, one gone left out.
func items(ctx context.Context, q querier, person member, ids []string) ([]*file, error) {
	rows, err := q.QueryContext(ctx, fileSelect+` WHERE f.id IN (SELECT value FROM json_each(?))`, person.UserID, listed(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := map[string]*file{}
	for rows.Next() {
		item, err := scanFile(rows)
		if err != nil {
			return nil, err
		}
		found[item.ID] = item
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var all []*file
	for _, id := range ids {
		if item := found[id]; item != nil {
			all = append(all, item)
		}
	}
	return all, nil
}

// listFound are the IDs of a search's page, the best match first, and one
// more when more follow: the items found, in the order the search found
// them, that the rest of the query selects; and the place in them the page
// starts at.
func (api *API) listFound(ctx context.Context, q querier, person member, list listing) ([]string, int, error) {
	var found []string
	if err := json.Unmarshal([]byte(list.q.facts.found), &found); err != nil {
		return nil, 0, err
	}
	whole := list
	whole.after, whole.size, whole.order = nil, len(found), []orderTerm{{"modifiedTime", true}}
	selected, err := api.listIDs(ctx, q, person, whole)
	if err != nil {
		return nil, 0, err
	}
	kept := map[string]bool{}
	for _, id := range selected {
		kept[id] = true
	}
	var page []string
	for _, id := range found {
		if kept[id] {
			page = append(page, id)
		}
	}
	start := 0
	if list.after != nil {
		// After the last item given, wherever it stands now; gone, where it stood.
		if start = slices.Index(page, list.after.ID) + 1; start == 0 {
			start = min(list.after.Place-1, len(page))
		}
	}
	return page[start:min(start+list.size+1, len(page))], start, nil
}
