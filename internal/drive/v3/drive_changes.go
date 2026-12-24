package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
)

// What changes a shared drive: its name, theme and settings, and what its
// history says of them; hiding it from one's lists; and deleting it.

func setHidden(ctx context.Context, q querier, driveID, userID string, hidden bool) error {
	_, err := q.ExecContext(ctx, `INSERT INTO drive_user_state (drive_id, user_id, hidden) VALUES (?, ?, ?)
		ON CONFLICT (drive_id, user_id) DO UPDATE SET hidden = excluded.hidden`, driveID, userID, boolInt(hidden))
	return err
}

// recordDriveChange writes in a shared drive's history what a change of it
// did, against what it was: its name, and its settings as the Activity API's
// settingsChange names them — who may copy its files more finely than that
// says, in leafenWho.
func (api *API) recordDriveChange(ctx context.Context, q querier, person member, before *driveRow) error {
	after, err := api.loadDrive(ctx, q, person, before.id)
	if err != nil {
		return err
	}
	top, err := loadFile(ctx, q, person, before.id)
	if err != nil {
		return err
	}
	if before.name != after.name {
		if err := api.record(ctx, q, person, top, "rename", map[string]any{"oldTitle": before.name, "newTitle": after.name}); err != nil {
			return err
		}
	}
	changes := []any{}
	changed := func(feature string, was, is bool, more map[string]any) {
		if was == is && more == nil {
			return
		}
		change := map[string]any{"feature": feature, "newRestriction": "UNRESTRICTED"}
		if is {
			change["newRestriction"] = "FULLY_RESTRICTED"
		}
		for name, value := range more {
			change[name] = value
		}
		changes = append(changes, change)
	}
	changed("SHARING_OUTSIDE_DOMAIN", before.domainOnly, after.domainOnly, nil)
	changed("DIRECT_SHARING", before.membersOnly, after.membersOnly, nil)
	changed("FILE_ORGANIZER_CAN_SHARE_FOLDERS", before.foldersOrganizer, after.foldersOrganizer, nil)
	if was, is := before.copiers(), after.copiers(); was != is {
		changed("ITEM_DUPLICATION", was != "everyone", is != "everyone", map[string]any{"leafenWho": is})
	}
	if len(changes) == 0 {
		return nil
	}
	return api.record(ctx, q, person, top, "settingsChange", map[string]any{"restrictionChanges": changes})
}

// updateDrive answers drives.update: the name, the theme, and the
// restrictions an organizer may change (not those the administrator keeps).
func (api *API) updateDrive(response http.ResponseWriter, request *http.Request, person member) {
	var wanted driveChangeWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	id := request.PathValue("driveId")
	ctx := request.Context()
	db := api.store.DB()
	row, err := api.loadDrive(ctx, db, person, id)
	if errors.Is(err, sql.ErrNoRows) || err == nil && row.role == "" {
		writeError(response, http.StatusNotFound, "notFound", "Shared drive not found: "+id)
		return
	}
	if err != nil {
		writeBackendError(response, err)
		return
	}
	if row.role != "organizer" {
		writeForbidden(response, "insufficientFilePermissions", "Only a manager of the shared drive can change it.")
		return
	}
	sets, args := []string{}, []any{}
	if wanted.Name != nil {
		if blankName(*wanted.Name) {
			writeInvalid(response, "A shared drive needs a name.")
			return
		}
		sets, args = append(sets, "name = ?"), append(args, strings.TrimSpace(*wanted.Name))
	}
	var picture *themePicture
	if wanted.BackgroundImageFile != nil {
		if wanted.ThemeID != nil {
			writeInvalid(response, "A theme and a background image can't be set at once.")
			return
		}
		if picture, err = api.cutPicture(ctx, person, *wanted.BackgroundImageFile); err != nil {
			if !api.answerRefused(response, wanted.BackgroundImageFile.ID, err) {
				return
			}
		}
	}
	if wanted.ThemeID != nil {
		if _, ok := driveThemes[*wanted.ThemeID]; !ok {
			writeInvalid(response, "Invalid value for themeId.")
			return
		}
		sets, args = append(sets, "theme_id = ?", "color_rgb = NULL"), append(args, *wanted.ThemeID)
	}
	if picture != nil {
		sets, args = append(sets, "color_rgb = ?"), append(args, picture.color)
	}
	if wanted.ColorRgb != nil {
		if !colorPattern.MatchString(*wanted.ColorRgb) {
			writeInvalid(response, "Invalid value for colorRgb.")
			return
		}
		sets, args = append(sets, "color_rgb = ?"), append(args, strings.ToLower(*wanted.ColorRgb))
	}
	if r := wanted.Restrictions; r != nil {
		if row.adminManaged {
			writeForbidden(response, "insufficientFilePermissions", "The administrator keeps this shared drive's settings.")
			return
		}
		for column, value := range map[string]*bool{"copy_requires_writer_permission": r.CopyRequiresWriterPermission,
			"domain_users_only": r.DomainUsersOnly, "drive_members_only": r.DriveMembersOnly,
			"sharing_folders_requires_organizer_permission": r.SharingFoldersRequiresOrganizerPermission} {
			if value != nil {
				sets, args = append(sets, column+" = ?"), append(args, boolInt(*value))
			}
		}
		if d := r.DownloadRestriction; d != nil && d.RestrictedForWriters != nil {
			sets, args = append(sets, "download_restriction = ?"), append(args, driveDownloads(*d.RestrictedForWriters))
			if *d.RestrictedForWriters && r.CopyRequiresWriterPermission == nil {
				// Kept from its writers, it is kept from its readers too, and
				// stays so once writers may again.
				sets = append(sets, "copy_requires_writer_permission = 1")
			}
		}
		if d := r.DownloadRestriction; d != nil && d.RestrictedForReaders != nil && r.CopyRequiresWriterPermission == nil &&
			!(d.RestrictedForWriters != nil && *d.RestrictedForWriters) {
			sets, args = append(sets, "copy_requires_writer_permission = ?"), append(args, boolInt(*d.RestrictedForReaders))
		}
	}
	if len(sets) > 0 {
		if err := inTransaction(ctx, db, func(tx querier) error {
			if _, err := tx.ExecContext(ctx, `UPDATE drives SET `+strings.Join(sets, ", ")+` WHERE id = ?`, append(args, id)...); err != nil {
				return err
			}
			if wanted.Name != nil {
				if _, err := tx.ExecContext(ctx, `UPDATE files SET name = ? WHERE id = ?`, strings.TrimSpace(*wanted.Name), id); err != nil {
					return err
				}
			}
			if err := api.recordDriveChange(ctx, tx, person, row); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO changes (change_type, drive_id, removed, time) VALUES ('drive', ?, 0, ?)`, id, Now()); err != nil {
				return err
			}
			return keepPicture(ctx, tx, id, picture, wanted.ThemeID != nil || wanted.ColorRgb != nil)
		}); err != nil {
			writeBackendError(response, err)
			return
		}
	}
	if wanted.Hidden != nil {
		if err := setHidden(ctx, db, id, person.UserID, *wanted.Hidden); err != nil {
			writeBackendError(response, err)
			return
		}
	}
	api.answerDrive(response, request, person, id)
}

func (api *API) hideDrive(hidden bool) func(http.ResponseWriter, *http.Request, member) {
	return func(response http.ResponseWriter, request *http.Request, person member) {
		id := request.PathValue("driveId")
		row, err := api.loadDrive(request.Context(), api.store.DB(), person, id)
		if errors.Is(err, sql.ErrNoRows) || err == nil && row.role == "" {
			writeError(response, http.StatusNotFound, "notFound", "Shared drive not found: "+id)
			return
		}
		if err == nil {
			err = setHidden(request.Context(), api.store.DB(), id, person.UserID, hidden)
		}
		if err != nil {
			writeBackendError(response, err)
			return
		}
		api.answerDrive(response, request, person, id)
	}
}

// deleteDrive answers drives.delete: an organizer deletes an empty shared
// drive (one with items needs them moved or deleted first). It is kept,
// deleted, for the administrator to bring back.
func (api *API) deleteDrive(response http.ResponseWriter, request *http.Request, person member) {
	id := request.PathValue("driveId")
	ctx := request.Context()
	db := api.store.DB()
	if err := api.driveDeletable(ctx, person, id, request.URL.Query().Get("allowItemDeletion") == "true"); err != nil {
		writeFailure(response, err)
		return
	}
	if _, err := db.ExecContext(ctx, `UPDATE drives SET deleted_time = ? WHERE id = ?`, Now(), id); err != nil {
		writeBackendError(response, err)
		return
	}
	_, _ = db.ExecContext(ctx, `INSERT INTO changes (change_type, drive_id, removed, time) VALUES ('drive', ?, 1, ?)`, id, Now())
	if person.domainAdmin {
		api.tellLog(ctx, "DELETE_SHARED_DRIVE", "SHARED_DRIVE_ID", id, "SHARED_DRIVE_NAME", api.driveName(ctx, id))
	}
	response.WriteHeader(http.StatusNoContent)
}

// driveDeletable refuses a shared drive the person may not delete: one they
// don't manage, or one that holds anything — but for the administrator, who
// may delete one with its items, as Google's allowItemDeletion lets them; it
// is kept for 25 days to bring back.
func (api *API) driveDeletable(ctx context.Context, person member, id string, withItems bool) error {
	db := api.store.DB()
	row, err := api.loadDrive(ctx, db, person, id)
	if errors.Is(err, sql.ErrNoRows) || err == nil && row.role == "" {
		return &apiError{status: http.StatusNotFound, reason: "notFound", message: "Shared drive not found: " + id}
	}
	if err != nil {
		return err
	}
	if row.role != "organizer" {
		return forbidden("insufficientFilePermissions", "Only a manager of the shared drive can delete it.")
	}
	var items int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM files WHERE drive_id = ? AND id <> ?`, id, id).Scan(&items); err != nil {
		return err
	}
	if items > 0 && !(person.domainAdmin && withItems) {
		return forbidden("cannotDeleteDrive", "The shared drive can't be deleted while it has items.")
	}
	return nil
}
