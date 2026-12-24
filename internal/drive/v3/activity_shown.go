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
	then   *sharingThen         // what sharing the items had at the time of an action
	names  map[string][2]string // people's names and addresses, by their IDs
	drives map[string]bool      // whether an item is a shared drive's top folder, by its ID
}

// shows says whether an action shows to the person: one on an item they may
// read now; one done in a folder they read on an item that left it since, its
// leaving too, as its folder goes on telling them (leftFolder); and one on an
// item gone for good when they did it, or it was in a drive or a folder they
// may read.
func (reader *activityReader) shows(ctx context.Context, row done) (bool, error) {
	if reader.folder != "" {
		in, err := reader.within(ctx, row.fileID)
		if err == nil && !in && row.parent.Valid {
			in, err = reader.within(ctx, row.parent.String)
		}
		if left := leftBy(row); err == nil && !in && left != "" {
			in, err = reader.within(ctx, left)
		}
		if err != nil || !in {
			return false, err
		}
	}
	held, err := reader.on(ctx, row.fileID)
	if err != nil || held.role != "" {
		return err == nil, err
	}
	if held.there {
		return reader.leftFolder(ctx, row)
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

// leftFolder says whether an action on an item the person doesn't read now was
// done in a folder they do read, which the item has left since. One whose
// access is its own, or that something else keeps from them — its owner, a
// data protection rule —, wasn't theirs to see there either.
func (reader *activityReader) leftFolder(ctx context.Context, row done) (bool, error) {
	folder := leftBy(row)
	if folder == "" {
		folder = row.parent.String
	}
	if folder == "" {
		return false, nil
	}
	held, err := reader.on(ctx, folder)
	if err != nil || held.role == "" {
		return false, err
	}
	item, err := loadFile(ctx, reader.q, reader.person, row.fileID)
	if err != nil || item.InheritedOff || item.Parent.String == folder {
		return false, err
	}
	if hidden, err := reader.api.hiddenFrom(ctx, reader.person, item); err != nil || hidden {
		return false, err
	}
	if kept, err := reader.api.protectedFrom(ctx, reader.q, reader.person, item); err != nil || kept {
		return false, err
	}
	shut, err := reader.api.shutFrom(ctx, reader.q, reader.person, item.Owner.String)
	return err == nil && !shut, err
}

// leftBy is the folder a move took its item out of, "" for any other action.
func leftBy(row done) string {
	if row.action != "move" {
		return ""
	}
	from, _ := foldersMoved(row.text, "")
	return from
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
// all it tells is kept from the person. Beside the API's fields an item names
// the folder it was in, when the person may see it, and a permission the person
// it is for, so a history reads without asking for each.
func (reader *activityReader) resource(ctx context.Context, row done) (*driveActivityWire, error) {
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
	item := activityItemWire{Name: "items/" + row.fileID, Title: row.title, MimeType: row.mimeType}
	// A folder's sharing changed is the item's changed too, told in the item's
	// history: on the item, naming the folder it came from.
	inherited := reader.item != nil && row.fileID != reader.item.ID
	if inherited {
		// Told by what it did to the item, not where it did nothing to it.
		change, ok, err := reader.then.changeOn(ctx, row, detail)
		if err != nil || !ok {
			return nil, err
		}
		before, after, err := reader.then.did(ctx, change, reader.item.ID)
		if err != nil || before == after {
			return nil, err
		}
		detail = asChange(detail, before, after)
		detail["leafenInherited"] = item
		item = activityItemWire{Name: "items/" + reader.item.ID, Title: reader.item.Name, MimeType: reader.item.MimeType}
	}
	if row.parentTitle.Valid && !inherited {
		held, err := reader.on(ctx, row.parent.String)
		if err != nil {
			return nil, err
		}
		if held.role != "" {
			item.LeafenParent = &activityItemWire{Name: "items/" + row.parent.String, Title: row.parentTitle.String, MimeType: FolderType}
		}
	}
	if err := reader.markDriveRoots(ctx, detail, &item); err != nil {
		return nil, err
	}
	target := activityTargetWire{DriveItem: &item}
	if comment, ok := detail[commentTarget].(map[string]any); ok {
		delete(detail, commentTarget)
		comment["parent"] = item
		target = activityTargetWire{FileComment: comment}
	}
	act := map[string]any{row.action: detail}
	shown := &driveActivityWire{PrimaryActionDetail: act, Actions: []activityActionWire{{Detail: act}}, Targets: []activityTargetWire{target}, Timestamp: row.time}
	// What the drive did itself has no one who did it: the Drive Activity API's
	// system.
	if row.actor.String == "" {
		shown.Actors = []activityActorWire{{System: map[string]any{}}}
		return shown, nil
	}
	known := activityKnownUserWire{PersonName: "people/" + row.actor.String, IsCurrentUser: row.actor.String == reader.person.UserID,
		DisplayName: row.name, EmailAddress: &row.email}
	// Someone from outside the organization who only reads the item has its people by name alone.
	if !sharing && row.actor.String != reader.person.UserID {
		if outside, err := reader.api.isOutside(ctx, reader.person.UserID); err != nil {
			return nil, err
		} else if outside {
			known.EmailAddress = nil
		}
	}
	shown.Actors = []activityActorWire{{User: &activityUserWire{KnownUser: known}}}
	return shown, nil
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
// beside who they are, and a group's name beside the group.
func (reader *activityReader) nameIn(ctx context.Context, permission any) error {
	entry, _ := permission.(map[string]any)
	if group, ok := entry["group"].(map[string]any); ok {
		id, _ := group["name"].(string)
		group["title"] = reader.api.companyGroupName(ctx, strings.TrimPrefix(id, "groups/"))
		return nil
	}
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

// markDriveRoots says of each item an action names that is a shared drive's
// top folder that it is, as the Activity API's driveFolder type does: the
// item it was done to, the folder it is in, and the folders a move names.
func (reader *activityReader) markDriveRoots(ctx context.Context, detail map[string]any, item *activityItemWire) error {
	for _, one := range []*activityItemWire{item, item.LeafenParent} {
		if one == nil {
			continue
		}
		top, err := reader.driveTop(ctx, strings.TrimPrefix(one.Name, "items/"))
		if err != nil {
			return err
		}
		if top {
			one.DriveFolder = &activityDriveFolderWire{Type: "SHARED_DRIVE_ROOT"}
		}
	}
	var items []map[string]any
	for _, kind := range []string{"addedParents", "removedParents"} {
		folders, _ := detail[kind].([]any)
		for _, folder := range folders {
			entry, _ := folder.(map[string]any)
			if named, ok := entry["driveItem"].(map[string]any); ok {
				items = append(items, named)
			}
		}
	}
	for _, named := range items {
		id, _ := named["name"].(string)
		top, err := reader.driveTop(ctx, strings.TrimPrefix(id, "items/"))
		if err != nil {
			return err
		}
		if top {
			named["driveFolder"] = map[string]any{"type": "SHARED_DRIVE_ROOT"}
		}
	}
	return nil
}

// driveTop says whether an item is a shared drive's top folder, each asked once.
func (reader *activityReader) driveTop(ctx context.Context, id string) (bool, error) {
	if top, read := reader.drives[id]; read {
		return top, nil
	}
	var top bool
	if err := reader.q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM drives WHERE id = ?)`, id).Scan(&top); err != nil {
		return false, err
	}
	reader.drives[id] = top
	return top, nil
}
