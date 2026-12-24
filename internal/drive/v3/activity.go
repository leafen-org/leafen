package v3

import (
	"context"
	"database/sql"
	"encoding/json"
)

// What people did to items, answered as Google's Drive Activity API does
// (activity:query): an action's detail, who did it, what it was done to,
// when. Each action is written beside the change it records, in the same
// transaction.

// record writes an action someone did to an item, into the history of the
// drive the item is in — of My Drive, its top folder — and of each other
// place named: for a move across drives, the one it left. The drive's own
// upkeep writes none, but stands in the administrators' log (log.go) as
// everyone does.
func (api *API) record(ctx context.Context, q querier, person member, item *file, action string, detail map[string]any, places ...string) error {
	if err := writeLog(ctx, q, changesLogged(person, item, action, detail)...); err != nil {
		return err
	}
	if person.UserID == "" {
		return nil
	}
	return keepActivity(ctx, q, person.UserID, item, action, detail, places...)
}

// recordMoved writes that an item went from a folder to another by what
// someone did to it otherwise — its ownership given to another puts it in
// their My Drive, taken out of someone's folder it goes to its owner's —, the
// drive's own doing, and told so: to who had it as taken out of where it was,
// to who has it now as put where it is.
func recordMoved(ctx context.Context, q querier, item *file, from, to string) error {
	detail := map[string]any{}
	for kind, id := range map[string]string{"removedParents": from, "addedParents": to} {
		var name string
		if err := q.QueryRowContext(ctx, `SELECT name FROM files WHERE id = ?`, id).Scan(&name); err != nil {
			return err
		}
		detail[kind] = []any{driveItemRef(id, name)}
	}
	// Told in the folder it left too, whose history is read by what was in it; and in the other's My Drive.
	found, err := topOf(ctx, q, to)
	if err != nil {
		return err
	}
	return keepActivity(ctx, q, "", item, "move", detail, found)
}

// keepActivity writes an action into the histories it belongs to, its actor
// "" for the drive itself.
func keepActivity(ctx context.Context, q querier, actor string, item *file, action string, detail map[string]any, places ...string) error {
	text, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	now := Now()
	written, err := q.ExecContext(ctx, `INSERT INTO activities (time, actor_id, file_id, parent_id, drive_id, title, mime_type, action, detail)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, now, nilIfEmpty(actor), item.ID, item.Parent, item.Drive, item.Name, item.MimeType, action, string(text))
	if err != nil {
		return err
	}
	id, err := written.LastInsertId()
	if err != nil {
		return err
	}
	place := item.ID
	if item.Parent.Valid {
		place = item.Parent.String
	}
	if place, err = topOf(ctx, q, place); err != nil {
		return err
	}
	for _, place := range append(places, place) {
		if place == "" {
			continue
		}
		if _, err := q.ExecContext(ctx, `INSERT OR IGNORE INTO activity_places (place_id, time, activity_id) VALUES (?, ?, ?)`, place, now, id); err != nil {
			return err
		}
	}
	return nil
}

// topOf is the top folder of the drive an item is in: the My Drive's, or
// the shared drive's, whose ID is the drive's; "" for one that isn't there.
func topOf(ctx context.Context, q querier, id string) (string, error) {
	var top string
	err := q.QueryRowContext(ctx, `WITH RECURSIVE up(id, parent, depth) AS (SELECT id, parent_id, 0 FROM files WHERE id = ?
		UNION ALL SELECT f.id, f.parent_id, up.depth + 1 FROM up JOIN files f ON f.id = up.parent WHERE up.depth < ?)
		SELECT id FROM up WHERE parent IS NULL`, id, maxDepth).Scan(&top)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return top, err
}

// driveItemRef is an item as the Activity API names one in a detail.
func driveItemRef(id, title string) map[string]any {
	return map[string]any{"driveItem": map[string]any{"name": "items/" + id, "title": title}}
}

// activityRole is a permission's role as the Activity API names it.
func activityRole(role string) string {
	switch role {
	case "owner":
		return "OWNER"
	case "organizer":
		return "ORGANIZER"
	case "fileOrganizer":
		return "FILE_ORGANIZER"
	case "writer":
		return "EDITOR"
	case "commenter":
		return "COMMENTER"
	}
	return "VIEWER"
}

// activityPermission is a permission as a permission change names it. Whom a
// share went to is read of it by the store's SharedWith.
func activityPermission(perm *permission) map[string]any {
	entry := map[string]any{"role": activityRole(perm.role)}
	switch perm.kind {
	case "anyone":
		entry["anyone"] = map[string]any{}
	case "domain":
		entry["domain"] = map[string]any{"name": perm.domain}
	case "group":
		entry["group"] = map[string]any{"name": "groups/" + perm.groupID}
	default:
		if perm.userID != "" {
			entry["user"] = map[string]any{"knownUser": map[string]any{"personName": "people/" + perm.userID}}
		} else {
			entry["user"] = map[string]any{"unknownUser": map[string]any{}, "emailAddress": perm.email}
		}
	}
	return entry
}

// recordComment writes what someone did to a comment on a file, as the
// Activity API's comment action: a post's subtype, and the comment (or the
// reply) it was done to, which the answer's target names.
func (api *API) recordComment(ctx context.Context, q querier, person member, item *file, subtype, commentID, replyID string) error {
	target := replyID
	if target == "" {
		target = commentID
	}
	return api.record(ctx, q, person, item, "comment", map[string]any{"post": map[string]any{"subtype": subtype},
		commentTarget: map[string]any{"legacyCommentId": target, "legacyDiscussionId": commentID}})
}

// commentTarget is where a comment action's detail keeps the comment it is
// about, which the answer gives as its target, not in its detail.
const commentTarget = "fileComment"
