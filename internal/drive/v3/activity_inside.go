package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
)

// What a change of a folder's sharing did to what is in it, told where the
// folder's history is read, and in each item's own: who could open an item no
// other way was let in or out by it, another's role changed, and someone who
// had as much on the item already saw no change, of which nothing is told.

// reached is what an action on a folder's sharing did to items in it: to how
// many, those named, and the change, one said of all of them.
type reached struct {
	detail  map[string]any
	targets []activityTargetWire
	count   int
}

// targetsMost is how many of the items a folder's sharing reached an answer
// names; the rest are counted.
const targetsMost = 20

// sharingThen is what is read of items to say who had them at a time: where
// each has been, whose it is, and how its own sharing has gone, read once each.
type sharingThen struct {
	q       querier
	places  map[string][]held
	owners  map[string]string
	changes map[string][]sharingChange
	given   map[string][]sharingChange // the permissions there are now, by when each was given
}

// sharingChange is an item's sharing with someone changed: whom, and the role
// they had by it and before it, "" for none.
type sharingChange struct {
	stamp
	who, role, was string
}

func newSharingThen(q querier) *sharingThen {
	return &sharingThen{q: q, places: map[string][]held{}, owners: map[string]string{}, changes: map[string][]sharingChange{}, given: map[string][]sharingChange{}}
}

// activityRanks are the roles as the Activity API names them, by how much each allows.
var activityRanks = map[string]int{"": 0, "VIEWER": 1, "COMMENTER": 2, "EDITOR": 3, "FILE_ORGANIZER": 4, "ORGANIZER": 5, "OWNER": 6}

func higher(a, b string) string {
	if activityRanks[b] > activityRanks[a] {
		return b
	}
	return a
}

// recipientOf is whom a permission in an action's detail is for: "people/ID",
// "groups/ID", an address, "domain/ID" or "anyone".
func recipientOf(permission any) (who, role string) {
	entry, _ := permission.(map[string]any)
	role, _ = entry["role"].(string)
	text := func(key, inner string) string {
		named, _ := entry[key].(map[string]any)
		value, _ := named[inner].(string)
		return value
	}
	if entry["anyone"] != nil {
		return "anyone", role
	}
	if entry["domain"] != nil {
		return "domain/" + text("domain", "name"), role
	}
	if entry["group"] != nil {
		return text("group", "name"), role
	}
	user, _ := entry["user"].(map[string]any)
	if known, ok := user["knownUser"].(map[string]any); ok {
		who, _ = known["personName"].(string)
		return who, role
	}
	return text("user", "emailAddress"), role
}

// changeOf reads whom a change of sharing was of, their role by it and before it.
func changeOf(detail map[string]any) (change sharingChange, ok bool) {
	for _, kind := range []string{"removedPermissions", "addedPermissions"} {
		if entries, _ := detail[kind].([]any); len(entries) > 0 {
			who, role := recipientOf(entries[0])
			change.who, ok = who, true
			if kind == "addedPermissions" {
				change.role = role
			} else {
				change.was = role
			}
		}
	}
	return change, ok
}

// read reads the sharing of items not read yet, all at once.
func (then *sharingThen) read(ctx context.Context, ids []string) error {
	ids = slices.DeleteFunc(slices.Clone(ids), func(id string) bool { _, known := then.owners[id]; return known })
	if len(ids) == 0 {
		return nil
	}
	list := listed(ids)
	each := func(query string, read func(*sql.Rows) error) error {
		rows, err := then.q.QueryContext(ctx, query, list)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			if err := read(rows); err != nil {
				return err
			}
		}
		return rows.Err()
	}
	type made struct {
		parent  sql.NullString
		created string
		limited bool
	}
	items, moves := map[string]made{}, map[string][]placed{}
	for _, id := range ids {
		then.owners[id] = ""
	}
	if err := each(`SELECT f.id, COALESCE(f.owner_id, ''), f.parent_id, f.created_time, f.inherited_permissions_disabled
		FROM json_each(?) j CROSS JOIN files f ON f.id = j.value`, func(rows *sql.Rows) error {
		var id, owner string
		var item made
		err := rows.Scan(&id, &owner, &item.parent, &item.created, &item.limited)
		then.owners[id], items[id] = owner, item
		return err
	}); err != nil {
		return err
	}
	if err := each(`SELECT a.file_id, a.id, a.time, a.action, COALESCE(a.parent_id, ''), a.detail
		FROM json_each(?) j CROSS JOIN activities a INDEXED BY activities_file ON a.file_id = j.value
		WHERE a.action IN ('create', 'move', 'permissionChange') ORDER BY a.file_id, a.time DESC, a.id DESC`, func(rows *sql.Rows) error {
		var id, action, folder, detail string
		var at stamp
		if err := rows.Scan(&id, &at.id, &at.time, &action, &folder, &detail); err != nil {
			return err
		}
		if action != "permissionChange" {
			if len(moves[id]) < heldMost {
				moves[id] = append(moves[id], placed{time: at.time, action: action, folder: folder, detail: detail})
			}
			return nil
		}
		read := map[string]any{}
		if json.Unmarshal([]byte(detail), &read) == nil {
			if change, ok := changeOf(read); ok {
				change.stamp = at
				then.changes[id] = append(then.changes[id], change)
			}
		}
		return nil
	}); err != nil {
		return err
	}
	for id, item := range items {
		if !item.limited {
			then.places[id] = placesFrom(item.parent, item.created, moves[id])
		}
	}
	return each(`SELECT p.file_id, p.created_time, p.role, CASE p.type WHEN 'anyone' THEN 'anyone' WHEN 'domain' THEN 'domain/' || p.domain
			WHEN 'group' THEN 'groups/' || p.group_id ELSE COALESCE('people/' || p.user_id, p.email_address, '') END
		FROM json_each(?) j CROSS JOIN permissions p ON p.file_id = j.value`, func(rows *sql.Rows) error {
		var id, role string
		var given sharingChange
		err := rows.Scan(&id, &given.time, &role, &given.who)
		given.role = activityRole(role)
		then.given[id] = append(then.given[id], given)
		return err
	})
}

// role is what someone had by an item's own sharing just before an action.
func (then *sharingThen) role(id, who string, before stamp) string {
	later := ""
	for _, change := range then.changes[id] { // the newest first
		if change.who != who {
			continue
		}
		if before.after(change.stamp) || change.stamp == before {
			later = change.was
			continue
		}
		return change.role
	}
	if later != "" {
		return later
	}
	// Given with nothing told of it, as an import does.
	if !slices.ContainsFunc(then.changes[id], func(change sharingChange) bool { return change.who == who }) {
		for _, given := range then.given[id] {
			if given.who == who && given.time < before.time {
				return given.role
			}
		}
	}
	return ""
}

// in is the folder an item was in just before an action, "" for none.
func (then *sharingThen) in(ctx context.Context, id string, before stamp) (string, error) {
	if err := then.read(ctx, []string{id}); err != nil {
		return "", err
	}
	for _, place := range then.places[id] {
		if place.From < before.time && (place.Until == "" || before.time <= place.Until) {
			return place.Folder, nil
		}
	}
	return "", nil
}

// over is what someone had on an item just before an action, by its own
// sharing and by the folders it was in, up to one of them but not by that one
// — up to the top with none named —, and whether it was in that folder then.
func (then *sharingThen) over(ctx context.Context, id, folder, who string, before stamp) (role string, within bool, err error) {
	for depth := 0; id != folder && id != "" && depth <= maxDepth; depth++ {
		up, err := then.in(ctx, id, before)
		if err != nil {
			return "", false, err
		}
		role, id = higher(role, then.role(id, who, before)), up
	}
	return role, id == folder, nil
}

// folderChange is a change of a folder's sharing: whom, their role by it, what
// they had by the folder itself before, and by the folders above it.
type folderChange struct {
	sharingChange
	folder, own, above string
}

func (then *sharingThen) changeOn(ctx context.Context, row done, detail map[string]any) (change folderChange, ok bool, err error) {
	if change.sharingChange, ok = changeOf(detail); !ok {
		return change, false, nil
	}
	change.folder, change.stamp = row.fileID, stamp{time: row.time, id: row.id}
	up, err := then.in(ctx, row.fileID, change.stamp)
	if err != nil {
		return change, false, err
	}
	change.own = then.role(row.fileID, change.who, change.stamp)
	change.above, _, err = then.over(ctx, up, "", change.who, change.stamp)
	return change, err == nil, err
}

// did is what a change of a folder's sharing did to an item: the role its
// recipient had on it before and has after, the same where it did nothing to
// it, as to one its owner has, or that wasn't in the folder.
func (then *sharingThen) did(ctx context.Context, change folderChange, id string) (before, after string, err error) {
	other, within, err := then.over(ctx, id, change.folder, change.who, change.stamp)
	if err != nil || !within || change.who == "people/"+then.owners[id] {
		return "", "", err
	}
	other = higher(other, change.above)
	return higher(other, change.own), higher(other, change.role), nil
}

// asChange is an action's detail for what a folder's change did to an item in
// it: the same person's or group's, by the role it left them and the one they had.
func asChange(detail map[string]any, before, after string) map[string]any {
	entries, _ := detail["addedPermissions"].([]any)
	if len(entries) == 0 {
		entries, _ = detail["removedPermissions"].([]any)
	}
	of := func(role string) []any {
		entry, _ := entries[0].(map[string]any)
		one := map[string]any{}
		for key, value := range entry {
			one[key] = value
		}
		one["role"] = role
		return []any{one}
	}
	changed := map[string]any{}
	if after != "" {
		changed["addedPermissions"] = of(after)
	}
	if before != "" {
		changed["removedPermissions"] = of(before)
	}
	return changed
}

// insideOf are the items a change of a folder's sharing reached, by what it
// did to them, and whether there are more than are looked through: those in the
// folder now that were in it then and that the person may open, none of them a
// shortcut, which has no sharing of its own.
func (reader *activityReader) insideOf(ctx context.Context, row done, detail map[string]any) ([]reached, bool, error) {
	var ids []string
	named := map[string]activityItemWire{}
	rows, err := reader.q.QueryContext(ctx, `WITH RECURSIVE down(id, depth) AS (SELECT ?, 0
			UNION ALL SELECT c.id, down.depth + 1 FROM down JOIN files c ON c.parent_id = down.id WHERE down.depth < ?)
		SELECT f.id, f.name, f.mime_type FROM down CROSS JOIN files f ON f.id = down.id WHERE down.depth > 0 AND f.mime_type <> ? LIMIT ?`,
		row.fileID, maxDepth, ShortcutType, insideMost+1)
	if err != nil {
		return nil, false, err
	}
	for rows.Next() {
		var item activityItemWire
		var id string
		if err := rows.Scan(&id, &item.Title, &item.MimeType); err != nil {
			rows.Close()
			return nil, false, err
		}
		item.Name = "items/" + id
		ids, named[id] = append(ids, id), item
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	more := len(ids) > insideMost
	ids = ids[:min(len(ids), insideMost)]
	unread, err := reader.less(ctx, ids, "reader")
	if err != nil {
		return nil, false, err
	}
	hidden := map[string]bool{}
	for _, id := range unread {
		hidden[id] = true
	}
	if err := reader.then.read(ctx, ids); err != nil {
		return nil, false, err
	}
	change, ok, err := reader.then.changeOn(ctx, row, detail)
	if err != nil || !ok {
		return nil, false, err
	}
	var all []reached
	at := map[[2]string]int{}
	for _, id := range ids {
		if hidden[id] {
			continue
		}
		before, after, err := reader.then.did(ctx, change, id)
		if err != nil {
			return nil, false, err
		}
		if before == after {
			continue
		}
		place, known := at[[2]string{before, after}]
		if !known {
			place = len(all)
			at[[2]string{before, after}] = place
			all = append(all, reached{detail: asChange(detail, before, after)})
		}
		if all[place].count++; len(all[place].targets) < targetsMost {
			item := named[id]
			all[place].targets = append(all[place].targets, activityTargetWire{DriveItem: &item})
		}
	}
	return all, more, nil
}

// tellInside tells what a change of a folder's sharing, told as an action, did
// to the items in the folder: an action for each thing it did, on those items,
// the folder named as in an item's own history (leafenInherited).
func (reader *activityReader) tellInside(ctx context.Context, row done, shown *driveActivityWire) ([]driveActivityWire, error) {
	if row.action != "permissionChange" || row.mimeType != FolderType {
		return nil, nil
	}
	// A shared drive's members are the drive's, told of it.
	if top, err := reader.driveTop(ctx, row.fileID); err != nil || top {
		return nil, err
	}
	detail, _ := shown.PrimaryActionDetail[row.action].(map[string]any)
	all, more, err := reader.insideOf(ctx, row, detail)
	if err != nil {
		return nil, err
	}
	var told []driveActivityWire
	for _, one := range all {
		one.detail["leafenInherited"], one.detail["leafenItems"] = shown.Targets[0].DriveItem, one.count
		if more {
			one.detail["leafenMore"] = true
		}
		act := map[string]any{row.action: one.detail}
		told = append(told, driveActivityWire{PrimaryActionDetail: act, Actors: shown.Actors, Actions: []activityActionWire{{Detail: act}},
			Targets: one.targets, Timestamp: row.time})
	}
	return told, nil
}
