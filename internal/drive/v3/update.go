package v3

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"leafen.org/leafen/internal/drive/store"
)

// updateFile answers files.update without content: what the item is
// called and says, its color, the person's star and when they saw it, and
// moving it (addParents and removeParents).
func (api *API) updateFile(response http.ResponseWriter, request *http.Request, person member) {
	var wanted metadata
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	id := request.PathValue("fileId")
	ctx := request.Context()
	if err := api.takeThumbnail(ctx, &wanted, id, nil); err != nil {
		writeFailure(response, err)
		return
	}
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	defer tx.Rollback()
	item, role, err := api.find(ctx, tx, person, id, "reader")
	if !api.answerFind(response, id, err) {
		return
	}
	values := request.URL.Query()
	if person.run != nil && person.run.Guest != nil {
		if err := guestMay(wanted, values.Get("removeParents")); err != nil {
			writeFailure(response, err)
			return
		}
		if !atLeast(role, "writer") {
			writeNotFound(response, id)
			return
		}
	}
	if err := api.applyUpdate(ctx, tx, person, item, role, wanted, values.Get("addParents"), values.Get("removeParents"), nil); err != nil {
		writeFailure(response, err)
		return
	}
	if err := tx.Commit(); err != nil {
		writeBackendError(response, err)
		return
	}
	// What a guest's run just changed is answered though it is theirs no more, as one put in the trash.
	api.answerUpdated(response, request, person.whole(), item.ID, wanted)
}

// answerUpdated answers an item as a write left it. One taken out of the
// folder that let the person in, or restored to its shared drive's top as
// that folder is in the trash too, is out of their reach by it: what they had
// of it, its name and kind, is all there is to answer.
func (api *API) answerUpdated(response http.ResponseWriter, request *http.Request, person member, id string, wanted metadata) {
	ctx, db, values := request.Context(), api.store.DB(), request.URL.Query()
	if values.Get("removeParents") != "" && values.Get("addParents") == "" || wanted.Trashed != nil && !*wanted.Trashed {
		if _, _, err := api.find(ctx, db, person, id, "reader"); errors.Is(err, errNotFound) {
			if item, err := loadFile(ctx, db, person, id); err == nil {
				fields := values.Get("fields")
				if fields == "" {
					fields = defaultFileFields
				}
				writeFields(response, fields, item.named())
				return
			}
		}
	}
	api.answerFile(response, request, person, id, http.StatusOK)
}

// applyUpdate writes what a client changes of an item, and its new content
// when it has some. An app opens the item to no one by it (opensNoMore).
func (api *API) applyUpdate(ctx context.Context, q querier, person member, item *file, role string, wanted metadata,
	addParents, removeParents string, body *content) error {
	if person.App.ID == "" {
		return api.writeUpdate(ctx, q, person, item, role, wanted, addParents, removeParents, body)
	}
	return api.opensNoMore(ctx, q, person, item, func() error {
		return api.writeUpdate(ctx, q, person, item, role, wanted, addParents, removeParents, body)
	})
}

func (api *API) writeUpdate(ctx context.Context, q querier, person member, item *file, role string, wanted metadata,
	addParents, removeParents string, body *content) error {
	writer := atLeast(role, "writer")
	needWriter := func() error {
		if !writer {
			return forbidden("insufficientFilePermissions", "The user does not have sufficient permissions for this file.")
		}
		return nil
	}
	if err := wanted.describe(); err != nil {
		return err
	}
	changed := false
	var sets []string
	var args []any
	set := func(column string, value any) {
		sets = append(sets, column+" = ?")
		args = append(args, value)
	}
	if err := api.lockAsked(ctx, q, person, item, role, wanted); err != nil {
		return err
	}
	if wanted.Trashed != nil && *wanted.Trashed != item.Trashed {
		var err error
		if *wanted.Trashed {
			err = api.trash(ctx, q, person, item, role)
		} else {
			err = api.untrash(ctx, q, person, item, role)
		}
		if err != nil {
			return err
		}
	}
	if locked, _ := item.locked(); locked && wanted.ContentRestrictions == nil &&
		(wanted.Name != nil || wanted.Description != nil || body != nil || wanted.MimeType != nil) {
		return forbidden("insufficientFilePermissions", "The item is locked; unlock it to change it.")
	}
	if item.isDriveTop() && (wanted.Name != nil || addParents != "" || removeParents != "" || body != nil) {
		return forbidden("cannotModifyRootItem", "A shared drive's top folder changes through the drives resource.")
	}
	if wanted.MimeType != nil && *wanted.MimeType != item.MimeType {
		if item.isFolder() || item.isShortcut() || googleEditorType(*wanted.MimeType) ||
			*wanted.MimeType == FolderType || *wanted.MimeType == ShortcutType {
			return invalid("The item's MIME type can't be changed to " + *wanted.MimeType + ".")
		}
		if err := needWriter(); err != nil {
			return err
		}
		set("mime_type", *wanted.MimeType)
		changed = true
	}
	if wanted.Name != nil {
		wanted.Name = new(nameOr(*wanted.Name, item.MimeType))
	}
	if wanted.Name != nil && *wanted.Name != item.Name {
		if err := needWriter(); err != nil {
			return err
		}
		set("name", *wanted.Name)
		set("name_key", store.NameKey(*wanted.Name))
		changed = true
		renamed := *item
		renamed.Name = *wanted.Name
		if err := api.record(ctx, q, person, &renamed, "rename", map[string]any{"oldTitle": item.Name, "newTitle": *wanted.Name}); err != nil {
			return err
		}
	}
	// The same words given without formatting leave the formatting they have.
	if wanted.Description != nil && (*wanted.Description != item.Description || wanted.LeafenDescription != nil && wanted.formatted != item.DescriptionLines) {
		if err := needWriter(); err != nil {
			return err
		}
		set("description", *wanted.Description)
		set("description_lines", wanted.formatted)
		changed = true
	}
	if wanted.FolderColorRgb != nil {
		if !item.isFolder() {
			return invalid("Only a folder has a color.")
		}
		color, ok := folderColor(*wanted.FolderColorRgb)
		if !ok {
			return invalid("Invalid value for folderColorRgb.")
		}
		// A person's own, as a star is: whoever sees the folder gives it one, and no one else sees which.
		if err := keepState(ctx, q, item.ID, person.UserID, "folder_color_rgb", color); err != nil {
			return err
		}
	}
	wanted.AppProperties = body.localeAmong(wanted.AppProperties, item.AppProperties)
	for column, changes := range map[string]map[string]*string{"properties": wanted.Properties, "app_properties": wanted.AppProperties} {
		if len(changes) == 0 {
			continue
		}
		if err := needWriter(); err != nil {
			return err
		}
		kept := item.Properties
		if column == "app_properties" {
			kept = item.AppProperties
		}
		merged, err := mergeProperties(kept, changes)
		if err != nil {
			return err
		}
		if err := api.mayName(ctx, q, person, kept, changes); err != nil {
			return err
		}
		set(column, merged)
	}
	limits, limited, err := limitColumns(item, role, wanted)
	if err != nil {
		return err
	}
	for _, column := range limits {
		set(column.name, boolInt(column.value))
	}
	// What limits who may take an item or share it is a change of it, as a share is (sharingModified).
	changed = changed || limited
	if limited && item.Owner.String == person.UserID {
		// Nor does it go back where others would open it by a folder (trash_back.go).
		if err := forgetPlace(ctx, q, item.ID); err != nil {
			return err
		}
	}
	now := Now()
	modified := now
	if wanted.ModifiedTime != nil {
		var err error
		if modified, err = writeTime(*wanted.ModifiedTime); err != nil {
			return err
		}
		if err := needWriter(); err != nil {
			return err
		}
		set("modified_time", modified)
	}
	if body != nil {
		if item.isFolder() || item.isShortcut() {
			return invalid("A folder or a shortcut has no content.")
		}
		if err := needWriter(); err != nil {
			return err
		}
		revision := NewID()
		mimeType := item.MimeType
		if wanted.MimeType != nil {
			mimeType = *wanted.MimeType
		}
		if err := insertRevision(ctx, q, revision, item.ID, person, mimeType, body, modified); err != nil {
			return err
		}
		if err := wanted.keeps(ctx, q, item.ID, revision); err != nil {
			return err
		}
		set("size", body.size)
		set("md5_checksum", body.md5)
		set("sha256_checksum", body.sha256)
		set("head_revision_id", revision)
		changed = true
		if err := api.record(ctx, q, person, item, "edit", map[string]any{}); err != nil {
			return err
		}
		if err := api.contentChanged(ctx, q, item); err != nil {
			return err
		}
		if err := api.tellEdits(ctx, q, person, item); err != nil {
			return err
		}
	}
	// The folder the item left, whose viewers hear it removed if they no longer see it.
	left := ""
	if addParents != "" || removeParents != "" {
		var err error
		if left, err = api.move(ctx, q, person, item, role, addParents, removeParents); err != nil {
			return err
		}
		if person.run != nil {
			if err := settleInPlace(ctx, q, item); err != nil {
				return err
			}
		}
	}
	if changed {
		if wanted.ModifiedTime == nil {
			set("modified_time", now)
		}
		set("last_modifying_user_id", person.UserID)
		if err := keepState(ctx, q, item.ID, person.UserID, "modified_by_me_time", now); err != nil {
			return err
		}
	}
	if len(sets) > 0 {
		args = append(args, item.ID)
		if _, err := q.ExecContext(ctx, `UPDATE files SET `+strings.Join(sets, ", ")+` WHERE id = ?`, args...); err != nil {
			return err
		}
	}
	if _, named := wanted.AppProperties[localeProperty]; named {
		// The current version is the file as it is now.
		if _, err := q.ExecContext(ctx, `UPDATE revisions SET locale = `+localeOfFile+` WHERE id = (SELECT head_revision_id FROM files WHERE id = ?)`,
			item.ID, item.ID); err != nil {
			return err
		}
	}
	hinted := wanted.ContentHints != nil && wanted.ContentHints.IndexableText != nil
	if hinted {
		if err := needWriter(); err != nil {
			return err
		}
		if err := wanted.keepHint(ctx, q, item.ID); err != nil {
			return err
		}
	}
	// A picture of the file as it now is changes nothing of the file itself.
	if wanted.thumbnail.key != "" {
		if err := needWriter(); err != nil {
			return err
		}
		if err := keepThumbnail(ctx, q, item.ID, wanted.thumbnail); err != nil {
			return err
		}
	}
	if wanted.Starred != nil {
		if err := keepState(ctx, q, item.ID, person.UserID, "starred", boolInt(*wanted.Starred)); err != nil {
			return err
		}
	}
	if wanted.ViewedByMeTime != nil {
		viewed, err := writeTime(*wanted.ViewedByMeTime)
		if err != nil {
			return err
		}
		if err := keepState(ctx, q, item.ID, person.UserID, "viewed_by_me_time", viewed); err != nil {
			return err
		}
		api.saw(person, item, eventView, nil)
		if _, err := api.comeBack(ctx, q, person, item); err != nil {
			return err
		}
	}
	if wanted.SpamByMe != nil {
		// Put in by reporting it (reportFile); taken out as no spam here.
		if *wanted.SpamByMe {
			return invalid("An item goes in spam as it is reported.")
		}
		if err := keepState(ctx, q, item.ID, person.UserID, "spam_time", nil); err != nil {
			return err
		}
	}
	if wanted.RemovedByMe != nil {
		if role == "owner" || item.Drive.Valid {
			return forbidden("insufficientFilePermissions", "Only an item someone else shared can be removed from the person's views.")
		}
		if *wanted.RemovedByMe {
			if err := keepState(ctx, q, item.ID, person.UserID, "removed", 1); err != nil {
				return err
			}
		} else if item.Removed {
			if _, err := api.comeBack(ctx, q, person, item); err != nil {
				return err
			}
		}
	}
	if wanted.LeafenUnsuggested != nil {
		if err := keepState(ctx, q, item.ID, person.UserID, "unsuggested", boolInt(*wanted.LeafenUnsuggested)); err != nil {
			return err
		}
	}
	if len(sets) > 0 || hinted || wanted.Starred != nil || wanted.FolderColorRgb != nil || wanted.ViewedByMeTime != nil || wanted.RemovedByMe != nil ||
		wanted.SpamByMe != nil || addParents != "" || removeParents != "" || wanted.ContentRestrictions != nil {
		return noteChangeLeaving(ctx, q, item.ID, left)
	}
	return nil
}

// comeBack puts an item someone else shared back in the person's views as
// they open it, or undo taking it out. One shared with them itself is in Shared
// with me, dated now: one they removed, and one they came to by a link. One
// they see through a folder has no place there: removed, it is found again by a
// search and in Recent. It answers whether it put it back.
func (api *API) comeBack(ctx context.Context, q querier, person member, item *file) (bool, error) {
	if !item.Owner.Valid || item.Owner.String == person.UserID || item.Drive.Valid || !item.Removed && item.SharedAt.Valid {
		return false, nil
	}
	groups, err := api.groupsOf(ctx, q, person)
	if err != nil {
		return false, err
	}
	var itself bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM permissions p WHERE p.file_id = ? AND
		(`+theirs+` OR p.type IN ('anyone', 'domain')))`, item.ID, person.UserID, groups).Scan(&itself); err != nil {
		return false, err
	}
	if item.Removed {
		if err := keepState(ctx, q, item.ID, person.UserID, "removed", 0); err != nil {
			return false, err
		}
	}
	if itself {
		if err := keepState(ctx, q, item.ID, person.UserID, "shared_with_me_time", Now()); err != nil {
			return false, err
		}
	}
	return item.Removed || itself, nil
}
