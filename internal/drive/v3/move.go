package v3

import (
	"context"
	"database/sql"
	"errors"
	"strings"
)

// move puts an item in another folder. An item has one folder: a request
// that would leave it in two is refused, as the Drive API refuses it, and one
// taken out of its folder goes to its owner's My Drive. In a person's drive the
// owner moves an item, and whoever edits the folder it is in; others add a
// shortcut. In a shared drive its managers and content managers do, and only
// its managers move one out of it. A file goes into a shared drive with
// whoever may add to it, a folder with its managers alone (errIntoDrive). It
// answers the folder the item left, "" where it stayed.
func (api *API) move(ctx context.Context, q querier, person member, item *file, role, addParents, removeParents string) (string, error) {
	adding := splitIDs(addParents)
	removing := splitIDs(removeParents)
	if len(adding) > 1 {
		return "", forbidden("cannotAddParent", "Increasing the number of parents is not allowed.")
	}
	if len(adding) == 1 && len(removing) == 0 {
		unseen, err := api.inUnseenFolder(ctx, q, person, item)
		if err != nil {
			return "", err
		}
		// An app names the folder a file of its goes in, and no more.
		if unseen || person.run != nil && item.Parent.Valid {
			removing = []string{item.Parent.String}
		}
	}
	current := ""
	if item.Parent.Valid {
		current = item.Parent.String
	}
	// A folder named that it isn't in — the list asked from was read before
	// it went elsewhere — has nothing of it to take out: moved, it goes from
	// where it is now, by what the person may do there.
	elsewhere := false
	for _, id := range removing {
		if id == "root" {
			id = person.rootFolderID
		}
		elsewhere = elsewhere || id != current
	}
	switch {
	case len(adding) == 0 && len(removing) == 0:
		return "", nil
	case len(adding) == 0 && elsewhere:
		return "", nil
	case len(removing) == 0:
		return "", forbidden("cannotAddParent", "Increasing the number of parents is not allowed.")
	case item.ID == person.rootFolderID || !item.Parent.Valid:
		return "", forbidden("cannotMoveRootFolder", "My Drive can't be moved.")
	}
	var parent *file
	var err error
	if len(adding) == 0 {
		parent, err = api.ownersDrive(ctx, q, person, item)
	} else {
		parent, err = api.parentFor(ctx, q, person, adding)
	}
	if err != nil {
		return "", err
	}
	// The owner moves an item in My Drive, and an editor of the folder it is
	// in; into a shared drive, an editor where the organization lets editors.
	may, err := api.rolesOf(q, person).manages(ctx, item, role)
	if err != nil {
		return "", err
	}
	if !may {
		allowed := false
		switch {
		case item.Drive.Valid || role != "writer":
		case parent.Drive.Valid:
			allowed, err = api.editorsMoveIntoSharedDrives(ctx, person.UserID)
		case !item.Trashed:
			if allowed, err = api.editsFolderOf(ctx, q, person, item); allowed && !item.WritersCanShare {
				allowed, err = api.opensToNoOneBy(ctx, q, person, item, parent)
			}
		}
		if err != nil {
			return "", err
		}
		if !allowed {
			return "", forbidden("insufficientFilePermissions", "Only the owner, or an editor of the folder it is in, can move this item.")
		}
	}
	if parent.ID == current {
		return "", nil
	}
	if item.Drive.Valid && parent.Drive != item.Drive && !takesOut(item, role) {
		return "", errOutOfDrive
	}
	if item.isFolder() && parent.Drive.Valid && parent.Drive != item.Drive {
		there, err := api.role(ctx, q, person, parent)
		if err != nil {
			return "", err
		}
		if !bringsFolders(parent, there) {
			return "", errIntoDrive
		}
	}
	if err := api.oneMoreIn(ctx, q, parent); err != nil {
		return "", err
	}
	if parent.Drive.Valid && parent.Drive != item.Drive {
		if err := api.oneMoreOf(ctx, q, "", parent.Drive.String); err != nil {
			return "", err
		}
	}
	if item.isFolder() {
		// A folder can't go into itself or a folder inside it: the walk from
		// the new folder up reaches the drive's top without meeting it, which a
		// folder as deep as folders go always does.
		at := sql.NullString{String: parent.ID, Valid: true}
		for depth := 0; at.Valid; depth++ {
			if at.String == item.ID {
				return "", invalid("A folder can't be moved into itself or a folder inside it.")
			}
			if depth > maxDepth {
				return "", tooDeep(parent)
			}
			if err := q.QueryRowContext(ctx, `SELECT parent_id FROM files WHERE id = ?`, at.String).Scan(&at); err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					break
				}
				return "", err
			}
		}
		// Nor where it, or a folder in it, would be deeper than folders go.
		height, err := heightOf(ctx, q, item.ID)
		if err != nil {
			return "", err
		}
		if err := fitsBelow(ctx, q, parent, height); err != nil {
			return "", err
		}
	}
	// What a folder holds moves with it, and into a shared drive it stops
	// being its owners': each item someone else owns must be one the mover
	// could move there on its own — as an editor, where the organization lets
	// editors move files into shared drives — or the folder stays where it is.
	if item.isFolder() && !item.Drive.Valid && parent.Drive.Valid {
		if err := api.othersMayGo(ctx, q, person, item); err != nil {
			return "", err
		}
	}
	// Taken out of someone's folder by them, it lands in its owner's My Drive
	// unorganized, as the search calls it; any other move organizes it.
	unorganized := len(adding) == 0 && item.Owner.Valid && item.Owner.String != person.UserID
	if _, err := q.ExecContext(ctx, `UPDATE files SET parent_id = ?, unorganized = ? WHERE id = ?`, parent.ID, boolInt(unorganized), item.ID); err != nil {
		return "", err
	}
	var before string
	_ = q.QueryRowContext(ctx, `SELECT name FROM files WHERE id = ?`, current).Scan(&before)
	left, err := topOf(ctx, q, current)
	if err != nil {
		return "", err
	}
	moved := *item
	moved.Parent = sql.NullString{String: parent.ID, Valid: true}
	detail := map[string]any{"addedParents": []any{driveItemRef(parent.ID, parent.Name)}, "removedParents": []any{driveItemRef(current, before)}}
	if unorganized {
		// Where it goes isn't the person's doing but the drive's, and both are told of
		// it: taken out, in the folder; put in, in its owner's My Drive.
		if err := writeLog(ctx, q, changesLogged(person, &moved, "move", detail)...); err != nil {
			return "", err
		}
		if err := recordMoved(ctx, q, item, current, parent.ID); err != nil {
			return "", err
		}
	} else if err := api.record(ctx, q, person, &moved, "move", detail, left); err != nil {
		return "", err
	}
	if parent.Drive == item.Drive {
		return current, nil
	}
	// Across drives: into a shared drive the item and all it holds become
	// the drive's; out of one, they become the person's who moved them.
	if !item.Drive.Valid && role != "owner" {
		// The organization may let editors move files into shared drives too.
		allowed, err := api.editorsMoveIntoSharedDrives(ctx, person.UserID)
		if err != nil {
			return "", err
		}
		if role != "writer" || !allowed {
			return "", forbidden("insufficientFilePermissions", "Only the owner can move this item into a shared drive.")
		}
	}
	var owner any
	if !parent.Drive.Valid {
		owner = person.UserID
	}
	const inside = `WITH RECURSIVE inside(id) AS (SELECT ? UNION SELECT f.id FROM files f JOIN inside ON f.parent_id = inside.id) `
	if _, err = q.ExecContext(ctx, inside+`UPDATE files SET drive_id = ?, owner_id = ?, version = version + 1 WHERE id IN (SELECT id FROM inside)`,
		item.ID, parent.Drive, owner); err != nil {
		return "", err
	}
	if err := rolesAcross(ctx, q, item, parent); err != nil {
		return "", err
	}
	if err := api.classify(ctx, q, parent.Drive.String, person.UserID, inside+`SELECT id FROM inside`, item.ID); err != nil {
		return "", err
	}
	// What it holds changed hands too: each is a change of its own.
	_, err = q.ExecContext(ctx, inside+`INSERT INTO changes (change_type, file_id, removed, time) SELECT 'file', id, 0, ? FROM inside WHERE id <> ?`,
		item.ID, Now(), item.ID)
	return current, err
}

// errOutOfDrive refuses taking an item out of its shared drive to someone who
// doesn't manage the drive (takesOut).
var errOutOfDrive = forbidden("insufficientFilePermissions", "Only a manager of the shared drive can move this item out of it.")

// errIntoDrive refuses moving a folder into a shared drive to someone who
// doesn't manage the drive (bringsFolders).
var errIntoDrive = forbidden("insufficientFilePermissions", "Only a manager of the shared drive can move a folder into it: "+
	"what the folder holds becomes the drive's, and only its managers can take it out again. "+
	"Ask one of its managers to move it, or move the files in it instead, into a new folder made there.")

// rolesAcross keeps what the editors of a folder may do as it goes between a
// person's drive and a shared one, with those in it. An editor of a person's
// folder also moves and takes out what it holds, which in a shared drive its
// content managers do: so they are, as the drive's manager brings the folder
// in. Out of a shared drive a content manager is an editor again.
func rolesAcross(ctx context.Context, q querier, item, parent *file) error {
	from, to, folders := "fileOrganizer", "writer", ""
	if parent.Drive.Valid {
		if item.Drive.Valid || !item.isFolder() {
			return nil
		}
		from, to, folders = to, from, ` AND type <> 'anyone' AND file_id IN (SELECT id FROM files WHERE mime_type = '`+FolderType+`')`
	}
	_, err := q.ExecContext(ctx, `WITH RECURSIVE inside(id) AS (SELECT ? UNION SELECT f.id FROM files f JOIN inside ON f.parent_id = inside.id)
		UPDATE permissions SET role = ? WHERE role = ? AND file_id IN (SELECT id FROM inside)`+folders, item.ID, to, from)
	return err
}

// ownersDrive is where an item taken out of its folder goes: its owner's My
// Drive. What is there already, or in a shared drive, needs another folder.
func (api *API) ownersDrive(ctx context.Context, q querier, person member, item *file) (*file, error) {
	home, err := api.homeOf(ctx, q, item)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (item.Drive.Valid || home == item.Parent.String) {
		return nil, invalid("An item needs a folder; move it to another instead.")
	}
	if err != nil {
		return nil, err
	}
	return loadFile(ctx, q, person, home)
}

// editsFolderOf says whether a person edits the folder an item is in.
func (api *API) editsFolderOf(ctx context.Context, q querier, person member, item *file) (bool, error) {
	folder, err := loadFile(ctx, q, person, item.Parent.String)
	if err != nil {
		return false, err
	}
	role, err := api.role(ctx, q, person, folder)
	return atLeast(role, "writer"), err
}

// opensToNoOneBy says whether an item would open to no one besides the person
// more than now in another folder. An editor whom its owner keeps from sharing
// an item moves it only so: a folder others open would share it all the same.
func (api *API) opensToNoOneBy(ctx context.Context, q querier, person member, item, folder *file) (bool, error) {
	before, err := api.permissionsOf(ctx, q, item)
	if err != nil {
		return false, err
	}
	there := *item
	there.Parent = sql.NullString{String: folder.ID, Valid: true}
	after, err := api.permissionsOf(ctx, q, &there)
	return err == nil && len(openedBetween(person, before, after)) == 0, err
}

// othersMayGo refuses moving a folder into a shared drive while it holds an
// item someone else owns that the mover couldn't move there on its own.
func (api *API) othersMayGo(ctx context.Context, q querier, person member, folder *file) error {
	rows, err := q.QueryContext(ctx, `WITH RECURSIVE inside(id) AS (SELECT id FROM files WHERE parent_id = ?
		UNION SELECT f.id FROM files f JOIN inside ON f.parent_id = inside.id)
		SELECT id FROM files WHERE id IN (SELECT id FROM inside) AND owner_id IS NOT NULL AND owner_id != ?`, folder.ID, person.UserID)
	if err != nil {
		return err
	}
	var others []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		others = append(others, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(others) == 0 {
		return err
	}
	refused := forbidden("insufficientFilePermissions",
		"This folder holds items other people own, which only their owners can move into a shared drive.")
	allowed, err := api.editorsMoveIntoSharedDrives(ctx, person.UserID)
	if err != nil || !allowed {
		if err == nil {
			err = refused
		}
		return err
	}
	for _, id := range others {
		other, err := loadFile(ctx, q, person, id)
		if err != nil {
			return err
		}
		role, err := api.role(ctx, q, person, other)
		if err != nil {
			return err
		}
		if !atLeast(role, "writer") {
			return refused
		}
	}
	return nil
}

func splitIDs(text string) []string {
	var ids []string
	for _, id := range strings.Split(text, ",") {
		if id = strings.TrimSpace(id); id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

// inUnseenFolder says whether an item is the person's own in a folder they
// don't see — its sharing taken from them, or gone where they can't follow
// —, which shows them no folder (resourceOf) and is in their My Drive,
// unorganized (query_terms.go). Put in a folder of theirs, it leaves that
// one: so a move names none to take it out of.
func (api *API) inUnseenFolder(ctx context.Context, q querier, person member, item *file) (bool, error) {
	if !item.Parent.Valid || !item.Owner.Valid || item.Owner.String != person.UserID || item.ParentOwner.String == person.UserID {
		return false, nil
	}
	above, err := api.rolesOf(q, person).on(ctx, item.Parent.String)
	return above.role == "", err
}
