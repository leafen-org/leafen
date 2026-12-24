package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// startPageToken answers changes.getStartPageToken: where a client starts
// reading the change log from now on. It and changes.list answer with the
// records of contracts/drive-changes-wire.json.
func (api *API) startPageToken(response http.ResponseWriter, request *http.Request, person member) {
	if drive := request.URL.Query().Get("driveId"); drive != "" {
		if role, err := api.memberRole(request.Context(), api.store.DB(), person, drive); err != nil || role == "" {
			writeError(response, http.StatusNotFound, "notFound", "Shared drive not found: "+drive)
			return
		}
	}
	next, err := api.nextChange(request.Context())
	if err != nil {
		writeBackendError(response, err)
		return
	}
	fields := request.URL.Query().Get("fields")
	if fields == "" {
		fields = "*"
	}
	writeFields(response, fields, startPageTokenWire{Kind: "drive#startPageToken", StartPageToken: strconv.FormatInt(next, 10)})
}

// listChanges answers changes.list: the changes from the page token on to
// the items the person may see, each with its item as it is now, and an
// item they may no longer see as removed. As in the Drive API, it leaves out
// shared drives unless they are asked for (includeItemsFromAllDrives, or
// driveId for one of them), and the removed ones (includeRemoved) and all
// outside the person's My Drive (restrictToMyDrive) where asked.
//
// Each change is told with its item as it is now, so a page tells an item
// once, at the last of its changes there: told again for each, a client would
// take the same item as often as it changed.
func (api *API) listChanges(response http.ResponseWriter, request *http.Request, person member) {
	values := request.URL.Query()
	from, err := strconv.ParseInt(values.Get("pageToken"), 10, 64)
	if err != nil || from < 1 {
		writeError(response, http.StatusBadRequest, "required", "Required parameter: pageToken")
		return
	}
	size := 100
	if text := values.Get("pageSize"); text != "" {
		parsed, err := strconv.Atoi(text)
		if err != nil || parsed < 1 || parsed > 1000 {
			writeInvalid(response, "Invalid value for pageSize.")
			return
		}
		size = parsed
	}
	ctx := request.Context()
	db := api.store.DB()
	wanted, err := api.changesWanted(ctx, person, values)
	if err != nil {
		writeFailure(response, err)
		return
	}
	rows, err := db.QueryContext(ctx, `SELECT c.change_id, c.change_type, COALESCE(c.file_id, c.drive_id), c.time, COALESCE(c.left_parent, ''),
		COALESCE(c.taken_from, '') FROM changes c WHERE c.change_id >= ? ORDER BY c.change_id LIMIT ?`, from, size+1)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	type entry struct {
		id     int64
		kind   string
		fileID sql.NullString
		when   string
		left   string
		taken  string
	}
	var entries []entry
	for rows.Next() {
		var row entry
		if err := rows.Scan(&row.id, &row.kind, &row.fileID, &row.when, &row.left, &row.taken); err != nil {
			rows.Close()
			writeBackendError(response, err)
			return
		}
		entries = append(entries, row)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		writeBackendError(response, err)
		return
	}
	answer := changeListWire{Kind: "drive#changeList"}
	if len(entries) > size {
		entries = entries[:size]
		answer.NextPageToken = strconv.FormatInt(entries[len(entries)-1].id+1, 10)
	}
	changes, told := []*changeWire{}, map[string]int{}
	seen, held := map[string]bool{}, api.rolesOf(db, person)
	tell := func(id string, change *changeWire) {
		if before, again := told[id]; again {
			changes[before] = nil
		}
		told[id] = len(changes)
		changes = append(changes, change)
	}
	for _, row := range entries {
		if !row.fileID.Valid {
			continue
		}
		if row.kind == "drive" {
			if !wanted.Shared || wanted.Mine || wanted.Drive != "" && wanted.Drive != row.fileID.String {
				continue
			}
			// A shared drive's own change, to its members.
			drive, err := api.loadDrive(ctx, db, person, row.fileID.String)
			switch {
			case err == nil && drive.role != "":
				tell(drive.id, &changeWire{Kind: "drive#change", ChangeType: "drive", DriveID: drive.id, Time: row.when, Drive: drive.resource()})
			case errors.Is(err, sql.ErrNoRows):
				// Deleted, to those who were its members.
				if was, _ := api.wasMember(ctx, db, person, row.fileID.String); was {
					tell(row.fileID.String, &changeWire{Kind: "drive#change", ChangeType: "drive", DriveID: row.fileID.String, Time: row.when, Removed: true})
				}
			case err != nil:
				writeBackendError(response, err)
				return
			}
			continue
		}
		change := &changeWire{Kind: "drive#change", ChangeType: row.kind, FileID: row.fileID.String, Time: row.when, Removed: true}
		item, role, err := api.find(ctx, db, person, row.fileID.String, "reader")
		switch {
		case err == nil:
			if wants, err := wanted.item(ctx, db, person, item); err != nil {
				writeBackendError(response, err)
				return
			} else if !wants {
				continue
			}
			change.Removed = false
			if change.File, err = api.resourceOf(ctx, person, item, role, held); err != nil {
				writeBackendError(response, err)
				return
			}
		case errors.Is(err, errNotFound):
			if !wanted.Removed {
				continue
			}
			if wants, err := wanted.gone(ctx, db, row.fileID.String); err != nil {
				writeBackendError(response, err)
				return
			} else if !wants {
				continue
			}
			// An item the person never saw isn't theirs to hear of.
			if !seen[row.fileID.String] && !api.sawBefore(ctx, person, row.fileID.String, row.left, row.taken) {
				continue
			}
		default:
			writeBackendError(response, err)
			return
		}
		seen[row.fileID.String] = true
		tell(row.fileID.String, change)
	}
	answer.Changes = slices.DeleteFunc(changes, func(change *changeWire) bool { return change == nil })
	// The last page's start for next time is right after the last change it
	// read — never the newest change then, which a change written while the
	// page was read would be past — or, with none read, where it started.
	if answer.NextPageToken == "" {
		next := from
		if len(entries) > 0 {
			next = entries[len(entries)-1].id + 1
		}
		answer.NewStartPageToken = strconv.FormatInt(next, 10)
	}
	fields := values.Get("fields")
	if fields == "" {
		fields = "kind,nextPageToken,newStartPageToken,changes(kind,changeType,fileId,removed,time,file(" + defaultFileFields + "))"
	}
	writeFields(response, fields, answer)
}

// changesWanted is which changes a client asks for.
type changesWanted struct {
	Drive   string `json:"drive,omitempty"`
	Shared  bool   `json:"shared,omitempty"`
	Removed bool   `json:"removed,omitempty"`
	Mine    bool   `json:"mine,omitempty"`
}

// changesWanted reads them from a request's parameters.
func (api *API) changesWanted(ctx context.Context, person member, values url.Values) (changesWanted, error) {
	wanted := changesWanted{Drive: values.Get("driveId"), Shared: values.Get("includeItemsFromAllDrives") == "true",
		Removed: values.Get("includeRemoved") != "false", Mine: values.Get("restrictToMyDrive") == "true"}
	if wanted.Drive == "" {
		return wanted, nil
	}
	if !wanted.Shared {
		return wanted, invalid("The driveId parameter needs includeItemsFromAllDrives.")
	}
	role, err := api.memberRole(ctx, api.store.DB(), person, wanted.Drive)
	if err == nil && role == "" {
		err = &apiError{status: http.StatusNotFound, reason: "notFound", message: "Shared drive not found: " + wanted.Drive}
	}
	return wanted, err
}

// hearsOf says whether a change to an item, or a shared drive, is among them
// and the person's to hear of, as the list gives it; left is the folder a
// move took the item out of, taken whom a permission taken off it reached.
// Whoever a change takes the item, or the drive, from hears of it too.
func (api *API) hearsOf(ctx context.Context, person member, wanted changesWanted, kind, id, left, taken string) (bool, error) {
	db := api.store.DB()
	if kind == "drive" {
		if !wanted.Shared || wanted.Mine || wanted.Drive != "" && wanted.Drive != id {
			return false, nil
		}
		role, err := api.memberRole(ctx, db, person, id)
		if err != nil || role != "" {
			return role != "", err
		}
		return api.wasMember(ctx, db, person, id)
	}
	item, _, err := api.find(ctx, db, person, id, "reader")
	if err == nil {
		return wanted.item(ctx, db, person, item)
	}
	if !errors.Is(err, errNotFound) || !wanted.Removed {
		return false, ignoring(err, errNotFound)
	}
	if person.apps != nil {
		// An app's file gone from who sees apps' files: their screen looks again.
		if app, err := placeOfChanged(ctx, db, id); err != nil || app != "" {
			stands, asked := api.appStandsOf(ctx, person.apps, app, person.UserID)
			return err == nil && asked == nil && (stands.uses || stands.manages), errors.Join(err, asked)
		}
	}
	wants, err := wanted.gone(ctx, db, id)
	return wants && api.sawBefore(ctx, person, id, left, taken), err
}

// sawBefore says whether an item the person no longer sees is one they saw, so its
// removal is theirs to hear of: one they kept something of (wasVisible), in a
// folder they saw it leave (sawIn), or one a permission taken off it gave
// them (taken) — a shared drive's member taken off it, someone a folder was
// shared with by a group or a domain — whose open screens empty.
func (api *API) sawBefore(ctx context.Context, person member, id, left, taken string) bool {
	return api.wasVisible(ctx, person, id) || api.sawIn(ctx, person, left) || api.wasGiven(ctx, person, taken)
}

// sawIn says whether a person saw what was in a folder: they see the folder
// now, or saw it before it went for good. An item taken out of it, which they
// no longer see, is one they hear removed, opened by them or not.
func (api *API) sawIn(ctx context.Context, person member, folder string) bool {
	if folder == "" {
		return false
	}
	held, err := api.rolesOf(api.store.DB(), person).on(ctx, folder)
	if err == nil && held.role != "" {
		return true
	}
	return api.wasVisible(ctx, person, folder)
}

// ignoring is err, nil where it is the one expected.
func ignoring(err, expected error) error {
	if errors.Is(err, expected) {
		return nil
	}
	return err
}

// item says whether an item the person may see is among them.
func (wanted changesWanted) item(ctx context.Context, q querier, person member, item *file) (bool, error) {
	if item.Drive.Valid {
		return wanted.Shared && !wanted.Mine && (wanted.Drive == "" || wanted.Drive == item.Drive.String), nil
	}
	if wanted.Drive != "" {
		return false, nil
	}
	if !wanted.Mine {
		return true, nil
	}
	return holdsFolder(ctx, q, person.rootFolderID, item.ID)
}

// placeOfChanged is the app whose place an item is in, or was as it was
// deleted for good; "" for any other.
func placeOfChanged(ctx context.Context, q querier, id string) (string, error) {
	in, err := idsOf(ctx, q, `SELECT d.app_id FROM (SELECT drive_id FROM files WHERE id = ?1 UNION ALL SELECT drive_id FROM purged_files WHERE id = ?1) f
		JOIN drives d ON d.id = f.drive_id WHERE d.app_id IS NOT NULL LIMIT 1`, id)
	return strings.Join(in, ""), err
}

// gone says whether an item deleted for good, or out of the person's sight, is.
// One of an app's place was never theirs to see here.
func (wanted changesWanted) gone(ctx context.Context, q querier, id string) (bool, error) {
	if app, err := placeOfChanged(ctx, q, id); err != nil || app != "" {
		return false, err
	}
	var drive sql.NullString
	err := q.QueryRowContext(ctx, `SELECT drive_id FROM files WHERE id = ? UNION ALL SELECT drive_id FROM purged_files WHERE id = ? LIMIT 1`, id, id).Scan(&drive)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if drive.Valid {
		return wanted.Shared && !wanted.Mine && (wanted.Drive == "" || wanted.Drive == drive.String), nil
	}
	return wanted.Drive == "", nil
}

// wasVisible says whether an item the person can't see now is one they saw
// before, so its removal is theirs to hear of: one they kept something of —
// they opened, changed, starred or were given it — or, deleted for good, one
// that was theirs or open to them, itself or by a folder it was in, for as
// long as the drive keeps what it was.
func (api *API) wasVisible(ctx context.Context, person member, fileID string) bool {
	db := api.store.DB()
	domains, err := api.domainsOf(ctx, person)
	if err != nil {
		return false
	}
	for id, depth := fileID, 0; id != "" && depth <= folderDepth+1; depth++ {
		var had bool
		if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM file_user_state WHERE file_id = ?1 AND user_id = ?2) OR
			EXISTS (SELECT 1 FROM purged_rows WHERE file_id = ?1 AND source = 'file_user_state' AND json_extract(kept, '$.user_id') = ?2) OR
			EXISTS (SELECT 1 FROM purged_permissions WHERE file_id = ?1 AND (user_id = ?2 OR type = 'domain' AND domain IN (SELECT value FROM json_each(?3))))`,
			id, person.UserID, domains).Scan(&had); err != nil || had {
			return had
		}
		var owner, parent sql.NullString
		var closed bool
		err := db.QueryRowContext(ctx, `SELECT owner_id, parent_id, inherited_permissions_disabled FROM purged_files WHERE id = ?`, id).
			Scan(&owner, &parent, &closed)
		if errors.Is(err, sql.ErrNoRows) && depth > 0 {
			// The folder it was in is still there.
			held, err := api.rolesOf(db, person).on(ctx, id)
			return err == nil && held.role != ""
		}
		if err != nil || owner.String == person.UserID {
			return err == nil
		}
		if closed {
			return false
		}
		id = parent.String
	}
	return false
}

// nextChange is the number the next change to the drive will have.
func (api *API) nextChange(ctx context.Context) (int64, error) {
	var last sql.NullInt64
	err := api.store.DB().QueryRowContext(ctx, `SELECT MAX(change_id) FROM changes`).Scan(&last)
	return last.Int64 + 1, err
}
