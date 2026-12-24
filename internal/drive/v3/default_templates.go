package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
)

// The organization's default templates, a resource of Leafen's own, as the
// Drive API has none: the slides, layouts and looks its presentations are made
// with, which a new presentation shows beside it to put in. What people see is
// a copy of the file an administrator chose, kept in a shared drive of the
// organization's own, so that working on the file changes nothing until it is
// synced. Which template a person has is a setting of their unit or group
// (defaultTemplates), the nearest one's.

// presentationType is the kind of file a default template is of.
const presentationType = "application/vnd.openxmlformats-officedocument.presentationml.presentation"

// defaultTemplateMost is the largest file a default template may be: one is
// read whole beside each presentation that uses it.
const defaultTemplateMost = 100 << 20

type defaultTemplate struct {
	id, fileID, sourceID, sourceRevision, when string
}

func (api *API) defaultTemplate(ctx context.Context, q querier, id string) (defaultTemplate, error) {
	one := defaultTemplate{id: id}
	err := q.QueryRowContext(ctx, `SELECT file_id, source_id, source_revision, created_time FROM default_templates WHERE id = ?`, id).
		Scan(&one.fileID, &one.sourceID, &one.sourceRevision, &one.when)
	if errors.Is(err, sql.ErrNoRows) {
		return one, &apiError{status: http.StatusNotFound, reason: "notFound", message: "There is no default template " + id + "."}
	}
	return one, err
}

// resource is a default template as the console shows it: the copy people
// see, and the file it was made of, which may have changed since or be gone.
func (api *API) defaultTemplateResource(ctx context.Context, person member, one defaultTemplate) (defaultTemplateWire, error) {
	db := api.store.DB()
	answer := defaultTemplateWire{Kind: "drive#defaultTemplate", ID: one.id, FileID: one.fileID, CreatedTime: one.when}
	published, _, err := api.find(ctx, db, person, one.fileID, "reader")
	if err != nil {
		return defaultTemplateWire{}, err
	}
	answer.Name = published.Name
	source, _, err := api.find(ctx, db, person, one.sourceID, "reader")
	if err != nil && !errors.Is(err, errNotFound) {
		return defaultTemplateWire{}, err
	}
	if err == nil && !source.Trashed {
		answer.Source = &defaultTemplateSourceFileWire{ID: source.ID, Name: source.Name}
		answer.ChangedSince = source.HeadRevision.String != one.sourceRevision
	}
	return answer, nil
}

func (api *API) listDefaultTemplates(response http.ResponseWriter, request *http.Request, person member) {
	ctx := request.Context()
	rows, err := api.store.DB().QueryContext(ctx, `SELECT t.id, t.file_id, t.source_id, t.source_revision, t.created_time
		FROM default_templates t JOIN files f ON f.id = t.file_id WHERE f.trashed = 0 ORDER BY t.created_time DESC`)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	var found []defaultTemplate
	for rows.Next() {
		var one defaultTemplate
		if err := rows.Scan(&one.id, &one.fileID, &one.sourceID, &one.sourceRevision, &one.when); err != nil {
			rows.Close()
			writeBackendError(response, err)
			return
		}
		found = append(found, one)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		writeBackendError(response, err)
		return
	}
	list := []defaultTemplateWire{}
	for _, one := range found {
		resource, err := api.defaultTemplateResource(ctx, person, one)
		if errors.Is(err, errNotFound) {
			continue
		}
		if err != nil {
			writeBackendError(response, err)
			return
		}
		list = append(list, resource)
	}
	writeFields(response, "*", defaultTemplateListWire{Kind: "drive#defaultTemplateList", DefaultTemplates: list})
}

// publishDefaultTemplate makes a default template of a file: the copy people
// are to see, in the organization's branding drive, which is made with the
// first. Setting it on a unit or group is the setting's.
func (api *API) publishDefaultTemplate(response http.ResponseWriter, request *http.Request, person member) {
	var wanted defaultTemplateSourceWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	ctx := request.Context()
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	defer tx.Rollback()
	one, err := api.publish(ctx, tx, person, wanted.FileID)
	if !api.answerRefused(response, wanted.FileID, err) {
		return
	}
	if err := tx.Commit(); err != nil {
		writeBackendError(response, err)
		return
	}
	api.answerDefaultTemplate(response, request, person, one)
}

func (api *API) answerDefaultTemplate(response http.ResponseWriter, request *http.Request, person member, one defaultTemplate) {
	resource, err := api.defaultTemplateResource(request.Context(), person, one)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	writeFields(response, "*", resource)
}

// templateSource is a file an administrator makes a default template of, and
// its content now: one they may change.
func (api *API) templateSource(ctx context.Context, tx *sql.Tx, person member, id string) (*file, *content, error) {
	item, role, err := api.find(ctx, tx, person, id, "writer")
	if err != nil {
		return nil, nil, err
	}
	switch {
	case item.Trashed || item.MimeType != presentationType || !item.HeadRevision.Valid:
		return nil, nil, invalid("A default template is a PowerPoint file (.pptx) that isn't in the trash.")
	case !mayTakeContent(item, role):
		return nil, nil, forbidden("cannotCopyFile", "This file can't be copied by the user.")
	case item.Size.Int64 > defaultTemplateMost:
		return nil, nil, invalid("A default template is at most 100 MB.")
	}
	revision, err := scanRevision(tx.QueryRowContext(ctx, revisionSelect+` WHERE r.file_id = ? AND r.id = ?`, item.ID, item.HeadRevision.String))
	if err != nil {
		return nil, nil, err
	}
	return item, revision.content(item.MimeType), nil
}

func (api *API) publish(ctx context.Context, tx *sql.Tx, person member, id string) (defaultTemplate, error) {
	source, body, err := api.templateSource(ctx, tx, person, id)
	if err != nil {
		return defaultTemplate{}, err
	}
	driveID, err := api.brandingDrive(ctx, tx, person)
	if err != nil {
		return defaultTemplate{}, err
	}
	copied, err := api.insertFile(ctx, tx, person, metadata{madeOf: source, fileChangeWire: fileChangeWire{Name: &source.Name, MimeType: &source.MimeType, Parents: []string{driveID}}}, body)
	if err != nil {
		return defaultTemplate{}, err
	}
	if err := api.roomFor(ctx, tx, copied, body.size); err != nil {
		return defaultTemplate{}, err
	}
	if err := copyThumbnail(ctx, tx, source.ID, copied); err != nil {
		return defaultTemplate{}, err
	}
	// Everyone in the organization reads it, members of the drive or not.
	now := Now()
	if _, err := tx.ExecContext(ctx, `INSERT INTO permissions (id, file_id, type, role, domain, created_time) VALUES (?, ?, 'domain', 'reader', ?, ?)`,
		NewID(), copied, person.organizationID, now); err != nil {
		return defaultTemplate{}, err
	}
	one := defaultTemplate{id: NewID(), fileID: copied, sourceID: source.ID, sourceRevision: source.HeadRevision.String, when: now}
	_, err = tx.ExecContext(ctx, `INSERT INTO default_templates (id, kind, file_id, source_id, source_revision, created_time) VALUES (?, 'presentation', ?, ?, ?, ?)`,
		one.id, one.fileID, one.sourceID, one.sourceRevision, one.when)
	return one, err
}

// brandingDrive is the shared drive the organization's default templates are
// in, made where there is none, with the administrator among its managers.
func (api *API) brandingDrive(ctx context.Context, tx *sql.Tx, person member) (string, error) {
	var id string
	err := tx.QueryRowContext(ctx, `SELECT drive_id FROM branding WHERE organization_id = ?`, person.organizationID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		organizationName, err := api.directory.OrganizationName(ctx, person.UserID)
		if err != nil {
			return "", err
		}
		if id, err = api.makeDrive(ctx, tx, person, strings.TrimSpace(organizationName+" branding"), "sky", ""); err != nil {
			return "", err
		}
		// Its templates are for everyone in the organization, whatever its other new shared drives start with.
		if _, err := tx.ExecContext(ctx, `UPDATE drives SET drive_members_only = 0, copy_requires_writer_permission = 0, download_restriction = NULL WHERE id = ?`, id); err != nil {
			return "", err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO branding (organization_id, drive_id, created_time) VALUES (?, ?, ?)`, person.organizationID, id, Now())
		return id, err
	}
	if err != nil {
		return "", err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO permissions (id, drive_id, type, role, user_id, created_time)
		SELECT ?, ?, 'user', 'organizer', ?, ? WHERE NOT EXISTS (SELECT 1 FROM permissions WHERE drive_id = ? AND user_id = ? AND role = 'organizer')`,
		NewID(), id, person.UserID, Now(), id, person.UserID)
	return id, err
}

// syncDefaultTemplate gives the copy people see what the file it was made of
// is now, as the copy's next version.
func (api *API) syncDefaultTemplate(response http.ResponseWriter, request *http.Request, person member) {
	ctx, id := request.Context(), request.PathValue("templateId")
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	defer tx.Rollback()
	one, err := api.defaultTemplate(ctx, tx, id)
	if err != nil {
		writeFailure(response, err)
		return
	}
	err = func() error {
		source, body, err := api.templateSource(ctx, tx, person, one.sourceID)
		if err != nil {
			return err
		}
		// The administrator manages the drive it is in, the first time too.
		if _, err := api.brandingDrive(ctx, tx, person); err != nil {
			return err
		}
		published, role, err := api.find(ctx, tx, person, one.fileID, "writer")
		if err != nil {
			return err
		}
		if err := api.applyUpdate(ctx, tx, person, published, role, metadata{fileChangeWire: fileChangeWire{Name: &source.Name}}, "", "", body); err != nil {
			return err
		}
		one.sourceRevision = source.HeadRevision.String
		_, err = tx.ExecContext(ctx, `UPDATE default_templates SET source_revision = ? WHERE id = ?`, one.sourceRevision, one.id)
		return err
	}()
	if !api.answerRefused(response, one.sourceID, err) {
		return
	}
	if err := tx.Commit(); err != nil {
		writeBackendError(response, err)
		return
	}
	api.answerDefaultTemplate(response, request, person, one)
}

// myDefaultTemplates answers the default templates the person's unit or
// group gives them, by the kind of file; none for a guest.
func (api *API) myDefaultTemplates(response http.ResponseWriter, request *http.Request, person member) {
	ctx := request.Context()
	answer := myDefaultTemplatesWire{Kind: "drive#myDefaultTemplates"}
	mine, err := func() (*myDefaultTemplateWire, error) {
		if outside, err := api.isOutside(ctx, person.UserID); err != nil || outside {
			return nil, err
		}
		values, err := api.directory.SettingFor(ctx, person.UserID, defaultTemplates)
		if err != nil || values.Word("presentation") == "" {
			return nil, err
		}
		one, err := api.defaultTemplate(ctx, api.store.DB(), values.Word("presentation"))
		var gone *apiError
		if errors.As(err, &gone) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		item, _, err := api.find(ctx, api.store.DB(), person, one.fileID, "reader")
		if errors.Is(err, errNotFound) || err == nil && item.Trashed {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		organizationName, err := api.directory.OrganizationName(ctx, person.UserID)
		if err != nil {
			return nil, err
		}
		return &myDefaultTemplateWire{FileID: item.ID, Name: item.Name, Version: item.HeadRevision.String, OrganizationName: organizationName}, nil
	}()
	if err != nil {
		writeBackendError(response, err)
		return
	}
	answer.Presentation = mine
	writeFields(response, "*", answer)
}
