package v3

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

// Which actions a person sees of a history, and how each is answered.

// activityReader asks whether actions show to the person, each item and
// folder asked once.
type activityReader struct {
	*roles
	folder string // the folder whose history is read through its drive's
	item   *file  // the one item whose history is read: a change to its folders' sharing is told as its own
	inside map[string]bool
	names  map[string][2]string // people's names and addresses, by their IDs
}

// shows says whether an action shows to the person: one on an item they may
// read now; and one on an item gone for good when they did it, or it was in
// a drive or a folder they may read.
func (reader *activityReader) shows(ctx context.Context, row done) (bool, error) {
	if reader.folder != "" {
		in, err := reader.within(ctx, row.fileID)
		if err == nil && !in && row.parent.Valid {
			in, err = reader.within(ctx, row.parent.String)
		}
		if err != nil || !in {
			return false, err
		}
	}
	held, err := reader.on(ctx, row.fileID)
	if err != nil || held.there {
		return held.role != "", err
	}
	if row.actor.String == reader.person.UserID {
		return true, nil
	}
	for _, place := range []string{row.place, row.parent.String} {
		if place == "" {
			continue
		}
		if held, err = reader.on(ctx, place); err != nil || held.role != "" {
			return err == nil, err
		}
	}
	return false, nil
}

// within says whether an item is the folder read, or in it.
func (reader *activityReader) within(ctx context.Context, id string) (bool, error) {
	var path []string
	in := false
	for at := id; at != ""; {
		known, read := reader.inside[at]
		if at == reader.folder || read {
			in = at == reader.folder || known
			break
		}
		if path = append(path, at); len(path) > maxDepth {
			break
		}
		var parent sql.NullString
		if err := reader.q.QueryRowContext(ctx, `SELECT parent_id FROM files WHERE id = ?`, at).Scan(&parent); err != nil &&
			!errors.Is(err, sql.ErrNoRows) {
			return false, err
		}
		at = parent.String
	}
	for _, passed := range path {
		reader.inside[passed] = in
	}
	return in, nil
}

// resource is one action as Google's Drive Activity API gives it, nil where
// all it tells is kept from the person. Beside Google's fields an item names
// the folder it was in, when the person may see it, and a permission the
// person it is for, so a history reads without asking for each.
func (reader *activityReader) resource(ctx context.Context, row done) (map[string]any, error) {
	detail := map[string]any{}
	_ = json.Unmarshal([]byte(row.text), &detail)
	sharing, err := reader.readsSharing(ctx, row)
	if err != nil {
		return nil, err
	}
	if row.action == "permissionChange" {
		if told, err := reader.sharingTold(ctx, detail, sharing); err != nil || !told {
			return nil, err
		}
	}
	if err := reader.placesTold(ctx, row, detail); err != nil {
		return nil, err
	}
	item := map[string]any{"name": "items/" + row.fileID, "title": row.title, "mimeType": row.mimeType}
	// A folder's sharing changed is the item's changed too, as Google tells it
	// in the item's history: on the item, naming the folder it came from.
	inherited := reader.item != nil && row.fileID != reader.item.ID
	if inherited {
		detail["leafenInherited"] = item
		item = map[string]any{"name": "items/" + reader.item.ID, "title": reader.item.Name, "mimeType": reader.item.MimeType}
	}
	if row.parentTitle.Valid && !inherited {
		held, err := reader.on(ctx, row.parent.String)
		if err != nil {
			return nil, err
		}
		if held.role != "" {
			item["leafenParent"] = map[string]any{"name": "items/" + row.parent.String, "title": row.parentTitle.String, "mimeType": FolderType}
		}
	}
	target := map[string]any{"driveItem": item}
	if comment, ok := detail[commentTarget].(map[string]any); ok {
		delete(detail, commentTarget)
		comment["parent"] = item
		target = map[string]any{"fileComment": comment}
	}
	act := map[string]any{row.action: detail}
	known := map[string]any{"personName": "people/" + row.actor.String, "isCurrentUser": row.actor.String == reader.person.UserID,
		"displayName": row.name, "emailAddress": row.email}
	// Someone from outside the organization who only reads the item has its people by name alone.
	if !sharing && row.actor.String != reader.person.UserID {
		if outside, err := reader.api.isOutside(ctx, reader.person.UserID); err != nil {
			return nil, err
		} else if outside {
			delete(known, "emailAddress")
		}
	}
	who := map[string]any{"user": map[string]any{"knownUser": known}}
	return map[string]any{"primaryActionDetail": act, "actors": []any{who},
		"actions": []any{map[string]any{"detail": act}}, "targets": []any{target}, "timestamp": row.time}, nil
}

// readsSharing says whether the person sees whom the item an action shows on
// is shared with, as its permissions' list does (mayReadSharing); of one gone
// for good, as of the drive or the folder it was in.
func (reader *activityReader) readsSharing(ctx context.Context, row done) (bool, error) {
	on := row.fileID
	if reader.item != nil {
		on = reader.item.ID
	}
	held, err := reader.on(ctx, on)
	for _, place := range []string{row.place, row.parent.String} {
		if err != nil || held.there {
			break
		}
		if place != "" {
			held, err = reader.on(ctx, place)
		}
	}
	return held.sharing, err
}

// sharingTold leaves in a change of an item's sharing what its permissions'
// list would show the person, named: all of it, or, to one who doesn't see
// whom the item is shared with, their own access and the general one (the
// organization's or the link's). It answers whether anything is left.
func (reader *activityReader) sharingTold(ctx context.Context, detail map[string]any, sharing bool) (bool, error) {
	left := false
	for _, kind := range []string{"addedPermissions", "removedPermissions"} {
		given, _ := detail[kind].([]any)
		given = slices.DeleteFunc(given, func(one any) bool { return !sharing && !reader.openly(one) })
		if len(given) == 0 {
			delete(detail, kind)
			continue
		}
		left, detail[kind] = true, given
		for _, one := range given {
			if err := reader.nameIn(ctx, one); err != nil {
				return false, err
			}
		}
	}
	return left, nil
}

// openly says whether a permission is the person's own or the general access.
func (reader *activityReader) openly(permission any) bool {
	entry, _ := permission.(map[string]any)
	if entry["anyone"] != nil || entry["domain"] != nil {
		return true
	}
	who, _ := entry["user"].(map[string]any)
	known, _ := who["knownUser"].(map[string]any)
	return known["personName"] == "people/"+reader.person.UserID
}

// placesTold leaves out of an action the items it names beside its own that
// the person can't open: the folders of a move, and what a copy was made of.
func (reader *activityReader) placesTold(ctx context.Context, row done, detail map[string]any) error {
	for _, kind := range []string{"addedParents", "removedParents"} {
		folders, _ := detail[kind].([]any)
		var opened []any
		for _, folder := range folders {
			opens, err := reader.opens(ctx, row, folder, true)
			if err != nil {
				return err
			}
			if opens {
				opened = append(opened, folder)
			}
		}
		if detail[kind] = opened; len(opened) == 0 {
			delete(detail, kind)
		}
	}
	if copied, ok := detail["copy"].(map[string]any); ok {
		if opens, err := reader.opens(ctx, row, copied["originalObject"], false); err != nil {
			return err
		} else if !opens {
			delete(copied, "originalObject")
		}
	}
	return nil
}

// opens says whether the person opens an item an action names. One gone for
// good is named still to who did the action, and, where it was in the drives
// the action is in the history of, to who opens them all.
func (reader *activityReader) opens(ctx context.Context, row done, named any, within bool) (bool, error) {
	entry, _ := named.(map[string]any)
	item, _ := entry["driveItem"].(map[string]any)
	name, _ := item["name"].(string)
	held, err := reader.on(ctx, strings.TrimPrefix(name, "items/"))
	if err != nil || held.there || !within || row.actor.String == reader.person.UserID {
		return held.role != "" || !held.there && row.actor.String == reader.person.UserID, err
	}
	places, err := idsOf(ctx, reader.q, `SELECT place_id FROM activity_places WHERE activity_id = ?`, row.id)
	for _, place := range places {
		if held, err = reader.on(ctx, place); err != nil || held.role == "" {
			return false, err
		}
	}
	return len(places) > 0, err
}

// nameIn writes the name and the address of the person a permission is for
// beside who they are.
func (reader *activityReader) nameIn(ctx context.Context, permission any) error {
	entry, _ := permission.(map[string]any)
	who, _ := entry["user"].(map[string]any)
	known, _ := who["knownUser"].(map[string]any)
	name, _ := known["personName"].(string)
	id, found := strings.CutPrefix(name, "people/")
	if !found {
		return nil
	}
	named, read := reader.names[id]
	if !read {
		err := reader.q.QueryRowContext(ctx, `SELECT display_name, email_address FROM members WHERE user_id = ?`, id).Scan(&named[0], &named[1])
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		reader.names[id] = named
	}
	who["displayName"], who["emailAddress"] = named[0], named[1]
	return nil
}
